package cot

import (
	"reflect"
	"strings"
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

// An extension may use the same local names in its own namespace. It must
// neither replace a value nor add one.
//
// spec: cot-codec / Detail access
func TestDetailAccessIgnoresExtensionNames(t *testing.T) {
	for name, attrs := range map[string]func(names ...string) string{
		"extension last": func(names ...string) string {
			out := ""
			for _, n := range names {
				out += " " + n + `="ours" x:` + n + `="theirs"`
			}
			return out
		},
		"extension first": func(names ...string) string {
			out := ""
			for _, n := range names {
				out += " x:" + n + `="theirs" ` + n + `="ours"`
			}
			return out
		},
	} {
		contact := attrs("callsign", "endpoint")
		group := attrs("name", "role")
		takv := attrs("platform", "version", "device", "os")
		dest := attrs("callsign", "publish", "uid", "mission")
		ordinary := `<contact` + contact + `/><__group` + group + `/><takv` + takv + `/><marti><dest` + dest + `/></marti>`
		extension := `<x:contact callsign="theirs"/><x:__group name="theirs"/><x:takv os="theirs"/><x:marti><dest uid="theirs"/></x:marti>` +
			`<contact xmlns="urn:x" callsign="theirs"/><marti xmlns="urn:x"><dest uid="theirs"/></marti>`
		for place, children := range map[string]string{
			"before": extension + ordinary,
			"after":  ordinary + extension,
			"inside marti": strings.Replace(ordinary, `<marti>`,
				`<marti><x:dest uid="theirs"/><dest xmlns="urn:x" uid="theirs"/>`, 1),
		} {
			// The prefix may be declared on detail, or on event and so unknown here.
			for _, start := range []string{`<detail xmlns:x="urn:x">`, `<detail>`, `<detail xmlns="urn:cot" xmlns:x="urn:x">`} {
				e := Event{Detail: start + children + `</detail>`}
				gotContact, _ := e.Contact()
				gotGroup, _ := e.Group()
				gotTakv, _ := e.Takv()
				if gotContact != (Contact{"ours", "ours"}) || gotGroup != (Group{"ours", "ours"}) ||
					gotTakv != (Takv{"ours", "ours", "ours", "ours"}) ||
					!reflect.DeepEqual(e.Dests(), []Dest{{"ours", "ours", "ours", "ours"}}) {
					t.Errorf("%s, %s, %s: %+v %+v %+v %+v", name, place, start, gotContact, gotGroup, gotTakv, e.Dests())
				}
			}
		}
		e := Event{Detail: `<detail xmlns:x="urn:x">` + extension + `</detail>`}
		_, c := e.Contact()
		_, g := e.Group()
		_, k := e.Takv()
		if c || g || k || len(e.Dests()) != 0 {
			t.Errorf("extension only: contact %t, group %t, takv %t, dests %v", c, g, k, e.Dests())
		}
	}
	e := Event{Detail: `<detail xmlns:x="urn:x"><contact x:callsign="theirs"/><marti><dest x:uid="theirs"/></marti></detail>`}
	if c, ok := e.Contact(); !ok || c != (Contact{}) {
		t.Errorf("extension attribute only: %+v %t", c, ok)
	}
	if got := e.Dests(); !reflect.DeepEqual(got, []Dest{{}}) {
		t.Errorf("extension attribute only: %+v", got)
	}
}
