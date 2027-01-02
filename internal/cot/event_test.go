package cot

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	attrs = `version="2.0" uid="U" type="a-f-G" how="m-g" time="2026-01-02T03:04:05.006Z" start="2026-01-02T03:04:05.006Z" stale="2026-01-02T03:05:05.006Z"`
	point = `<point lat="1.5" lon="-2.25" hae="9999999" ce="10" le="9999999"/>`
	decl  = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
)

// oddDetail mixes what a re-encoder would normalise: quotes, spacing, line ends,
// character references, CDATA, comments, prefixes and an empty element pair.
const oddDetail = "<detail  k='1'>\r\n\t<contact callsign=\"A&amp;B\"  endpoint='*:-1:stcp' />" +
	"<x:odd x:z = '&#39;\"'  >&#x41;<![CDATA[<raw>]]><!-- c --><?pi d?></x:odd><e></e></detail>"

// spec: cot-codec / Event parsing
func TestParseReadsEveryPart(t *testing.T) {
	doc := `<?xml version='1.0' encoding='UTF-8' standalone='yes'?>
<event xmlns:x="urn:x" version="2.0" uid="a&lt;b" type="a-f-G-U-C" how="h-e" access="Undefined"
 time="2026-01-02T05:04:05.1239+02:00" start="2026-01-02T03:04:05Z" stale="2026-01-02T03:05:05.006Z" x:q="7">
 <point lat="-90" lon=" 180 " hae="1e2" ce="9999999.0" le="0"/>
 ` + oddDetail + `
</event>
`
	got, err := Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	want := Event{
		Version: "2.0", UID: "a<b", Type: "a-f-G-U-C", How: "h-e",
		Time:  time.Date(2026, 1, 2, 3, 4, 5, 123e6, time.UTC),
		Start: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Stale: time.Date(2026, 1, 2, 3, 5, 5, 6e6, time.UTC),
		Attrs: []xml.Attr{
			{Name: xml.Name{Space: "xmlns", Local: "x"}, Value: "urn:x"},
			{Name: xml.Name{Local: "access"}, Value: "Undefined"},
			{Name: xml.Name{Space: "x", Local: "q"}, Value: "7"},
		},
		Point:  Point{Lat: -90, Lon: 180, HAE: 100, CE: 9999999, LE: 0},
		Detail: oddDetail,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// spec: cot-codec / Event parsing
func TestParseAccepts(t *testing.T) {
	for name, doc := range map[string]string{
		"no detail":          `<event ` + attrs + `>` + point + `</event>`,
		"no version":         strings.Replace(`<event `+attrs+`>`+point+`</event>`, `version="2.0" `, "", 1),
		"self-closed detail": `<event ` + attrs + `>` + point + `<detail/></event>`,
		"zero point":         `<event ` + attrs + `><point lat="0" lon="0" hae="0" ce="0" le="0"/></event>`,
		"deepest nesting":    `<event ` + attrs + `>` + point + nested(32) + `</event>`,
	} {
		e, err := Parse([]byte(doc))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if e.Version != "2.0" {
			t.Errorf("%s: version %q, want 2.0", name, e.Version)
		}
	}
}

// nested returns a detail whose deepest element is at the given depth, counting
// event as 1 and detail as 2.
func nested(depth int) string {
	return "<detail>" + strings.Repeat("<a>", depth-2) + strings.Repeat("</a>", depth-2) + "</detail>"
}

func refused(t *testing.T, doc, part string) {
	t.Helper()
	e, err := Parse([]byte(doc))
	if err == nil {
		t.Errorf("accepted, want an error naming %q: %s", part, doc)
		return
	}
	if !strings.Contains(err.Error(), part) {
		t.Errorf("error %q does not name %q", err, part)
	}
	if !reflect.DeepEqual(e, Event{}) {
		t.Errorf("returned an event with the error %v", err)
	}
}

// spec: cot-codec / Event parsing
func TestParseRefusesMissingOrInvalidParts(t *testing.T) {
	good := `<event ` + attrs + `>` + point + `<detail/></event>`
	for _, c := range []struct{ old, new, part string }{
		{`uid="U"`, ``, "uid"},
		{`uid="U"`, `uid=" "`, "uid"},
		{`uid="U"`, `x:uid="U"`, "uid"},
		{`type="a-f-G"`, ``, "type"},
		{`how="m-g"`, `how=""`, "how"},
		{` time="2026-01-02T03:04:05.006Z"`, ``, "time"},
		{` start="2026-01-02T03:04:05.006Z"`, ` start="2026-01-02T03:04:05.006"`, "start"},
		{` stale="2026-01-02T03:05:05.006Z"`, ` stale="tomorrow"`, "stale"},
		{` stale="2026-01-02T03:05:05.006Z"`, ` stale="0000-01-01T00:00:00+01:00"`, "stale"},
		{` stale="2026-01-02T03:05:05.006Z"`, ` stale="9999-12-31T23:59:59-01:00"`, "stale"},
		{point, ``, "point"},
		{point, point + point, "point"},
		{point + `<detail/>`, `<detail>` + point + `</detail>`, "point"},
		{`lat="1.5" `, ``, "lat"},
		{`lat="1.5"`, `lat="90.0001"`, "lat"},
		{`lat="1.5"`, `lat="NaN"`, "lat"},
		{`lon="-2.25"`, `lon="-180.0001"`, "lon"},
		{`lon="-2.25"`, `lon="east"`, "lon"},
		{`hae="9999999"`, `hae="Inf"`, "hae"},
		{`hae="9999999"`, `hae="NaN"`, "hae"},
		{`ce="10"`, `ce=""`, "ce"},
		{`le="9999999"`, ``, "le"},
		{`<detail/>`, `<detail/><detail/>`, "detail"},
		{good, `<events ` + attrs + `>` + point + `</events>`, "events"},
		{good, ` `, "event"},
	} {
		if !strings.Contains(good, c.old) {
			t.Fatalf("case does not apply: %q", c.old)
		}
		refused(t, strings.Replace(good, c.old, c.new, 1), c.part)
	}
}

// spec: cot-codec / Malformed XML
func TestParseRefusesMalformedXML(t *testing.T) {
	with := func(detail string) string { return `<event ` + attrs + `>` + point + detail + `</event>` }
	for _, c := range []struct{ doc, part string }{
		{with(`<detail><contact callsign="A" callsign="B"/></detail>`), "callsign"},
		{with(`<detail><a xmlns:p="u" xmlns:q="u" p:twin="1" q:twin="2"/></detail>`), "twin"},
		{strings.Replace(with(``), `uid="U"`, `uid="U" uid="V"`, 1), "uid"},
		{strings.Replace(with(``), `lat="1.5"`, `lat="1.5" lat="2"`, 1), "lat"},
		{with(`<detail><a></b></detail>`), "syntax"},
		{with(`<detail>&nope;</detail>`), "nope"},
		{with("<detail>\xff</detail>"), "UTF-8"},
		{strings.TrimSuffix(with(``), `</event>`), "syntax"},
		{with(`<detail><?XML version="1.0"?></detail>`), "declaration"},
		{with(``) + `<event/>`, "root"},
		{with(``) + `x`, "outside"},
		{`x` + with(``), "outside"},
		{with(``) + `<!--after-->`, "outside"},
		{with(``) + `<?after ok?>`, "outside"},
		{with(``) + `<![CDATA[ ]]>`, "outside"},
		{with(``) + `&#32;`, "outside"},
		{with(``) + "\u00a0", "outside"},
		{with(``) + "\n<!--after-->", "outside"},
		{`&#32;` + with(``), "outside"},
		{`<![CDATA[ ]]>` + with(``), "outside"},
	} {
		refused(t, c.doc, c.part)
	}
	if _, err := Parse([]byte(" <!--before-->" + with(``) + " \t\r\n")); err != nil {
		t.Errorf("comment before and whitespace after: %v", err)
	}
	// The same attribute name on two elements, or in two namespaces, is legal.
	if _, err := Parse([]byte(with(`<detail><a xmlns:p="u" b="1" p:b="2"/><a b="1"/></detail>`))); err != nil {
		t.Error(err)
	}
}

// spec: cot-codec / Content that disconnects a receiver
func TestParseRefusesContentThatDisconnects(t *testing.T) {
	with := func(detail string) string { return `<event ` + attrs + `>` + point + detail + `</event>` }
	refused(t, with(`<detail><!DOCTYPE a></detail>`), "directive")
	refused(t, `<!DOCTYPE event>`+with(``), "directive")
	refused(t, with(nested(33)), "32")
	refused(t, with(`<detail><![CDATA[</event>]]></detail>`), "</event>")
}

// spec: cot-codec / Event writing
func TestMarshalWritesTheDocument(t *testing.T) {
	at := time.Date(2026, 1, 2, 4, 4, 5, 6999999, time.FixedZone("", 3600))
	got, err := Event{
		UID: `a"<&` + "\n", Type: "t", How: "h", Time: at, Start: at, Stale: at.Add(time.Minute),
		Attrs: []xml.Attr{{Name: xml.Name{Space: "x", Local: "q"}, Value: "7"}, {Name: xml.Name{Local: "access"}, Value: "z"}},
		Point: Point{Lat: 1.5, Lon: -0.0000001, HAE: 9999999}, Detail: oddDetail,
	}.Marshal()
	want := decl + `<event version="2.0" uid="a&#34;&lt;&amp;&#xA;" type="t" how="h" time="2026-01-02T03:04:05.006Z"` +
		` start="2026-01-02T03:04:05.006Z" stale="2026-01-02T03:05:05.006Z" x:q="7" access="z">` +
		`<point lat="1.5" lon="-0.0000001" hae="9999999" ce="0" le="0"/>` + oddDetail + `</event>`
	if err != nil || string(got) != want {
		t.Errorf("err %v\ngot  %s\nwant %s", err, got, want)
	}
}

// The output is checked as well as the parsed value, which would not show
// something lost by the first Parse.
//
// spec: cot-codec / Event writing
func TestUnknownPointAttributesAreKept(t *testing.T) {
	const extended = `<point lat="1.5" lon="-2.25" hae="9999999" ce="10" le="9999999" xmlns:p="urn:p" extra="a&lt;b" p:lat="7" x:q="8"/>`
	doc := `<event ` + attrs + ` xmlns:x="urn:x">` + strings.Replace(extended, `lat="1.5" `, ``, 1)
	doc = strings.Replace(doc, `x:q="8"`, `x:q="8" lat="1.5"`, 1) + `<detail/></event>`
	e, err := Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Point{Lat: 1.5, Lon: -2.25, HAE: 9999999, CE: 10, LE: 9999999}); e.Point != want {
		t.Errorf("point %+v, want %+v", e.Point, want)
	}
	out, err := e.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), extended) {
		t.Errorf("point attributes lost: %s", out)
	}
	if again, err := Parse(out); err != nil || !reflect.DeepEqual(again, e) {
		t.Errorf("reparse: %v\n%+v\n%+v", err, again, e)
	}
}

// The point keeps its written name, because its own declarations can change what
// an unprefixed one means.
//
// spec: cot-codec / Event writing
func TestPrefixedPointIsWrittenAsReceived(t *testing.T) {
	e, err := Parse([]byte(prefixedPoint))
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `><c:point lat="1.5" lon="-2.25" hae="9999999" ce="10" le="9999999" xmlns="urn:other"/></event>`) {
		t.Errorf("point rewritten: %s", out)
	}
	if again, err := Parse(out); err != nil || !reflect.DeepEqual(again, e) {
		t.Errorf("reparse: %v\n%+v\n%+v", err, again, e)
	}
}

// An element of another namespace is not the event's own point or detail.
//
// spec: cot-codec / Event parsing
func TestParseIgnoresExtensionChildren(t *testing.T) {
	open := `<event ` + attrs + ` xmlns:x="urn:x">`
	extension := `<x:point lat="0" lon="0" hae="0" ce="0" le="0"/><x:detail><contact callsign="theirs"/></x:detail>`
	for _, body := range []string{extension + point + `<detail/>`, point + `<detail/>` + extension} {
		e, err := Parse([]byte(open + body + `</event>`))
		if err != nil || e.Point.Lat != 1.5 || e.Detail != `<detail/>` {
			t.Errorf("%v: point %+v, detail %q", err, e.Point, e.Detail)
		}
	}
	refused(t, open+extension+`</event>`, "point")
	refused(t, `<x:event xmlns:x="urn:x" `+attrs+`>`+point+`</x:event>`, "x:event")
	// A default namespace on the whole event changes none of its names.
	e, err := Parse([]byte(`<event xmlns="urn:cot" ` + attrs + `>` + point + `<detail><contact callsign="A"/></detail></event>`))
	if c, ok := e.Contact(); err != nil || !ok || c.Callsign != "A" {
		t.Errorf("default namespace: %v, contact %+v %t", err, c, ok)
	}
}

// The sizes are literals: the document around the padding is written out here
// and is 279 bytes, so 65,257 bytes of padding make exactly 65,536.
//
// spec: cot-codec / Event writing
func TestMarshalSizeLimit(t *testing.T) {
	event := func(uid string, pad int) string {
		return `<event version="2.0" uid="` + uid + `" type="a-f-G" how="m-g" time="2026-01-02T03:04:05.006Z"` +
			` start="2026-01-02T03:04:05.006Z" stale="2026-01-02T03:05:05.006Z">` + point +
			`<detail>` + strings.Repeat("x", pad) + `</detail></event>`
	}
	const pad = 65257
	atLimit := event("U", pad)
	if n := len(decl + atLimit); n != 65536 {
		t.Fatalf("fixture is %d bytes, want 65536", n)
	}
	for _, c := range []struct {
		name, doc string
		tooLarge  bool
	}{
		{"exactly at the limit", atLimit, false},
		{"one byte over", event("U", pad+1), true},
		// One byte of the uid becomes five, and the padding is two bytes shorter.
		{"grows by escaping", strings.Replace(decl+event(`"`, pad-2), `uid="""`, `uid='"'`, 1), true},
	} {
		if c.name == "grows by escaping" && len(c.doc) != 65534 {
			t.Fatalf("fixture is %d bytes, want 65534", len(c.doc))
		}
		e, err := Parse([]byte(c.doc))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		out, err := e.Marshal()
		if c.tooLarge {
			if !errors.Is(err, ErrTooLarge) || out != nil {
				t.Errorf("%s: got %d bytes, err %v, want ErrTooLarge", c.name, len(out), err)
			}
			continue
		}
		if err != nil || string(out) != decl+c.doc {
			t.Errorf("%s: err %v, output differs: %t", c.name, err, string(out) != decl+c.doc)
		}
	}
}

// unknownAttrs lists the attributes of the event and its point that have no
// field of their own, read from the document and not from a parsed Event.
func unknownAttrs(t *testing.T, doc []byte) [2][]xml.Attr {
	t.Helper()
	var d struct {
		XMLName xml.Name
		Attrs   []xml.Attr `xml:",any,attr"`
		Points  []struct {
			XMLName xml.Name
			Attrs   []xml.Attr `xml:",any,attr"`
		} `xml:"point"`
	}
	if err := xml.Unmarshal(doc, &d); err != nil {
		t.Fatal(err)
	}
	var out [2][]xml.Attr
	keep := func(i int, attrs []xml.Attr, known string) {
		for _, a := range attrs {
			if a.Name.Space != "" || !strings.Contains(known, " "+a.Name.Local+" ") {
				out[i] = append(out[i], a)
			}
		}
	}
	keep(0, d.Attrs, " version uid type how time start stale ")
	for _, p := range d.Points {
		if p.XMLName.Space == d.XMLName.Space {
			keep(1, p.Attrs, " lat lon hae ce le ")
		}
	}
	return out
}

// element is any element with its names resolved.
type element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []element  `xml:",any"`
}

// valuesInPlace follows a path of names down from the event, in the event's
// namespace, and lists one attribute of what it finds. It reads the whole
// document, so every declaration is in scope where it was written.
func valuesInPlace(t *testing.T, doc []byte, attr string, path ...string) []string {
	t.Helper()
	var root element
	if err := xml.Unmarshal(doc, &root); err != nil {
		t.Fatal(err)
	}
	level := []element{root}
	for _, name := range path {
		var next []element
		for _, el := range level {
			for _, c := range el.Children {
				if c.XMLName.Local == name && c.XMLName.Space == root.XMLName.Space {
					next = append(next, c)
				}
			}
		}
		level = next
	}
	var out []string
	for _, el := range level {
		v := ""
		for _, a := range el.Attrs {
			if a.Name.Local == attr && a.Name.Space == "" {
				v = a.Value
			}
		}
		out = append(out, v)
	}
	return out
}

func checkAccessors(t *testing.T, doc []byte, e Event) {
	t.Helper()
	var uids []string
	for _, d := range e.Dests() {
		uids = append(uids, d.UID)
	}
	if want := valuesInPlace(t, doc, "uid", "detail", "marti", "dest"); !reflect.DeepEqual(uids, want) {
		t.Errorf("dest uids %q, want %q", uids, want)
	}
	contact, hasContact := e.Contact()
	group, hasGroup := e.Group()
	takv, hasTakv := e.Takv()
	for _, c := range []struct {
		element, attr, got string
		ok                 bool
	}{
		{"contact", "callsign", contact.Callsign, hasContact},
		{"__group", "name", group.Name, hasGroup},
		{"takv", "os", takv.OS, hasTakv},
	} {
		want := valuesInPlace(t, doc, c.attr, "detail", c.element)
		if c.ok != (len(want) > 0) || c.ok && c.got != want[0] {
			t.Errorf("%s: got %q %t, want %q", c.element, c.got, c.ok, want)
		}
	}
}

// checkRoundTrip holds the parser law for one input and says which branch it took.
func checkRoundTrip(t *testing.T, doc []byte) string {
	t.Helper()
	e, err := Parse(doc)
	if err != nil {
		return "refused"
	}
	checkAccessors(t, doc, e)
	checkWithoutMarti(t, e)
	out, err := e.Marshal()
	if errors.Is(err, ErrTooLarge) {
		// Escaping makes a byte at most five, so a small input cannot get here.
		if len(doc) < 65536/20 {
			t.Errorf("a %d-byte event was too large to write", len(doc))
		}
		return "oversized"
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 65536 {
		t.Errorf("wrote %d bytes", len(out))
	}
	again, err := Parse(out)
	if err != nil {
		t.Fatalf("own output refused: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(again, e) {
		t.Errorf("round trip changed the event\nfrom %+v\nto   %+v", e, again)
	}
	if in, out := unknownAttrs(t, doc), unknownAttrs(t, out); !reflect.DeepEqual(in, out) {
		t.Errorf("unknown attributes changed\nfrom %q\nto   %q", in, out)
	}
	if !bytes.Contains(doc, []byte(e.Detail)) {
		t.Errorf("detail is not in the input: %q", e.Detail)
	}
	r := NewReader(bytes.NewReader(out), len(out))
	frame, err := r.Next()
	if err != nil || !bytes.HasSuffix(out, frame) || !bytes.HasPrefix(frame, []byte("<event ")) {
		t.Errorf("output is not one frame: %q, %v", frame, err)
	}
	if _, err := r.Next(); err != io.EOF {
		t.Errorf("output holds more than one frame: %v", err)
	}
	return "accepted"
}

const (
	aliasedEvent  = `<event xmlns="urn:cot" xmlns:c="urn:cot" ` + attrs + `>`
	prefixedPoint = aliasedEvent + `<c:point xmlns="urn:other" lat="1.5" lon="-2.25" hae="9999999" ce="10" le="9999999"/></event>`
)

var parseSeeds = []string{
	prefixedPoint,
	aliasedEvent + point + `<detail><marti><dest xmlns="" uid="other"/><dest uid="ours"/></marti></detail></event>`,
	aliasedEvent + point + `<detail><c:marti><c:dest uid="ours"/></c:marti><c:contact callsign="A"/></detail></event>`,
	aliasedEvent + point + `<c:detail xmlns="urn:x"><contact callsign="B"/><c:contact callsign="A"/></c:detail></event>`,
	`<event xmlns:c="" ` + attrs + `><c:point` + strings.TrimPrefix(point, `<point`) + `<c:detail><c:contact callsign="A"/></c:detail></event>`,
	decl + `<event ` + attrs + ` xmlns:x="urn:x" x:q="'">` + point + oddDetail + `</event>`,
	`<event xmlns="urn:cot" ` + attrs + `><point xmlns:p="urn:p" p:lat="3" extra="4"` + strings.TrimPrefix(point, `<point`) + `<x:point/></event>`,
	`<event ` + attrs + `>` + point + `</event>`,
	`<event ` + attrs + `>` + point + `<detail/><detail/></event>`,
	`<event ` + attrs + `>` + point + `<detail><a b="1" b="2"/></detail></event>`,
	`<event ` + attrs + `>` + point + `<detail><![CDATA[</event>]]></detail></event>`,
	`<event ` + attrs + `>` + point + `<detail>]<marti/>]<marti><dest uid="U"/></marti>><a>t</a></detail></event>`,
	`<event ` + attrs + `>` + point + `<detail>]<marti/>x</detail></event>`,
	"<event " + attrs + ">" + point + "<detail>\r<marti/>\n</detail></event>",
	"<event " + attrs + ">" + point + "<detail><!--a\x00b--></detail></event>",
	"<event " + attrs + ">" + point + "<detail><?p a\x00b?><marti/></detail></event>",
	`<event ` + attrs + `>` + point + `<detail>` + strings.Repeat("x", 65536) + `</detail></event>`,
}

// spec: cot-codec / Event writing
func TestRoundTripSeedsReachEveryBranch(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range parseSeeds {
		seen[checkRoundTrip(t, []byte(s))] = true
	}
	if !seen["accepted"] || !seen["refused"] || !seen["oversized"] {
		t.Errorf("seeds reach only %v", seen)
	}
}

// spec: cot-codec / Event writing
func FuzzParseRoundTrip(f *testing.F) {
	for _, s := range parseSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, doc []byte) { checkRoundTrip(t, doc) })
}
