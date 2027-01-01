package takstream

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// spec: tak-stream / Mutual TLS admission
// spec: tak-stream / Event intake
func TestAdmitsClientWithATAKSuites(t *testing.T) {
	dir := newAuthority(t, "alice")
	h := start(t, dir, "")
	alice := userCert(t, dir, "alice")
	if len(alice.Certificate) != 1 { // ATAK sends only its own
		t.Fatalf("the client would send %d certificates, want 1", len(alice.Certificate))
	}
	connect := func(name string, version uint16, suites ...uint16) {
		t.Run(name, func(t *testing.T) {
			conn, client := h.connect(alice, func(c *tls.Config) {
				c.MinVersion, c.MaxVersion, c.CipherSuites = version, version, suites
			})
			if client.User != "alice" {
				t.Errorf("user = %q, want alice", client.User)
			}
			if got := conn.ConnectionState().Version; got != version {
				t.Errorf("version %x, want %x", got, version)
			}
		})
	}
	connect("TLS 1.3", tls.VersionTLS13)
	// The suites of docs/protocol/tls-and-pkcs12.md that Go has, each alone.
	for _, suite := range []uint16{
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
		tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA,
	} {
		connect(tls.CipherSuiteName(suite), tls.VersionTLS12, suite)
	}
}

// spec: tak-stream / Mutual TLS admission
func TestRefusesOtherCertificates(t *testing.T) {
	dir := newAuthority(t, "alice", "lost", "damaged")
	other := newAuthority(t, "alice")
	server := filepath.Join(dir, "server.pem")
	h := start(t, dir, "")

	lost := userCert(t, dir, "lost")
	userCommand(t, "cancel", "-dir", dir, "lost")
	damaged := userCert(t, dir, "damaged")
	if err := os.WriteFile(filepath.Join(userDir(t, dir, "damaged"), "cert.pem"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	year := time.Now().Add(365 * 24 * time.Hour)
	for _, tc := range []struct {
		name   string
		cert   tls.Certificate
		reason string // in the log
	}{
		{"none", tls.Certificate{}, "didn't provide a certificate"},
		{"another authority's alice", userCert(t, other, "alice"), "unknown authority"},
		{"ended", unrecorded(t, dir, "alice", time.Now().Add(-time.Hour)), "expired"},
		{"not recorded", unrecorded(t, dir, "mallory", year), `there is no user \"mallory\"`},
		{"alice with another serial", unrecorded(t, dir, "alice", year), "no such file"},
		{"no name", unrecorded(t, dir, "", year), "is not a user name"},
		{"the server's own", loadPair(t, server, server), "is not a user name"},
		{"cancelled", lost, "the certificate is cancelled"},
		{"unreadable record", damaged, "damaged"},
	} {
		for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
			t.Run(tc.name+" "+tls.VersionName(version), func(t *testing.T) {
				before := len(h.log.String())
				h.refused(tc.cert, func(c *tls.Config) { c.MaxVersion = version })
				eventually(t, "the refusal and its reason logged", func() bool {
					log := h.log.String()[before:]
					return strings.Contains(log, "refused a TAK client") && strings.Contains(log, tc.reason)
				})
			})
		}
	}
	t.Run("TLS 1.1", func(t *testing.T) {
		if _, err := h.dial(userCert(t, dir, "alice"), func(c *tls.Config) { c.MinVersion, c.MaxVersion = tls.VersionTLS11, tls.VersionTLS11 }); err == nil {
			t.Error("a TLS 1.1 handshake completed")
		}
	})
	h.connect(userCert(t, dir, "alice")) // still admitted after all of these
}

// spec: tak-stream / Mutual TLS admission
func TestRefusesCancelledCertificateOnResumption(t *testing.T) {
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		t.Run(tls.VersionName(version), func(t *testing.T) {
			dir := newAuthority(t, "alice")
			h := start(t, dir, "")
			alice := userCert(t, dir, "alice")
			sessions := tls.NewLRUClientSessionCache(1)
			resuming := func(c *tls.Config) { c.MaxVersion, c.ClientSessionCache, c.ServerName = version, sessions, "localhost" }
			for _, resumed := range []bool{false, true} {
				conn, client := h.connect(alice, resuming)
				if got := conn.ConnectionState().DidResume; got != resumed {
					t.Fatalf("resumed = %v, want %v", got, resumed)
				}
				client.Send([]byte("x")) // a read collects the ticket for the next session
				if _, err := conn.Read(make([]byte, 1)); err != nil {
					t.Fatal(err)
				}
			}
			userCommand(t, "cancel", "-dir", dir, "alice")
			if _, ok := sessions.Get("localhost"); !ok {
				t.Fatal("the client has no session to resume")
			}
			h.refused(alice, resuming)
		})
	}
}

// spec: tak-stream / Cancellation of connected clients
func TestCancelCutsOffConnectedClient(t *testing.T) {
	dir := newAuthority(t, "alice", "bob")
	h := start(t, dir, "", func(l *listener) { l.checkPeriod = 20 * time.Millisecond })
	alice := userCert(t, dir, "alice")
	lost, _ := h.connect(alice)
	kept, _ := h.connect(userCert(t, dir, "bob"))

	userCommand(t, "cancel", "-dir", dir, "alice")
	ended(t, lost)
	h.refused(alice)
	send(t, kept, event("still here"))
	h.next("still here")
	eventually(t, "the reason logged", func() bool {
		return strings.Contains(h.log.String(), `disconnected" user=alice`) && strings.Contains(h.log.String(), `reason="the certificate is cancelled"`)
	})
}

// spec: tak-stream / Event intake
func TestBadEventCostsOnlyItself(t *testing.T) {
	dir := newAuthority(t, "alice")
	h := start(t, dir, `, "max_event_bytes": 2000`)
	conn, client := h.connect(userCert(t, dir, "alice"))
	send(t, conn, event("one")+"<event>no attributes</event>"+eventOf("big", 2001)+eventOf("full", 2000)+event("two"))
	for _, uid := range []string{"one", "full", "two"} {
		if got := h.next(uid); got.from != client {
			t.Errorf("%s came from another client", uid)
		}
	}
	conn.Close()
	eventually(t, "the counts logged", func() bool {
		return strings.Contains(h.log.String(), `reason="closed by the client" events=4 bad_events=2 lost_events=0`)
	})
	if flow := h.DataFlow(); flow.Messages != 6 {
		t.Errorf("counted %d complete events, want 6", flow.Messages)
	}
}

// The reader paces the sender, so the fast client never falls behind, and 400
// documents of 64 KiB are far more than the sockets of the slow one hold.
//
// spec: tak-stream / Slow client isolation
func TestSlowClientLosesOldestAndDelaysNobody(t *testing.T) {
	const total, queued = 400, 4
	dir := newAuthority(t, "fast", "slow")
	h := start(t, dir, fmt.Sprintf(`, "queue_events": %d`, queued))
	fastConn, fast := h.connect(userCert(t, dir, "fast"))
	slowConn, slow := h.connect(userCert(t, dir, "slow"))

	document := func(i int) string { return fmt.Sprintf("%06d%s\n", i, strings.Repeat(".", 65536-7)) }
	number := func(r *bufio.Reader) (i int) {
		t.Helper()
		line, err := r.ReadString('\n')
		if err != nil || len(line) != 65536 {
			t.Fatalf("read %d bytes, %v, want a whole document", len(line), err)
		}
		if _, err := fmt.Sscanf(line, "%06d", &i); err != nil {
			t.Fatal(err)
		}
		return i
	}
	fastReader := bufio.NewReader(fastConn)
	for i := range total {
		doc := []byte(document(i))
		slow.Send(doc)
		fast.Send(doc)
		if got := number(fastReader); got != i {
			t.Fatalf("the fast client read document %d, want %d", got, i)
		}
	}
	lost := slow.lost()
	if lost == 0 || fast.lost() != 0 {
		t.Fatalf("lost %d by the slow client and %d by the fast, want some and none", lost, fast.lost())
	}
	slowReader := bufio.NewReader(slowConn)
	var got []int
	for range total - lost {
		got = append(got, number(slowReader))
	}
	// How many gaps there are is up to the kernel: when it enlarges a socket's
	// buffer, some more documents leave the queue.
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("the slow client read document %d after %d", got[i], got[i-1])
		}
	}
	if newest := got[len(got)-queued:]; !slices.Equal(newest, []int{396, 397, 398, 399}) {
		t.Errorf("the slow client's last documents are %v, want the newest, 396 to 399", newest)
	}
	if !strings.Contains(h.log.String(), "losing its oldest events") {
		t.Error("the loss is not logged")
	}
}

// spec: tak-stream / Connection limits
func TestConnectionLimit(t *testing.T) {
	dir := newAuthority(t, "alice")
	h := start(t, dir, `, "max_connections": 2`)
	alice := userCert(t, dir, "alice")
	first, _ := h.connect(alice)
	second, _ := h.connect(alice)
	if conn, err := h.dial(alice); err == nil {
		ended(t, conn)
	}
	send(t, second, event("unaffected"))
	h.next("unaffected")
	first.Close()
	eventually(t, "room for another client", func() bool { return h.open() == 1 })
	h.connect(alice)
}
