package cot

import (
	"encoding/xml"
	"errors"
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

// parsed returns the event whose document goes on with rest after the required
// attributes of its start tag.
func parsed(t *testing.T, rest string) Event {
	t.Helper()
	e, err := Parse([]byte(`<event ` + attrs + rest + `</event>`))
	if err != nil {
		t.Fatalf("%v: %s", err, rest)
	}
	return e
}

// Names in detail depend on declarations made on event, which Detail's own bytes
// do not show. Each case has one value in the event's namespace, "ours".
//
// spec: cot-codec / Detail access
func TestDetailAccessInheritsNamespaces(t *testing.T) {
	const aliased = ` xmlns="urn:cot" xmlns:c="urn:cot">` + point
	// all gives each element the same attributes, so one value marks its origin.
	all := func(prefix, attr, value string) string {
		v := attr + ` callsign="` + value + `" name="` + value + `" os="` + value + `" uid="` + value + `"/>`
		return `<` + prefix + `contact` + v + `<` + prefix + `__group` + v + `<` + prefix + `takv` + v +
			`<` + prefix + `marti><` + prefix + `dest` + v + `</` + prefix + `marti>`
	}
	marti := func(dests string) string { return `<marti>` + dests + `</marti>` }
	for name, c := range map[string]struct {
		rest      string
		destsOnly bool
	}{
		"inherited alias":                {aliased + `<detail>` + all("c:", "", "ours") + `</detail>`, false},
		"aliased detail":                 {aliased + `<c:detail>` + all("", "", "ours") + `</c:detail>`, false},
		"default reset on an element":    {aliased + `<detail>` + all("", ` xmlns=""`, "theirs") + all("", "", "ours") + `</detail>`, false},
		"default override on an element": {aliased + `<detail>` + all("", ` xmlns="urn:x"`, "theirs") + all("", "", "ours") + `</detail>`, false},
		"alias redeclared on detail":     {aliased + `<detail xmlns:c="urn:x">` + all("c:", "", "theirs") + all("", "", "ours") + `</detail>`, false},
		"default redeclared on an alias": {aliased + `<c:detail xmlns="urn:x">` + all("", "", "theirs") + all("c:", "", "ours") + `</c:detail>`, false},
		"no namespace, reset":            {`>` + point + `<detail xmlns:x="urn:x">` + all("x:", "", "theirs") + all("", ` xmlns=""`, "ours") + `</detail>`, false},
		"reset inside marti":             {aliased + `<detail>` + marti(`<dest xmlns="" uid="theirs"/><dest uid="ours"/>`) + `</detail>`, true},
		"alias inside marti":             {aliased + `<detail>` + marti(`<c:dest uid="ours"/>`) + `</detail>`, true},
	} {
		e := parsed(t, c.rest)
		if d := e.Dests(); len(d) != 1 || d[0].UID != "ours" {
			t.Errorf("%s: dests %+v", name, d)
		}
		if c.destsOnly {
			continue
		}
		contact, _ := e.Contact()
		group, _ := e.Group()
		takv, _ := e.Takv()
		if contact.Callsign != "ours" || group.Name != "ours" || takv.OS != "ours" {
			t.Errorf("%s: %+v %+v %+v", name, contact, group, takv)
		}
	}
}

// An extension may use the same local names in its own namespace. It must
// neither replace a value nor add one.
//
// spec: cot-codec / Detail access
func TestDetailAccessIgnoresExtensionNames(t *testing.T) {
	for name, with := range map[string]func(names ...string) string{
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
		contact := with("callsign", "endpoint")
		group := with("name", "role")
		takv := with("platform", "version", "device", "os")
		dest := with("callsign", "publish", "uid", "mission")
		ordinary := `<contact` + contact + `/><__group` + group + `/><takv` + takv + `/><marti><dest` + dest + `/></marti>`
		extension := `<x:contact callsign="theirs"/><x:__group name="theirs"/><x:takv os="theirs"/><x:marti><dest uid="theirs"/></x:marti>` +
			`<contact xmlns="urn:x" callsign="theirs"/><marti xmlns="urn:x"><dest uid="theirs"/></marti>`
		for place, children := range map[string]string{
			"before": extension + ordinary,
			"after":  ordinary + extension,
			"inside marti": strings.Replace(ordinary, `<marti>`,
				`<marti><x:dest uid="theirs"/><dest xmlns="urn:x" uid="theirs"/>`, 1),
		} {
			// The prefix is declared on detail, on event, or nowhere.
			for _, start := range []string{
				`>` + point + `<detail xmlns:x="urn:x">`,
				` xmlns:x="urn:x">` + point + `<detail>`,
				`>` + point + `<detail>`,
				` xmlns="urn:cot" xmlns:x="urn:x">` + point + `<detail>`,
			} {
				e := parsed(t, start+children+`</detail>`)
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

// The outputs are written out by hand.
//
// spec: message-routing / Forwarded content
func TestWithoutMarti(t *testing.T) {
	const plain = `>` + point
	const aliased = ` xmlns="urn:cot" xmlns:c="urn:cot" xmlns:x="urn:x">` + point
	for name, c := range map[string]struct{ start, detail, want string }{
		"no detail":            {plain, ``, ``},
		"none":                 {plain, oddDetail, oddDetail},
		"alone":                {plain, `<detail><marti><dest uid="U"/></marti></detail>`, `<detail></detail>`},
		"self-closed":          {plain, `<detail><marti/></detail>`, `<detail></detail>`},
		"first":                {plain, `<detail k='1'><marti ></marti ><a  b='1' /></detail>`, `<detail k='1'><a  b='1' /></detail>`},
		"last":                 {plain, "<detail>\r\n<a>&#x41;</a>\t<marti/></detail >", "<detail>\r\n<a>&#x41;</a>\t</detail >"},
		"repeated":             {plain, `<detail><marti/><a/><marti><dest callsign="B"/></marti><!-- c --></detail>`, `<detail><a/><!-- c --></detail>`},
		"deeper":               {plain, `<detail><a><marti><dest uid="U"/></marti></a></detail>`, `<detail><a><marti><dest uid="U"/></marti></a></detail>`},
		"marti within marti":   {plain, `<detail><marti><marti/></marti>z</detail>`, `<detail>z</detail>`},
		"alias of the same":    {aliased, `<detail><c:marti/><a/></detail>`, `<detail><a/></detail>`},
		"another namespace":    {aliased, `<detail><x:marti/><marti xmlns="urn:x"/><marti/></detail>`, `<detail><x:marti/><marti xmlns="urn:x"/></detail>`},
		"harmless bracket":     {plain, `<detail>]<marti/>x</detail>`, `<detail>]x</detail>`},
		"harmless brackets":    {plain, `<detail>]]<marti/>x></detail>`, `<detail>]]x></detail>`},
		"brackets at the end":  {plain, `<detail>]]<marti/></detail>`, `<detail>]]</detail>`},
		"one bracket only":     {plain, `<detail>]<marti/>></detail>`, `<detail>]></detail>`},
		"split before >":       {plain, `<detail>]]<marti/>></detail>`, `<detail>]] ></detail>`},
		"split between ]":      {plain, `<detail>]<marti/>]></detail>`, `<detail>] ]></detail>`},
		"two together":         {plain, `<detail>]]<marti/><marti/>></detail>`, `<detail>]] ></detail>`},
		"two cuts":             {plain, `<detail>]<marti/>]<marti/>></detail>`, `<detail>]] ></detail>`},
		"CDATA before the cut": {plain, `<detail><![CDATA[]]]]><marti/>></detail>`, `<detail><![CDATA[]]]]>></detail>`},
	} {
		got := parsed(t, c.start+c.detail).WithoutMarti()
		if got.Detail != c.want {
			t.Errorf("%s: %q, want %q", name, got.Detail, c.want)
		}
		checkWithoutMarti(t, parsed(t, c.start+c.detail))
	}
	if e := (Event{Detail: `<detail><marti/><a>`}); !reflect.DeepEqual(e.WithoutMarti(), e) {
		t.Errorf("a broken detail became %q", e.WithoutMarti().Detail)
	}
}

// checkWithoutMarti holds the removal law for one parsed event and says what
// happened to its detail.
func checkWithoutMarti(t *testing.T, e Event) string {
	t.Helper()
	// split returns the detail's own text, and its children apart from marti.
	split := func(e Event) (text string, others []element, martis int) {
		if e.Detail == "" {
			return "", nil, 0
		}
		doc, err := Event{Attrs: e.Attrs, Detail: e.Detail}.Marshal()
		if err != nil {
			return "", nil, -1 // too large to read back here
		}
		var root element
		if err := xml.Unmarshal(doc, &root); err != nil {
			t.Fatalf("%v: %q", err, e.Detail)
		}
		for _, d := range root.Children {
			if d.XMLName.Local != "detail" {
				continue
			}
			for _, c := range d.Children {
				if c.XMLName == (xml.Name{Space: d.XMLName.Space, Local: "marti"}) {
					martis++
				} else {
					others = append(others, c)
				}
			}
			text = d.Text
		}
		return text, others, martis
	}
	got := e.WithoutMarti()
	if dests := got.Dests(); len(dests) != 0 {
		t.Errorf("still addressed to %+v: %q", dests, got.Detail)
	}
	wasText, wasOthers, removed := split(e)
	gotText, gotOthers, left := split(got)
	if removed < 0 || left < 0 {
		return "oversized"
	}
	if left != 0 || !reflect.DeepEqual(wasOthers, gotOthers) {
		t.Errorf("%d marti left, other children %+v, want %+v", left, gotOthers, wasOthers)
	}
	outcome := "removed"
	switch {
	case removed == 0:
		outcome = "unchanged"
		if got.Detail != e.Detail {
			t.Errorf("%q became %q without a marti", e.Detail, got.Detail)
		}
	case gotText != wasText:
		outcome = "spaced"
		if strings.ReplaceAll(gotText, " ", "") != strings.ReplaceAll(wasText, " ", "") || !strings.Contains(wasText, "]]>") {
			t.Errorf("text %q became %q", wasText, gotText)
		}
	}
	got.UID = "U" // keeps every size but the detail's small
	out, err := got.Marshal()
	if errors.Is(err, ErrTooLarge) {
		return "oversized"
	}
	again, err := Parse(out)
	if err != nil || !reflect.DeepEqual(again, got) {
		t.Errorf("%v: written %+v, read back %+v", err, got, again)
	}
	return outcome
}

// spec: message-routing / Forwarded content
func TestWithoutMartiSeedsReachEveryBranch(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range parseSeeds {
		if e, err := Parse([]byte(s)); err == nil {
			seen[checkWithoutMarti(t, e)] = true
		}
	}
	for _, want := range []string{"unchanged", "removed", "spaced", "oversized"} {
		if !seen[want] {
			t.Errorf("no seed is %s", want)
		}
	}
}
