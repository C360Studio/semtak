package cot

import "encoding/xml"

// Contact is the detail's contact element. TAK Server takes an event with a uid,
// a callsign and an endpoint as its sender's own position report.
type Contact struct {
	Callsign string `xml:"callsign,attr"`
	Endpoint string `xml:"endpoint,attr"`
}

// Group is the detail's __group element: the user's team colour and role. It is
// not an access-control group.
type Group struct {
	Name string `xml:"name,attr"`
	Role string `xml:"role,attr"`
}

// Takv is the detail's takv element, which describes the client software.
type Takv struct {
	Platform string `xml:"platform,attr"`
	Version  string `xml:"version,attr"`
	Device   string `xml:"device,attr"`
	OS       string `xml:"os,attr"`
}

// Dest is one addressee of a directed event. When several fields are set, the
// first in the order Callsign, Publish, UID, Mission is the one meant.
type Dest struct {
	Callsign string `xml:"callsign,attr"`
	Publish  string `xml:"publish,attr"`
	UID      string `xml:"uid,attr"`
	Mission  string `xml:"mission,attr"`
}

type detail struct {
	Contact []Contact `xml:"contact"`
	Group   []Group   `xml:"__group"`
	Takv    []Takv    `xml:"takv"`
	Dests   []Dest    `xml:"marti>dest"`
}

// view reads the detail's direct children. Parse has already refused a detail
// that cannot be read, so an error means a hand-built one and reads as empty.
func (e Event) view() detail {
	var d detail
	if xml.Unmarshal([]byte(e.Detail), &d) != nil {
		return detail{}
	}
	return d
}

// Contact returns the first contact element, and false when there is none.
func (e Event) Contact() (Contact, bool) { return first(e.view().Contact) }

// Group returns the first __group element, and false when there is none.
func (e Event) Group() (Group, bool) { return first(e.view().Group) }

// Takv returns the first takv element, and false when there is none.
func (e Event) Takv() (Takv, bool) { return first(e.view().Takv) }

// Dests returns the marti addressees in order. It is empty both without a marti
// element and with an empty one: each means broadcast.
func (e Event) Dests() []Dest { return e.view().Dests }

func first[T any](list []T) (T, bool) {
	if len(list) == 0 {
		var zero T
		return zero, false
	}
	return list[0], true
}
