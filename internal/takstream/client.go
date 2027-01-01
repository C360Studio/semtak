package takstream

import (
	"crypto/x509"
	"log/slog"
	"net"
	"sync"
)

// Client is one admitted connection. A user may have several.
type Client struct {
	User string // the certificate's common name

	cert *x509.Certificate
	raw  net.Conn // under the TLS connection: closing it also ends a blocked write
	max  int
	log  *slog.Logger

	ready chan struct{} // holds a value when queue may not be empty

	mu      sync.Mutex
	queue   [][]byte
	dropped int
	reason  error // why the server closed it, if it did

	checkFailed bool // only the certificate check uses it
}

func newClient(cert *x509.Certificate, raw net.Conn, queueEvents int, log *slog.Logger) *Client {
	user := cert.Subject.CommonName
	return &Client{
		User:  user,
		cert:  cert,
		raw:   raw,
		max:   queueEvents,
		log:   log.With("user", user, "address", address(raw)),
		ready: make(chan struct{}, 1),
	}
}

// Send queues one document and never waits. When the queue is full its oldest
// document is lost. It keeps doc, which must not change afterwards.
func (c *Client) Send(doc []byte) {
	firstLoss := false
	c.mu.Lock()
	if len(c.queue) == c.max {
		c.queue[0] = nil // for the garbage collector
		c.queue = c.queue[1:]
		c.dropped++
		firstLoss = c.dropped == 1
	}
	c.queue = append(c.queue, doc)
	c.mu.Unlock()
	if firstLoss {
		c.log.Warn("the client reads too slowly and is losing its oldest events; the total is logged when it disconnects")
	}
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

// take removes and returns the oldest document.
func (c *Client) take() (doc []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queue) == 0 {
		return nil, false
	}
	doc, c.queue[0] = c.queue[0], nil
	c.queue = c.queue[1:]
	return doc, true
}

func (c *Client) lost() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dropped
}

// close ends the connection. The first reason given is the one logged.
func (c *Client) close(reason error) {
	c.mu.Lock()
	if c.reason == nil {
		c.reason = reason
	}
	c.mu.Unlock()
	_ = c.raw.Close()
}

func (c *Client) closeReason() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reason
}
