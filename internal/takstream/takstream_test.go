package takstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/c360studio/semtak/internal/ca"
)

// Written from the requirement: the newest max of what was sent and not taken.
//
// spec: tak-stream / Slow client isolation
func TestQueueMatchesModel(t *testing.T) {
	h := unstarted(t, `{}`)
	var losses, empties int
	for seed := range uint64(300) {
		random := rand.New(rand.NewPCG(seed, 1))
		limit := 1 + random.IntN(5)
		conn, peer := net.Pipe()
		client := newClient(&x509.Certificate{}, conn, limit, h.listener.log)
		var model []string
		lost := 0
		for i := range 60 {
			if random.IntN(5) < 3 {
				model = append(model, strconv.Itoa(i))
				if len(model) > limit {
					model = model[len(model)-limit:]
					lost++
				}
				client.Send([]byte(strconv.Itoa(i)))
				continue
			}
			doc, ok := client.take()
			if ok != (len(model) > 0) || ok && string(doc) != model[0] {
				t.Fatalf("seed %d, step %d: took %q, %v from %q", seed, i, doc, ok, model)
			}
			if ok {
				model = model[1:]
			} else {
				empties++
			}
		}
		if client.lost() != lost {
			t.Fatalf("seed %d: lost %d, want %d", seed, client.lost(), lost)
		}
		losses += lost
		conn.Close()
		peer.Close()
	}
	if losses == 0 || empties == 0 {
		t.Errorf("reached %d losses and %d takes from an empty queue, want both", losses, empties)
	}
}

// A take that comes while Send makes room must not cost a second event: the
// queue is one short, so at most one event is lost.
//
// spec: tak-stream / Slow client isolation
func TestQueueTakenWhileFull(t *testing.T) {
	h := unstarted(t, `{}`)
	for range 2000 {
		conn, peer := net.Pipe()
		client := newClient(&x509.Certificate{}, conn, 2, h.listener.log)
		client.Send([]byte{0})
		client.Send([]byte{1})
		var got []byte
		var taker sync.WaitGroup
		taker.Go(func() {
			doc, _ := client.take()
			got = append(got, doc...)
		})
		client.Send([]byte{2})
		taker.Wait()
		for doc, ok := client.take(); ok; doc, ok = client.take() {
			got = append(got, doc...)
		}
		if len(got)+client.lost() != 3 || client.lost() > 1 || got[len(got)-1] != 2 || !slices.IsSorted(got) {
			t.Fatalf("got %v and lost %d of 0, 1, 2", got, client.lost())
		}
		conn.Close()
		peer.Close()
	}
}

// piped runs converse over an in-memory connection, where a write blocks until
// the peer reads. closed is closed when converse returns.
func piped(h *harness, user string) (client *Client, peer net.Conn, closed chan struct{}) {
	conn, peer := net.Pipe()
	client = newClient(&x509.Certificate{Subject: pkix.Name{CommonName: user}}, conn, 3, h.listener.log)
	closed = make(chan struct{})
	go func() {
		defer close(closed)
		h.converse(conn, client)
	}()
	synctest.Wait()
	return client, peer, closed
}

func isClosed(closed chan struct{}) bool {
	synctest.Wait()
	select {
	case <-closed:
		return true
	default:
		return false
	}
}

// spec: tak-stream / Connection limits
func TestIdleLimitCountsCompleteEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := unstarted(t, `{"idle_timeout": "5m"}`)
		_, peer, closed := piped(h, "alice")
		began := time.Now()
		for range 3 { // each within the limit of the one before
			time.Sleep(4 * time.Minute)
			send(t, peer, event("x"))
		}
		time.Sleep(4 * time.Minute)
		send(t, peer, "<event>unreadable, but complete</event>")
		var trickle sync.WaitGroup
		defer trickle.Wait()
		trickle.Go(func() { // never completes
			for {
				if _, err := io.WriteString(peer, "<event "); err != nil {
					return
				}
				time.Sleep(time.Second)
			}
		})
		<-closed
		if got, want := time.Since(began), 21*time.Minute; got != want {
			t.Errorf("closed after %v, want %v: 4 times 4 minutes and the limit", got, want)
		}
		if !strings.Contains(h.log.String(), `reason="no complete event within 5m"`) {
			t.Errorf("the reason is not logged:\n%s", h.log)
		}
	})
}

// spec: tak-stream / Connection limits
func TestUnfinishedHandshakeIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := unstarted(t, `{}`)
		h.tls = &tls.Config{}
		conn, peer := net.Pipe()
		began := time.Now()
		h.admit(t.Context(), conn)
		if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
			t.Errorf("read = %v, want EOF", err)
		}
		if got := time.Since(began); got != 10*time.Second {
			t.Errorf("closed after %v, want 10s", got)
		}
		synctest.Wait()
		if h.open() != 0 {
			t.Error("the connection still counts against the limit")
		}
	})
}

// spec: tak-stream / Cancellation of connected clients
func TestOpenConnectionsAreChecked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := unstarted(t, `{}`)
		var verdicts sync.Map // an error by certificate; none is usable
		h.check = func(cert *x509.Certificate) error {
			if err, bad := verdicts.Load(cert); bad {
				return err.(error)
			}
			return nil
		}
		ctx, cancel := context.WithCancel(t.Context())
		h.running.Go(func() { h.checkLoop(ctx) })

		stuck, _, stuckClosed := piped(h, "alice")
		other, otherPeer, otherClosed := piped(h, "alice")
		for range 10 {
			stuck.Send([]byte("nobody reads this"))
		}
		synctest.Wait()
		if stuck.lost() == 0 {
			t.Fatal("the stuck client's write is not blocked")
		}

		verdicts.Store(stuck.cert, ca.ErrCancelled)
		time.Sleep(10*time.Second - 1)
		if isClosed(stuckClosed) {
			t.Error("closed before the check")
		}
		time.Sleep(1)
		if !isClosed(stuckClosed) {
			t.Error("a cancelled client with a blocked write is open after 10s")
		}
		if isClosed(otherClosed) {
			t.Error("the same user's other connection was closed")
		}

		verdicts.Store(other.cert, errors.New("disk failing"))
		time.Sleep(30 * time.Second)
		if isClosed(otherClosed) {
			t.Error("closed by a check that could not tell")
		}
		if n := strings.Count(h.log.String(), "disk failing"); n != 1 {
			t.Errorf("the failure is logged %d times in three checks, want once", n)
		}
		verdicts.Delete(other.cert)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if !strings.Contains(h.log.String(), "can be checked again") {
			t.Error("the recovery is not logged")
		}
		verdicts.Store(other.cert, ca.ErrCancelled)
		time.Sleep(10 * time.Second)
		if !isClosed(otherClosed) {
			t.Error("open after a cancel that followed a failed check")
		}
		otherPeer.Close()
		cancel()
		h.running.Wait()
	})
}

// flakyListener fails once, then hands out one connection.
type flakyListener struct {
	net.Listener
	results chan any
}

func (f flakyListener) Accept() (net.Conn, error) {
	switch r := (<-f.results).(type) {
	case error:
		return nil, r
	case net.Conn:
		return r, nil
	}
	return nil, net.ErrClosed
}

// spec: tak-stream / Connection limits
func TestAcceptRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := unstarted(t, `{}`)
		h.tls = &tls.Config{}
		ctx, cancel := context.WithCancel(t.Context())
		results := make(chan any, 2)
		conn, peer := net.Pipe()
		results <- syscall.EMFILE
		results <- conn
		h.running.Go(func() { h.accept(ctx, flakyListener{results: results}) })
		synctest.Wait()
		if h.open() != 0 {
			t.Error("tried again without a pause")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if h.open() != 1 {
			t.Error("the next client was not admitted")
		}
		peer.Close()
		cancel()
		close(results)
		h.running.Wait()
	})
}

// spec: tak-stream / Listener shutdown
func TestStopClosesEveryConnection(t *testing.T) {
	dir := newAuthority(t, "alice")
	for name, expired := range map[string]bool{"in time": false, "with an ended context": true} {
		t.Run(name, func(t *testing.T) {
			h := start(t, dir, `, "queue_events": 4`)
			alice := userCert(t, dir, "alice")
			idle, _ := h.connect(alice)
			_, stuck := h.connect(alice)
			silent, err := net.Dial("tcp", h.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer silent.Close()
			_ = silent.SetDeadline(time.Now().Add(patience))
			eventually(t, "three connections", func() bool {
				return h.open() == 3
			})
			for range 400 { // 25 MiB, which no socket holds
				stuck.Send(make([]byte, 65536))
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if expired {
				cancel()
			}
			began := time.Now()
			if err := h.Stop(ctx); err != nil && !expired {
				t.Fatalf("Stop = %v, want nil", err)
			}
			ended(t, idle)
			ended(t, silent)
			h.running.Wait()
			if took := time.Since(began); took > 4*time.Second { // a TLS goodbye to the stuck client waits 5s
				t.Errorf("stopping took %v", took)
			}
			if h.open() != 0 {
				t.Errorf("%d connections left", h.open())
			}
			if n := strings.Count(h.log.String(), `reason="the server is stopping"`); n != 2 {
				t.Errorf("%d clients logged as stopped by the server, want 2:\n%s", n, h.log)
			}
			again, err := net.Listen("tcp", h.addr)
			if err != nil {
				t.Fatalf("the port is not free: %v", err)
			}
			again.Close()
			late, peer := net.Pipe()
			_ = peer.SetDeadline(time.Now().Add(5 * time.Second)) // before the handshake limit would end it
			h.admit(t.Context(), late)
			if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
				t.Errorf("a connection accepted during the stop: read = %v, want EOF", err)
			}
		})
	}
}

// A wrong clock must not stop the server, so an ended certificate is only logged.
//
// spec: tak-stream / Mutual TLS admission
func TestEndedServerCertificateIsLogged(t *testing.T) {
	dir := newAuthority(t)
	path := filepath.Join(dir, "server.pem")
	issuing := loadPair(t, filepath.Join(dir, "issuing.pem"), filepath.Join(dir, "issuing.pem"))
	server := unrecorded(t, dir, "server", time.Now().Add(-time.Hour))
	key, err := x509.MarshalPKCS8PrivateKey(server.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	var data []byte
	for _, block := range []pem.Block{{Type: "PRIVATE KEY", Bytes: key}, {Type: "CERTIFICATE", Bytes: server.Certificate[0]}, {Type: "CERTIFICATE", Bytes: issuing.Certificate[0]}} {
		data = append(data, pem.EncodeToMemory(&block)...)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	h := start(t, dir, "")
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"the server certificate has ended", "semtak ca server -host <address> -dir " + resolved} {
		if !strings.Contains(h.log.String(), want) {
			t.Errorf("the log does not say %q:\n%s", want, h.log)
		}
	}
}

// spec: host-runtime / TAK listener by default
// spec: tak-stream / Listener shutdown
func TestStartFailures(t *testing.T) {
	dir := newAuthority(t)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	absent := filepath.Join(t.TempDir(), "absent")
	for name, tc := range map[string]struct {
		dir  string
		want []string
	}{
		"no authority": {absent, []string{"ca_dir", "semtak ca init", "-dir " + absent}},
		"port taken":   {dir, []string{"address already in use"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := unstarted(t, `{"host": "127.0.0.1", "ca_dir": "`+tc.dir+`"}`)
			h.set.Port = taken.Addr().(*net.TCPAddr).Port
			_ = h.Initialize()
			err := h.Start(t.Context())
			for _, want := range tc.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("Start = %v, want an error with %q", err, want)
				}
			}
			if err := h.Stop(t.Context()); err != nil {
				t.Errorf("Stop = %v, want nil", err)
			}
		})
	}
	if _, err := os.Stat(absent); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed start left %s: %v", absent, err)
	}
}
