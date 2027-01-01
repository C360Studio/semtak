package takstream

import (
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/c360studio/semtak/internal/cot"
)

// message is an event to route, in the terms of the specification.
type message struct {
	kind, uid          string
	callsign, endpoint string
	dests              []string // the attributes of each dest
}

// document writes the message with a serial number that survives forwarding.
func (m message) document(serial int) string {
	marti := ""
	if m.dests != nil {
		marti = "<marti>"
		for _, d := range m.dests {
			marti += "<dest " + d + "/>"
		}
		marti += "</marti>"
	}
	return fmt.Sprintf(`<event version="2.0" uid="%s" type="%s" how="m-g" time="2027-01-01T00:00:00Z" start="2027-01-01T00:00:00Z" stale="2027-01-01T00:05:00Z">`+
		`<point lat="1" lon="2" hae="0" ce="1" le="1"/><detail>%s<contact callsign="%s" endpoint="%s"/><serial n="%d"/></detail></event>`,
		m.uid, m.kind, marti, m.callsign, m.endpoint, serial)
}

func report(uid, callsign string) message {
	return message{kind: "a-f-G-U-C", uid: uid, callsign: callsign, endpoint: "*:-1:stcp"}
}

func to(kind string, dests ...string) message { return message{kind: kind, uid: "x", dests: dests} }

// bench is a router with clients whose queues the test reads.
type bench struct {
	t *testing.T
	*router
	serial int
}

func newBench(t *testing.T) *bench { return &bench{t: t, router: newRouter()} }

func (b *bench) client() *Client {
	conn, peer := net.Pipe()
	b.t.Cleanup(func() { conn.Close(); peer.Close() })
	c := newClient(&x509.Certificate{}, conn, 10000, slog.New(slog.DiscardHandler))
	b.join(c)
	return c
}

// reporting returns a joined client for each callsign, whose uid is the callsign
// followed by "-uid", with nothing queued.
func (b *bench) reporting(callsigns ...string) []*Client {
	var out []*Client
	for _, callsign := range callsigns {
		c := b.client()
		b.send(c, report(callsign+"-uid", callsign))
		out = append(out, c)
	}
	for _, c := range out {
		received(b.t, c)
	}
	return out
}

func (b *bench) send(from *Client, m message) {
	b.t.Helper()
	b.serial++
	e, err := cot.Parse([]byte(m.document(b.serial)))
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.route(from, e); err != nil {
		b.t.Fatal(err)
	}
}

var facts = regexp.MustCompile(` type="([^"]*)"(?s:.*<serial n="(\d+)")?`)

// received empties a client's queue and lists each event as its type and serial.
func received(t *testing.T, c *Client) []string {
	t.Helper()
	var out []string
	for doc, ok := c.take(); ok; doc, ok = c.take() {
		if strings.Contains(string(doc), "marti") {
			t.Errorf("sent with its addressees: %s", doc)
		}
		if _, err := cot.Parse(doc); err != nil {
			t.Errorf("sent something unreadable: %v", err)
		}
		m := facts.FindStringSubmatch(string(doc))
		out = append(out, m[1]+" "+m[2])
	}
	return out
}

// expect checks what each client received of the last message sent: the type it
// arrived with, or "" for nothing.
func (b *bench) expect(name string, clients []*Client, kinds ...string) {
	b.t.Helper()
	for i, c := range clients {
		var want []string
		if kinds[i] != "" {
			want = []string{fmt.Sprintf("%s %d", kinds[i], b.serial)}
		}
		if got := received(b.t, c); !slices.Equal(got, want) {
			b.t.Errorf("%s: client %d received %q, want %q", name, i, got, want)
		}
	}
}

// spec: message-routing / Broadcast
// spec: message-routing / Directed delivery
// spec: message-routing / Addressee forms
// spec: message-routing / Undeliverable chat
func TestAudience(t *testing.T) {
	const m, chat = "a-n-G", "b-t-f"
	for name, tc := range map[string]struct {
		send message
		want [4]string // for A, which sends, B, C, and another client named C
	}{
		"no marti":                       {to(m), [4]string{"", m, m, m}},
		"empty marti":                    {message{kind: m, uid: "x", dests: []string{}}, [4]string{"", m, m, m}},
		"callsign":                       {to(m, `callsign="B"`), [4]string{"", m, "", ""}},
		"callsign twice held":            {to(m, `callsign="C"`), [4]string{"", "", m, m}},
		"callsign in another case":       {to(m, `callsign="b"`), [4]string{}},
		"uid":                            {to(m, `uid="B-uid"`), [4]string{"", m, "", ""}},
		"uid as a callsign":              {to(m, `callsign="B-uid"`), [4]string{}},
		"one client by both, and others": {to(m, `callsign="B"`, `uid="B-uid"`, `uid="nobody"`, `callsign="C"`), [4]string{"", m, m, m}},
		"the sender":                     {to(m, `callsign="A"`), [4]string{m, "", "", ""}},
		"callsign before uid":            {to(m, `uid="C-uid" callsign="B"`), [4]string{"", m, "", ""}},
		"publish before uid":             {to(m, `uid="C-uid" publish="p"`), [4]string{}},
		"uid before mission":             {to(m, `mission="M" uid="B-uid"`), [4]string{"", m, "", ""}},
		"mission only":                   {to(m, `mission="M"`), [4]string{}},
		"group only":                     {to(m, `group="G"`), [4]string{}},
		"endpoint only":                  {to(m, `publish="1.2.3.4:4242:tcp"`), [4]string{}},
		"everyone":                       {to(m, `callsign="All Streaming"`), [4]string{"", m, m, m}},
		"everyone and a callsign":        {to(m, `callsign="B"`, `callsign="All Streaming"`), [4]string{"", m, m, m}},
		"everyone and a uid":             {to(m, `callsign="All Streaming"`, `uid="B-uid"`, `callsign="C"`), [4]string{"", m, "", ""}},
		"everyone and a mission":         {to(m, `callsign="All Streaming"`, `mission="M"`), [4]string{}},
		"chat to everyone":               {to(chat), [4]string{"", chat, chat, chat}},
		"chat to one":                    {to(chat, `callsign="B"`), [4]string{"", chat, "", ""}},
		"chat to nobody":                 {to(chat, `callsign="gone"`), [4]string{"b-t-f-s", "", "", ""}},
		"chat to a mission":              {to(chat, `mission="M"`), [4]string{"b-t-f-s", "", "", ""}},
		"chat to one of two":             {to(chat, `callsign="gone"`, `callsign="B"`), [4]string{"", chat, "", ""}},
		"receipt to nobody":              {to("b-t-f-d", `callsign="gone"`), [4]string{}},
		"failure to nobody":              {to("b-t-f-s", `callsign="gone"`), [4]string{}},
		"receipt to one":                 {to("b-t-f-r", `callsign="B"`), [4]string{"", "b-t-f-r", "", ""}},
	} {
		b := newBench(t)
		clients := b.reporting("A", "B", "C", "C")
		b.client() // has not reported, so nothing may name it
		b.send(clients[0], tc.send)
		b.expect(name, clients, tc.want[:]...)
	}
	b := newBench(t)
	alone := b.client()
	b.send(alone, to(chat))
	b.expect("chat to everyone, with nobody there", []*Client{alone}, "")
}

// spec: message-routing / Undeliverable chat
// spec: message-routing / Forwarded content
func TestFailedChatKeepsItsContent(t *testing.T) {
	const start = `<event version="2.0" uid="GeoChat.1" type="%s" how="h-g-i-g-o" time="2027-01-01T00:00:00.000Z" start="2027-01-01T00:00:00.000Z" stale="2027-01-02T00:00:00.000Z" access="Undefined">` +
		`<point lat="1.5" lon="2" hae="0" ce="1" le="1"/>`
	const chat = `<__chat id='g'><chatgrp uid0="A" uid1="B" /></__chat>`
	b := newBench(t)
	from := b.client()
	e, err := cot.Parse([]byte(fmt.Sprintf(start, "b-t-f") + `<detail>` + chat + `<marti><dest callsign="B"/></marti><remarks>hi &amp; bye</remarks></detail></event>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.route(from, e); err != nil {
		t.Fatal(err)
	}
	got, _ := from.take()
	want := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + fmt.Sprintf(start, "b-t-f-s") + `<detail>` + chat + `<remarks>hi &amp; bye</remarks></detail></event>`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// spec: message-routing / Client identity
func TestIdentity(t *testing.T) {
	marker := func(endpoint string) message {
		return message{kind: "a-h-G", uid: "marker", callsign: "HOUSE", endpoint: endpoint}
	}
	for name, tc := range map[string]struct {
		reports       []message
		named, absent string // dest attributes
	}{
		"callsign changed":             {[]message{report("u", "ALPHA"), report("u", "BRAVO")}, `callsign="BRAVO"`, `callsign="ALPHA"`},
		"marker without an endpoint":   {[]message{report("u", "ALPHA"), marker("")}, `callsign="ALPHA"`, `callsign="HOUSE"`},
		"marker with an endpoint":      {[]message{report("u", "ALPHA"), marker("e")}, `callsign="ALPHA"`, `callsign="HOUSE"`},
		"that marker by uid":           {[]message{report("u", "ALPHA"), marker("e")}, `uid="u"`, `uid="marker"`},
		"marker before the report":     {[]message{marker(""), report("u", "ALPHA")}, `callsign="ALPHA"`, `uid="marker"`},
		"same uid, no endpoint":        {[]message{report("u", "ALPHA"), {kind: "a-f-G", uid: "u", callsign: "BRAVO"}}, `callsign="ALPHA"`, `callsign="BRAVO"`},
		"same uid, no callsign":        {[]message{report("u", "ALPHA"), {kind: "a-f-G", uid: "u", endpoint: "e"}}, `callsign="ALPHA"`, `callsign="BRAVO"`},
		"any type":                     {[]message{{kind: "b-x", uid: "u", callsign: "ALPHA", endpoint: "e"}}, `callsign="ALPHA"`, `callsign="BRAVO"`},
		"a ping does not identify":     {[]message{{kind: "t-x-c-t", uid: "p", callsign: "PING", endpoint: "e"}, report("u", "ALPHA")}, `callsign="ALPHA"`, `callsign="PING"`},
		"its own report is no mention": {[]message{report("u", "ALPHA")}, `uid="u"`, `uid="ALPHA"`},
	} {
		b := newBench(t)
		both := []*Client{b.client(), b.client()}
		for _, r := range tc.reports {
			b.send(both[1], r)
		}
		received(t, both[0])
		received(t, both[1])
		b.send(both[0], to("a-n", tc.named))
		b.expect(name, both, "", "a-n")
		b.send(both[0], to("a-n", tc.absent))
		b.expect(name+", the other", both, "", "")
		b.leave(both[1])
		b.send(both[0], to("b-t-f", tc.named))
		b.expect(name+", after it left", both, "b-t-f-s", "")
		b.send(both[0], to("a-n"))
		b.expect(name+", to everyone after it left", both, "", "")
	}
}

// spec: message-routing / Control types
func TestControlTypes(t *testing.T) {
	for _, kind := range []string{
		"t-x-c-t", "t-x-c-t-r", "t-x-takp-v", "t-x-takp-q", "t-x-takp-r", "t-x-c-m", "t-x-c-i-e", "t-x-c-i-d",
		"t-x-c-f", "t-b", "t-b-a", "t-b-c", "t-b-q", "t-x-g-c", "t-x-m-c", "t-x-m-",
	} {
		for _, kind := range []string{kind, strings.ToUpper(kind)} {
			for _, dests := range [][]string{nil, {`callsign="B"`}} {
				b := newBench(t)
				both := b.reporting("A", "B")
				b.send(both[0], message{kind: kind, uid: "x", dests: dests})
				if strings.EqualFold(kind, "t-x-c-t") {
					if got := received(t, both[0]); !slices.Equal(got, []string{"t-x-c-t-r "}) {
						t.Errorf("%s: the sender received %q, want one pong", kind, got)
					}
				}
				b.expect(kind, both, "", "")
			}
		}
	}
	for _, kind := range []string{"t-x-d-d", "t-k-d", "t-x-c", "t-x-m", "t-b-x", "t-x-c-t-x"} {
		b := newBench(t)
		both := b.reporting("A", "B")
		b.send(both[0], to(kind))
		b.expect(kind, both, "", kind)
	}
}

// The clock of a synctest bubble starts at midnight on 2000-01-01.
//
// spec: message-routing / Control types
func TestPong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		c := b.client()
		b.send(c, to("t-x-c-t"))
		got, _ := c.take()
		want := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<event version="2.0" uid="takPong" type="t-x-c-t-r" how="h-g-i-g-o" ` +
			`time="2000-01-01T00:00:00.000Z" start="2000-01-01T00:00:00.000Z" stale="2000-01-01T00:00:20.000Z">` +
			`<point lat="0" lon="0" hae="0" ce="9999999" le="9999999"/></event>`
		if string(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
}

// modelClient is what the specification says about one connection: everything it
// sent, and what it must have received.
type modelClient struct {
	*Client
	sent []message
	want []string
}

// named reads the identity out of the whole history each time.
func (m *modelClient) named() (uid, callsign string) {
	for _, s := range m.sent {
		full := s.callsign != "" && s.endpoint != "" && s.kind != "t-x-c-t" && s.kind != "t-x-takp-v"
		if full && uid == "" {
			uid = s.uid
		}
		if full && s.uid == uid {
			callsign = s.callsign
		}
	}
	return uid, callsign
}

// predict adds what each open client must receive of m, sent by from, and
// returns what it found happening.
func predict(open []*modelClient, from *modelClient, m message, serial int) []string {
	switch m.kind {
	case "t-x-c-t":
		from.want = append(from.want, "t-x-c-t-r ")
		return []string{"ping"}
	case "t-x-takp-v":
		return []string{"consumed"}
	}
	arrives := fmt.Sprintf("%s %d", m.kind, serial)
	var found []string
	// What is left to look at once callsigns do not count.
	dests := m.dests
	if slices.Contains(dests, `callsign="All Streaming"`) {
		dests = slices.DeleteFunc(slices.Clone(dests), func(d string) bool { return strings.HasPrefix(d, "callsign") })
		found = append(found, "all streaming")
	}
	if len(dests) == 0 {
		for _, c := range open {
			if c != from {
				c.want = append(c.want, arrives)
			}
		}
		return append(found, "broadcast")
	}
	count := 0
	for _, c := range open {
		times := c.timesNamed(dests)
		if times == 0 {
			continue
		}
		c.want = append(c.want, arrives)
		count++
		if times > 1 {
			found = append(found, "named twice")
		}
		if c == from {
			found = append(found, "named itself")
		}
	}
	switch {
	case count > 1:
		return append(found, "several")
	case count == 1:
		return append(found, "one")
	case m.kind == "b-t-f":
		from.want = append(from.want, fmt.Sprintf("b-t-f-s %d", serial))
		return append(found, "failed chat")
	}
	return append(found, "dropped")
}

func (m *modelClient) timesNamed(dests []string) (times int) {
	uid, callsign := m.named()
	for _, d := range dests {
		d, _, _ = strings.Cut(d, `" `) // only its first attribute counts
		d = strings.TrimSuffix(d, `"`)
		if uid != "" && (d == `callsign="`+callsign || d == `uid="`+uid) {
			times++
		}
	}
	return times
}

// randomMessage draws from few names, so that they often meet.
func randomMessage(random *rand.Rand) message {
	pick := func(from ...string) string { return from[random.IntN(len(from))] }
	m := message{kind: pick("a-f", "b-t-f", "b-t-f", "b-t-f-d", "t-x-c-t", "t-x-takp-v"), uid: pick("1", "2", "3")}
	if random.IntN(2) == 0 {
		m.callsign, m.endpoint = pick("", "A", "B", "C"), pick("", "e", "e", "e")
	}
	for range random.IntN(4) {
		m.dests = append(m.dests, pick(`callsign="A"`, `callsign="B"`, `callsign="C"`, `callsign="A" uid="2"`,
			`uid="1"`, `uid="2"`, `uid="3"`, `callsign="All Streaming"`, `mission="A"`, `group="A"`))
	}
	return m
}

// Random histories of a few clients against the model, which is written from the
// specification.
//
// spec: message-routing / Broadcast
// spec: message-routing / Client identity
// spec: message-routing / Directed delivery
// spec: message-routing / Addressee forms
// spec: message-routing / Undeliverable chat
// spec: message-routing / Control types
func TestRoutingMatchesModel(t *testing.T) {
	reached := map[string]int{}
	for seed := range uint64(120) {
		random := rand.New(rand.NewPCG(seed, 11))
		b := newBench(t)
		var open, all []*modelClient
		for range 60 {
			if len(open) == 0 || len(open) < 5 && random.IntN(8) == 0 {
				c := &modelClient{Client: b.client()}
				open, all = append(open, c), append(all, c)
				continue
			}
			i := random.IntN(len(open))
			from := open[i]
			if random.IntN(15) == 0 {
				b.leave(from.Client)
				open = slices.Delete(open, i, i+1)
				reached["left"]++
				continue
			}
			m := randomMessage(random)
			_, before := from.named()
			from.sent = append(from.sent, m)
			if _, after := from.named(); before != "" && before != after {
				reached["renamed"]++
			}
			b.send(from.Client, m)
			for _, outcome := range predict(open, from, m, b.serial) {
				reached[outcome]++
			}
		}
		for i, c := range all {
			if got := received(t, c.Client); !slices.Equal(got, c.want) {
				t.Fatalf("seed %d, client %d:\ngot  %q\nwant %q", seed, i, got, c.want)
			}
		}
	}
	for _, outcome := range []string{"left", "renamed", "ping", "consumed", "all streaming", "broadcast", "named twice", "named itself", "several", "one", "failed chat", "dropped"} {
		if reached[outcome] < 20 {
			t.Errorf("reached %q %d times, want 20 or more", outcome, reached[outcome])
		}
	}
}

// spec: message-routing / Broadcast
func TestConcurrentSendersKeepOrder(t *testing.T) {
	const senders, each = 8, 100
	b := newBench(t)
	watching := []*Client{b.client(), b.client()}
	var clients []*Client
	for range senders { // all before the first send, which each must receive
		clients = append(clients, b.client())
	}
	var sending sync.WaitGroup
	for s, c := range clients {
		sending.Go(func() {
			for i := range each {
				e, err := cot.Parse([]byte(report(fmt.Sprint(s), "S").document(s*each + i)))
				if err == nil {
					err = b.route(c, e)
				}
				if err != nil {
					t.Error(err)
				}
				passing := newClient(&x509.Certificate{}, c.raw, 10, c.log)
				b.join(passing)
				b.leave(passing)
			}
		})
	}
	sending.Wait()
	check := func(got []string, want int, own int) {
		t.Helper()
		last := map[int]int{}
		for _, line := range got {
			var n int
			if _, err := fmt.Sscanf(line, "a-f-G-U-C %d", &n); err != nil {
				t.Fatal(err)
			}
			from := n / each
			if before, ok := last[from]; ok && n != before+1 || !ok && n%each != 0 || from == own {
				t.Fatalf("client %d received %d after %d", own, n, before)
			}
			last[from] = n
		}
		if len(got) != want {
			t.Errorf("client %d received %d events, want %d", own, len(got), want)
		}
	}
	first, second := received(t, watching[0]), received(t, watching[1])
	check(first, senders*each, -1)
	if !slices.Equal(first, second) {
		t.Error("two clients received the same events in different orders")
	}
	for s, c := range clients {
		check(received(t, c), (senders-1)*each, s)
	}
}

// An event that is accepted but would be over 65,536 bytes when written.
//
// spec: message-routing / Forwarded content
func TestEventTooLargeToWriteIsAnError(t *testing.T) {
	b := newBench(t)
	both := []*Client{b.client(), b.client()}
	e, err := cot.Parse([]byte(strings.Replace(report("x", "A").document(0), `uid="x"`, `uid='`+strings.Repeat(`"`, 20000)+`'`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.route(both[0], e); !errors.Is(err, cot.ErrTooLarge) {
		t.Errorf("route = %v, want ErrTooLarge", err)
	}
	b.expect("too large", both, "", "")
}

// peer is a TAK client over TLS.
type peer struct {
	t      *testing.T
	conn   net.Conn
	events *cot.Reader
}

// admitted connects to a listener that routes, and waits until it has joined.
func (h *harness) admitted(user string) *peer {
	h.t.Helper()
	conn, err := h.dial(userCert(h.t, h.set.CADir, user))
	if err != nil {
		h.t.Fatal(err)
	}
	p := &peer{h.t, conn, cot.NewReader(conn, cot.MaxEventBytes)}
	p.ping()
	return p
}

func (p *peer) next(kind, uid string) cot.Event {
	p.t.Helper()
	doc, err := p.events.Next()
	if err != nil {
		p.t.Fatalf("waiting for %s from %s: %v", kind, uid, err)
	}
	e, err := cot.Parse(doc)
	if err != nil || e.Type != kind || e.UID != uid {
		p.t.Fatalf("received %s %s, %v, want %s %s", e.Type, e.UID, err, kind, uid)
	}
	return e
}

// ping fails the test if anything was sent to the client before the answer.
func (p *peer) ping() {
	p.t.Helper()
	send(p.t, p.conn, message{kind: "t-x-c-t", uid: "me-ping"}.document(0))
	p.next("t-x-c-t-r", "takPong")
}

// spec: message-routing / Broadcast
// spec: message-routing / Directed delivery
// spec: message-routing / Undeliverable chat
// spec: message-routing / Control types
// spec: message-routing / Client identity
// spec: message-routing / Forwarded content
func TestClientsSeeEachOtherOverTLS(t *testing.T) {
	dir := newAuthority(t, "alice", "bob", "carol")
	h := start(t, dir, "", func(l *listener) { l.route = l.router.route })
	alice, bob, carol := h.admitted("alice"), h.admitted("bob"), h.admitted("carol")

	send(t, bob.conn, report("bob-uid", "BOB").document(1))
	alice.next("a-f-G-U-C", "bob-uid")
	carol.next("a-f-G-U-C", "bob-uid")
	for _, p := range []*peer{alice, bob, carol} {
		p.ping() // bob's report did not come back, and no ping reached another
	}

	chat := message{kind: "b-t-f", uid: "chat", dests: []string{`callsign="BOB"`}}
	send(t, alice.conn, chat.document(2))
	if got := bob.next("b-t-f", "chat"); len(got.Dests()) != 0 {
		t.Errorf("forwarded with its addressees: %s", got.Detail)
	}
	alice.ping()
	carol.ping()

	// Accepted, but too large once written: only that event is lost.
	send(t, alice.conn, strings.Replace(report("x", "A").document(3), `uid="x"`, `uid='`+strings.Repeat(`"`, 14000)+`'`, 1))
	send(t, alice.conn, to("a-n").document(4))
	bob.next("a-n", "x")
	carol.next("a-n", "x")
	if !strings.Contains(h.log.String(), "dropped a bad event") {
		t.Errorf("the loss is not logged:\n%s", h.log)
	}

	_ = bob.conn.Close()
	eventually(t, "bob has left", func() bool { return h.open() == 2 })
	send(t, alice.conn, chat.document(5))
	alice.next("b-t-f-s", "chat")
	carol.ping()
	_ = alice.conn.Close()
	eventually(t, "the bad event counted", func() bool {
		return strings.Contains(h.log.String(), "events=6 bad_events=1")
	})
}

// A new listener routes: nothing but the tests replaces its function.
//
// spec: message-routing / Broadcast
func TestListenerRoutesByDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, err := newListener([]byte(`{}`), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		h := &harness{listener: l, t: t}
		_, one, closed := piped(h, "one")
		_, two, alsoClosed := piped(h, "two")
		send(t, one, event("hello"))
		_ = two.SetReadDeadline(time.Now().Add(time.Minute))
		if doc, err := cot.NewReader(two, cot.MaxEventBytes).Next(); err != nil || !strings.Contains(string(doc), "hello") {
			t.Errorf("read %q, %v", doc, err)
		}
		one.Close()
		two.Close()
		<-closed
		<-alsoClosed
		if n := len(l.router.clients); n != 0 {
			t.Errorf("%d clients left in the router", n)
		}
	})
}
