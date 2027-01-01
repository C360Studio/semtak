package cot

import (
	"reflect"
	"testing"
)

// spec: cot-codec / Detail access
func TestDetailAccess(t *testing.T) {
	e := Event{Detail: `<detail><takv platform="ATAK" version="5" device="d" os="34"/><other/>` +
		`<contact callsign="A&amp;B" endpoint="*:-1:stcp" phone="1"/><contact callsign="second"/>` +
		`<__group name="Cyan" role="HQ"/>` +
		`<marti><dest callsign="one"/><dest uid="two" publish="p" mission="m"/><x><dest uid="deep"/></x></marti></detail>`}
	if got, ok := e.Contact(); !ok || got != (Contact{Callsign: "A&B", Endpoint: "*:-1:stcp"}) {
		t.Errorf("contact %+v %t", got, ok)
	}
	if got, ok := e.Group(); !ok || got != (Group{Name: "Cyan", Role: "HQ"}) {
		t.Errorf("group %+v %t", got, ok)
	}
	if got, ok := e.Takv(); !ok || got != (Takv{Platform: "ATAK", Version: "5", Device: "d", OS: "34"}) {
		t.Errorf("takv %+v %t", got, ok)
	}
	if got, want := e.Dests(), []Dest{{Callsign: "one"}, {UID: "two", Publish: "p", Mission: "m"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("dests %+v, want %+v", got, want)
	}
}

// spec: cot-codec / Detail access
func TestDetailAccessAbsent(t *testing.T) {
	for name, detail := range map[string]string{
		"no detail":      ``,
		"empty detail":   `<detail/>`,
		"only nested":    `<detail><x><contact callsign="A"/><__group name="Red"/><takv os="1"/><marti><dest uid="U"/></marti></x></detail>`,
		"broken by hand": `<detail><contact callsign="A"/>`,
	} {
		e := Event{Detail: detail}
		_, contact := e.Contact()
		_, group := e.Group()
		_, takv := e.Takv()
		if contact || group || takv || len(e.Dests()) != 0 {
			t.Errorf("%s: contact %t, group %t, takv %t, dests %v", name, contact, group, takv, e.Dests())
		}
	}
	if _, ok := (Event{Detail: `<detail><contact/></detail>`}).Contact(); !ok {
		t.Error("an empty contact element was reported as absent")
	}
	if got := (Event{Detail: `<detail><marti/></detail>`}).Dests(); len(got) != 0 {
		t.Errorf("empty marti gave %v", got)
	}
}
