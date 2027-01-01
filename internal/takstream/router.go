package takstream

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/c360studio/semtak/internal/cot"
)

const (
	typePing       = "t-x-c-t"
	typePong       = "t-x-c-t-r"
	typeChat       = "b-t-f"
	typeChatFailed = "b-t-f-s"

	// allStreaming is the callsign that means everyone.
	allStreaming = "All Streaming"
	// missionPrefix starts the types a server sends about Data Sync missions.
	missionPrefix = "t-x-m-"
)

// consumed lists, in lower case, the types that are not forwarded and have no
// effect here. Some harm a client that receives them: a forwarded t-x-takp-v
// makes ATAK disconnect after a minute.
var consumed = map[string]bool{
	typePong:     true,
	"t-x-takp-v": true, "t-x-takp-q": true, "t-x-takp-r": true, // protobuf negotiation
	"t-x-c-m":   true,                    // client metrics
	"t-x-c-i-e": true, "t-x-c-i-d": true, // incognito on and off
	"t-x-c-f": true,                                              // geographic filter
	"t-b":     true, "t-b-a": true, "t-b-c": true, "t-b-q": true, // subscriptions
	"t-x-g-c": true, // groups changed, which only a server sends
}

// identity is who a connection says it is. Nothing proves it, and several
// connections can share either part. Both are empty until learned.
type identity struct{ uid, callsign string }

// router passes events between the connected clients. Sends are made under mu,
// which is safe because they do not wait, so all clients get events in one order.
type router struct {
	mu      sync.Mutex
	clients map[*Client]identity
}

func newRouter() *router { return &router{clients: map[*Client]identity{}} }

func (r *router) join(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clients[c] = identity{}
}

// leave comes after the client's last route call, which would add it again.
func (r *router) leave(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.clients, c)
}

// route handles one event from a joined client. Its error means that the event
// cannot be written and was dropped.
func (r *router) route(from *Client, e cot.Event) error {
	kind := strings.ToLower(e.Type)
	if kind == typePing {
		return queue(from, pong(time.Now()))
	}
	if consumed[kind] || strings.HasPrefix(kind, missionPrefix) {
		return nil
	}
	contact, _ := e.Contact()
	to := readAudience(e.Dests())
	e = e.WithoutMarti()
	doc, err := e.Marshal()
	if err != nil {
		return err
	}
	reached := r.deliver(from, identity{e.UID, contact.Callsign}, contact.Endpoint != "", to, doc)
	// Only chat itself is reported. ATAK sends receipts by itself, so answering
	// an undelivered one could go on without end.
	if reached || to.everyone || e.Type != typeChat {
		return nil
	}
	e.Type = typeChatFailed
	return queue(from, e)
}

// deliver learns from's identity when the event has an endpoint, then queues
// doc for its audience and tells whether that was anyone.
func (r *router) deliver(from *Client, sender identity, hasEndpoint bool, to audience, doc []byte) (reached bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Another uid is a marker or someone else's report, not a new name.
	if known := r.clients[from]; hasEndpoint && sender.callsign != "" && (known.uid == "" || known.uid == sender.uid) {
		r.clients[from] = sender
	}
	for c, id := range r.clients {
		if to.everyone && c != from || to.names(id) {
			c.Send(doc)
			reached = true
		}
	}
	return reached
}

// audience is who an event is for. With neither everyone nor a name it is for
// somebody this server cannot reach.
type audience struct {
	everyone        bool
	callsigns, uids []string // none empty
}

func (a audience) names(id identity) bool {
	return slices.Contains(a.callsigns, id.callsign) || slices.Contains(a.uids, id.uid)
}

func readAudience(dests []cot.Dest) audience {
	var a audience
	streaming, unsupported := false, false
	for _, d := range dests {
		switch {
		case d.Callsign == allStreaming:
			streaming = true
		case d.Callsign != "":
			a.callsigns = append(a.callsigns, d.Callsign)
		case d.Publish == "" && d.UID != "":
			a.uids = append(a.uids, d.UID)
		default: // an endpoint, a mission, or a form Dests does not read, such as a group
			unsupported = true
		}
	}
	if streaming {
		a.callsigns = nil
	}
	a.everyone = len(a.callsigns) == 0 && len(a.uids) == 0 && !unsupported
	return a
}

func queue(to *Client, e cot.Event) error {
	doc, err := e.Marshal()
	if err != nil {
		return err
	}
	to.Send(doc)
	return nil
}

func pong(now time.Time) cot.Event {
	return cot.Event{
		UID: "takPong", Type: typePong, How: "h-g-i-g-o",
		Time: now, Start: now, Stale: now.Add(20 * time.Second),
		Point: cot.Point{CE: 9999999, LE: 9999999},
	}
}
