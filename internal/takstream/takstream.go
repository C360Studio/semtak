// Package takstream is the tak-stream SemEngine component: it listens for TAK
// clients over mutual TLS, reads their events and queues what is sent to them.
package takstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/types"

	"github.com/c360studio/semtak/internal/ca"
	"github.com/c360studio/semtak/internal/cot"
)

// Name is the component's name in a configuration.
const Name = "tak-stream"

const (
	handshakeLimit = 10 * time.Second
	// checkPeriod is how long a cancelled certificate can stay connected.
	checkPeriod = 10 * time.Second
	acceptRetry = time.Second
)

// Register makes the component available to configurations.
func Register(registry *component.Registry) error {
	return registry.Register(component.Registration{
		Name:        Name,
		Type:        types.ComponentTypeGateway,
		Protocol:    "tcp",
		Domain:      "tak",
		Description: "Listens for TAK clients over mutual TLS",
		Version:     "1.0.0",
		Factory: func(raw json.RawMessage, deps component.Dependencies) (component.Discoverable, error) {
			return newListener(raw, deps.GetLoggerWithComponent(Name))
		},
		Ports: declarePorts,
	})
}

type listener struct {
	lifecycle component.Lifecycle
	set       settings
	log       *slog.Logger
	ports     []component.Port

	// route is given each event in the order its client sent them. It must not
	// wait for another client. An error means the event was dropped as bad.
	route  func(from *Client, e cot.Event) error
	router *router
	check  func(*x509.Certificate) error
	tls    *tls.Config

	checkPeriod time.Duration

	running sync.WaitGroup
	cancel  context.CancelFunc

	mu       sync.Mutex
	stopping bool
	socket   net.Listener
	conns    map[net.Conn]*Client // nil until the handshake is done
}

var _ component.LifecycleComponent = (*listener)(nil)

func newListener(raw json.RawMessage, log *slog.Logger) (*listener, error) {
	set, err := parseSettings(raw)
	if err != nil {
		return nil, err
	}
	declared, err := declarePorts(raw, "")
	if err != nil {
		return nil, err
	}
	port, err := declared.Inputs[0].Resolve(component.DirectionInput)
	if err != nil {
		return nil, err
	}
	router := newRouter()
	return &listener{
		set:         set,
		log:         log,
		ports:       []component.Port{port},
		route:       router.route,
		router:      router,
		check:       func(cert *x509.Certificate) error { return ca.CheckClient(set.CADir, cert) },
		checkPeriod: checkPeriod,
		conns:       map[net.Conn]*Client{},
	}, nil
}

func (l *listener) Initialize() error               { return l.lifecycle.Initialize() }
func (l *listener) Start(ctx context.Context) error { return l.lifecycle.Start(ctx, l.start, l.stop) }
func (l *listener) Stop(ctx context.Context) error  { return l.lifecycle.Stop(ctx) }
func (l *listener) Health() component.HealthStatus  { return l.lifecycle.Health() }
func (l *listener) DataFlow() component.FlowMetrics { return l.lifecycle.DataFlow() }
func (l *listener) InputPorts() []component.Port    { return l.ports }
func (l *listener) OutputPorts() []component.Port   { return nil }

func (l *listener) start(ctx context.Context) error {
	pair, authorities, err := ca.LoadServer(l.set.CADir)
	if err != nil {
		return fmt.Errorf("load the certificate authority named by ca_dir, %s: %w", l.set.CADir, err)
	}
	// Not refused: a field box can boot with a wrong clock.
	if ends := pair.Leaf.NotAfter; time.Now().After(ends) {
		l.log.Warn("the server certificate has ended, or the clock is wrong: clients will refuse it; run the command and restart to replace it", "ended", ends, "command", ca.ReplaceServerCommand(l.set.CADir))
	}
	l.tls = &tls.Config{
		Certificates: []tls.Certificate{pair},
		ClientCAs:    authorities,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
		// Unlike VerifyPeerCertificate, this also runs when a session is resumed.
		VerifyConnection: func(s tls.ConnectionState) error { return l.check(s.PeerCertificates[0]) },
	}
	network := "tcp"
	if addr, err := netip.ParseAddr(l.set.Host); err == nil && addr.Is4() {
		network = "tcp4" // "tcp" would take 0.0.0.0 as every IPv6 address too
	}
	socket, err := new(net.ListenConfig).Listen(ctx, network, net.JoinHostPort(l.set.Host, strconv.Itoa(l.set.Port)))
	if err != nil {
		return err
	}
	l.socket = socket
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	l.cancel = cancel
	l.running.Go(func() { l.accept(runCtx, socket) })
	l.running.Go(func() { l.checkLoop(runCtx) })
	l.log.Info("listening for TAK clients", "address", socket.Addr().String())
	return nil
}

// stop closes every connection at once, whatever it is doing, and waits for
// their goroutines until ctx ends. What is still queued is lost.
func (l *listener) stop(ctx context.Context) error {
	if l.cancel == nil {
		return nil // start failed before it opened anything
	}
	l.cancel()
	_ = l.socket.Close()
	l.mu.Lock()
	l.stopping = true
	for conn, client := range l.conns {
		if client != nil {
			client.close(errors.New("the server is stopping"))
		}
		_ = conn.Close()
	}
	l.mu.Unlock()
	done := make(chan struct{})
	go func() {
		l.running.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *listener) accept(ctx context.Context, socket net.Listener) {
	for {
		conn, err := socket.Accept()
		if err == nil {
			l.admit(ctx, conn)
			continue
		}
		if ctx.Err() != nil {
			return
		}
		// Such as no file descriptor left, which ends when a client leaves.
		l.log.Error("cannot accept TAK clients; trying again", "error", err)
		l.lifecycle.CountError()
		select {
		case <-ctx.Done():
			return
		case <-time.After(acceptRetry):
		}
	}
}

// admit serves conn in its own goroutine, or closes it at the connection limit.
func (l *listener) admit(ctx context.Context, conn net.Conn) {
	l.mu.Lock()
	full := len(l.conns) >= l.set.MaxConnections
	if !full && !l.stopping {
		l.conns[conn] = nil
		l.running.Go(func() { l.serve(ctx, conn) })
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()
	_ = conn.Close()
	if full {
		l.log.Warn("turned a TAK client away: max_connections reached", "address", address(conn), "max_connections", l.set.MaxConnections)
	}
}

func (l *listener) serve(ctx context.Context, raw net.Conn) {
	defer func() {
		_ = raw.Close()
		l.mu.Lock()
		delete(l.conns, raw)
		l.mu.Unlock()
	}()
	conn := tls.Server(raw, l.tls)
	limited, cancel := context.WithTimeout(ctx, handshakeLimit)
	err := conn.HandshakeContext(limited)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			l.log.Warn("refused a TAK client", "address", address(raw), "reason", err)
		}
		return
	}
	l.converse(conn, newClient(conn.ConnectionState().PeerCertificates[0], raw, l.set.QueueEvents, l.log))
}

// converse reads and writes one admitted client's events until either side
// closes conn, which runs over client.raw.
func (l *listener) converse(conn net.Conn, client *Client) {
	client.log.Info("TAK client connected")
	l.mu.Lock()
	l.conns[client.raw] = client
	l.mu.Unlock()

	l.router.join(client)
	gone := make(chan struct{})
	var writer sync.WaitGroup
	writer.Go(func() { write(conn, client, gone) })
	events, bad, err := l.read(conn, client)
	l.router.leave(client)
	_ = client.raw.Close()
	close(gone)
	writer.Wait()

	if reason := client.closeReason(); reason != nil {
		err = reason
	} else if errors.Is(err, io.EOF) {
		err = errors.New("closed by the client")
	} else if errors.Is(err, os.ErrDeadlineExceeded) {
		err = fmt.Errorf("no complete event within %s", l.set.IdleTimeout)
	}
	client.log.Info("TAK client disconnected", "reason", err, "events", events, "bad_events", bad, "lost_events", client.lost())
}

// read hands each event to route until the connection ends, and returns why it
// did. A bad event costs the client only that event.
func (l *listener) read(conn net.Conn, client *Client) (events, bad int, err error) {
	reader := cot.NewReader(conn, l.set.MaxEventBytes)
	for {
		// Not extended while Next waits, so only a complete event counts.
		_ = conn.SetReadDeadline(time.Now().Add(l.set.idle))
		doc, err := reader.Next()
		if err != nil && !errors.Is(err, cot.ErrTooLarge) {
			return events, bad, err
		}
		l.lifecycle.CountInput(len(doc))
		var event cot.Event
		if err == nil {
			event, err = cot.Parse(doc)
		}
		if err == nil {
			err = l.route(client, event)
		}
		if err != nil {
			l.lifecycle.CountError()
			if bad++; bad == 1 {
				client.log.Warn("dropped a bad event; later ones are only counted", "error", err)
			}
			continue
		}
		events++
	}
}

// write sends what is queued for client until gone is closed or a write fails.
func write(conn net.Conn, client *Client, gone <-chan struct{}) {
	for {
		doc, ok := client.take()
		if !ok {
			select {
			case <-gone:
				return
			case <-client.ready:
			}
			continue
		}
		if _, err := conn.Write(doc); err != nil {
			client.close(fmt.Errorf("write: %w", err))
			return
		}
	}
}

func (l *listener) checkLoop(ctx context.Context) {
	ticker := time.NewTicker(l.checkPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.checkClients(ctx)
		}
	}
}

// checkClients closes the connections whose certificate was cancelled. One it
// cannot check stays: a failing disk must not disconnect the whole team. No
// lock is held while it reads the records.
func (l *listener) checkClients(ctx context.Context) {
	var clients []*Client
	l.mu.Lock()
	for _, client := range l.conns {
		if client != nil {
			clients = append(clients, client)
		}
	}
	l.mu.Unlock()
	for _, client := range clients {
		if ctx.Err() != nil {
			return
		}
		err := l.check(client.cert)
		if errors.Is(err, ca.ErrCancelled) {
			client.close(err)
			continue
		}
		if failed := err != nil; failed != client.checkFailed {
			client.checkFailed = failed
			if failed {
				client.log.Error("cannot tell whether a connected client's certificate is cancelled; it stays connected", "error", err)
			} else {
				client.log.Info("the client's certificate can be checked again")
			}
		}
	}
}

func address(conn net.Conn) string { return conn.RemoteAddr().String() }
