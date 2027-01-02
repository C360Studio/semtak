package takstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semtak/internal/ca"
	"github.com/c360studio/semtak/internal/cot"
)

// patience bounds a wait for something that must happen.
const patience = 20 * time.Second

// newAuthority creates an authority with a PEM certificate for each user.
func newAuthority(t *testing.T, users ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ca")
	if code := ca.Main([]string{"init", "-dir", dir}, io.Discard, t.Output()); code != 0 {
		t.Fatalf("ca init: exit code %d", code)
	}
	for _, user := range users {
		userCommand(t, "add", "-dir", dir, "-pem", user)
	}
	return dir
}

func userCommand(t *testing.T, args ...string) {
	t.Helper()
	if code := ca.UserMain(args, io.Discard, t.Output()); code != 0 {
		t.Fatalf("user %q: exit code %d", args, code)
	}
}

// userDir returns the folder of the user's only certificate.
func userDir(t *testing.T, dir, user string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "users", "*", user, "*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("folders of %s: %v, %v, want one", user, found, err)
	}
	return found[0]
}

func userCert(t *testing.T, dir, user string) tls.Certificate {
	t.Helper()
	path := userDir(t, dir, user)
	return loadPair(t, filepath.Join(path, "cert.pem"), filepath.Join(path, "key.pem"))
}

func loadPair(t *testing.T, cert, key string) tls.Certificate {
	t.Helper()
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// unrecorded signs a client certificate with the authority's issuing key and
// records it nowhere. It uses the issuing key as the client's own.
func unrecorded(t *testing.T, dir, user string, ends time.Time) tls.Certificate {
	t.Helper()
	path := filepath.Join(dir, "issuing.pem")
	issuing := loadPair(t, path, path)
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(77),
		Subject:      pkix.Name{CommonName: user},
		NotBefore:    time.Now().Add(-48 * time.Hour),
		NotAfter:     ends,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, issuing.Leaf, issuing.Leaf.PublicKey, issuing.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: issuing.PrivateKey}
}

// syncBuffer is a log that can be read while it is written.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// routed is one call of the routing function.
type routed struct {
	from *Client
	uid  string
}

type harness struct {
	*listener
	addr   string
	log    *syncBuffer
	events chan routed
	t      *testing.T
}

// unstarted returns a listener with its settings changed by config, a log and a
// routing function that the test can read.
func unstarted(t *testing.T, config string) *harness {
	t.Helper()
	h := &harness{log: &syncBuffer{}, events: make(chan routed, 100), t: t}
	l, err := newListener([]byte(config), slog.New(slog.NewTextHandler(h.log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	l.route = func(from *Client, e cot.Event) error {
		h.events <- routed{from, e.UID}
		return nil
	}
	h.listener = l
	return h
}

// start listens on a free loopback port until the test ends.
func start(t *testing.T, dir, extra string, change ...func(*listener)) *harness {
	t.Helper()
	h := unstarted(t, fmt.Sprintf(`{"host": "127.0.0.1", "ca_dir": %q%s}`, dir, extra))
	h.set.Port = 0
	for _, f := range change {
		f(h.listener)
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	if err := h.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		if err := h.Stop(ctx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	})
	h.addr = h.socket.Addr().String()
	return h
}

// open returns how many connections count against the limit.
func (h *harness) open() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// dial connects as a TAK client does: it does not check the server's name.
func (h *harness) dial(cert tls.Certificate, change ...func(*tls.Config)) (*tls.Conn, error) {
	h.t.Helper()
	cfg := &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{cert}}
	for _, f := range change {
		f(cfg)
	}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: patience}, "tcp", h.addr, cfg)
	if err != nil {
		return nil, err
	}
	h.t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(patience))
	return conn, nil
}

// connect dials, sends one event and returns the connection with its Client.
func (h *harness) connect(cert tls.Certificate, change ...func(*tls.Config)) (*tls.Conn, *Client) {
	h.t.Helper()
	conn, err := h.dial(cert, change...)
	if err != nil {
		h.t.Fatal(err)
	}
	send(h.t, conn, event("hello"))
	return conn, h.next("hello").from
}

// next waits for the next routed event and checks its uid.
func (h *harness) next(uid string) routed {
	h.t.Helper()
	select {
	case got := <-h.events:
		if got.uid != uid {
			h.t.Fatalf("routed %q, want %q", got.uid, uid)
		}
		return got
	case <-time.After(patience):
		h.t.Fatalf("%q was not routed; log:\n%s", uid, h.log)
		panic("unreachable")
	}
}

// refused fails the test unless the server ends the connection with this
// certificate and routes nothing from it. With TLS 1.3 the client's own
// handshake succeeds first, so the refusal shows on a read.
func (h *harness) refused(cert tls.Certificate, change ...func(*tls.Config)) {
	h.t.Helper()
	conn, err := h.dial(cert, change...)
	if err != nil {
		return
	}
	_, _ = conn.Write([]byte(event("intruder")))
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		ended(h.t, conn)
	}()
	select {
	case got := <-h.events:
		h.t.Errorf("routed %q from a refused client", got.uid)
		_ = conn.Close()
	case <-closed:
	}
	<-closed
}

// ended fails the test unless the server closes conn without sending anything.
func ended(t *testing.T, conn net.Conn) {
	t.Helper()
	n, err := conn.Read(make([]byte, 1))
	if n > 0 || err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("read %d bytes, %v, want the connection closed", n, err)
	}
}

func send(t *testing.T, conn io.Writer, doc string) {
	t.Helper()
	if _, err := io.WriteString(conn, doc); err != nil {
		t.Fatal(err)
	}
}

// eventually waits for something no channel tells of.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(patience); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not in time: %s", what)
		}
	}
}

func event(uid string) string { return eventOf(uid, 0) }

// eventOf returns an event of size bytes, or a short one when size is 0.
func eventOf(uid string, size int) string {
	const layout = `<event version="2.0" uid="%s" type="a-f-G" how="m-g" time="2027-01-01T00:00:00Z" start="2027-01-01T00:00:00Z" stale="2027-01-01T00:05:00Z"><point lat="1" lon="2" hae="0" ce="1" le="1"/><detail>%s</detail></event>`
	doc := fmt.Sprintf(layout, uid, "")
	return fmt.Sprintf(layout, uid, strings.Repeat("x", max(0, size-len(doc))))
}
