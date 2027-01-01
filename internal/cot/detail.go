package cot

import (
	"bytes"
	"encoding/xml"
)

// Contact is the detail's contact element. TAK Server takes an event with a uid,
// a callsign and an endpoint as its sender's own position report.
type Contact struct {
	Callsign string
	Endpoint string
}

// Group is the detail's __group element: the user's team colour and role. It is
// not an access-control group.
type Group struct {
	Name string
	Role string
}

// Takv is the detail's takv element, which describes the client software.
type Takv struct {
	Platform string
	Version  string
	Device   string
	OS       string
}

// Dest is one addressee of a directed event. When several fields are set, the
// first in the order Callsign, Publish, UID, Mission is the one meant.
type Dest struct {
	Callsign string
	Publish  string
	UID      string
	Mission  string
}

// node is any element. Its names carry namespaces, which struct tags for the
// wanted names alone would ignore: an extension's x:uid would replace uid.
type node struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []node     `xml:",any"`
}

// named returns the children with the given name in n's own namespace.
func (n node) named(local string) []node {
	var out []node
	for _, c := range n.Children {
		if c.XMLName == (xml.Name{Space: n.XMLName.Space, Local: local}) {
			out = append(out, c)
		}
	}
	return out
}

// attr returns the value of the attribute with the given name and no prefix.
func (n node) attr(local string) string {
	for _, a := range n.Attrs {
		if a.Name == (xml.Name{Local: local}) {
			return a.Value
		}
	}
	return ""
}

// detail reads Detail inside an event start tag that carries Attrs, so that the
// namespace declarations made there apply as they did in the document. Parse has
// already refused a detail that cannot be read, so an error means a hand-built
// one and reads as empty.
func (e Event) detail() node {
	var b bytes.Buffer
	b.WriteString("<event")
	writeAttrs(&b, e.Attrs)
	b.WriteString(">" + e.Detail + endTag)
	var event node
	if xml.Unmarshal(b.Bytes(), &event) != nil {
		return node{}
	}
	if found := event.named("detail"); len(found) > 0 {
		return found[0]
	}
	return node{}
}

// child returns the first child of detail with the given name.
func (e Event) child(local string) (node, bool) {
	if found := e.detail().named(local); len(found) > 0 {
		return found[0], true
	}
	return node{}, false
}

// Contact returns the first contact element, and false when there is none.
func (e Event) Contact() (Contact, bool) {
	n, ok := e.child("contact")
	return Contact{Callsign: n.attr("callsign"), Endpoint: n.attr("endpoint")}, ok
}

// Group returns the first __group element, and false when there is none.
func (e Event) Group() (Group, bool) {
	n, ok := e.child("__group")
	return Group{Name: n.attr("name"), Role: n.attr("role")}, ok
}

// Takv returns the first takv element, and false when there is none.
func (e Event) Takv() (Takv, bool) {
	n, ok := e.child("takv")
	return Takv{
		Platform: n.attr("platform"), Version: n.attr("version"),
		Device: n.attr("device"), OS: n.attr("os"),
	}, ok
}

// Dests returns the marti addressees in order. It is empty both without a marti
// element and with an empty one: each means broadcast.
func (e Event) Dests() []Dest {
	var out []Dest
	for _, marti := range e.detail().named("marti") {
		for _, d := range marti.named("dest") {
			out = append(out, Dest{
				Callsign: d.attr("callsign"), Publish: d.attr("publish"),
				UID: d.attr("uid"), Mission: d.attr("mission"),
			})
		}
	}
	return out
}
