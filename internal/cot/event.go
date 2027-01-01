// Package cot reads and writes Cursor on Target events and splits a TAK client's
// XML stream into them. It is written from the facts in docs/protocol/.
package cot

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// MaxEventBytes is the largest document Marshal returns, XML declaration
// included. ATAK loses a longer event, and bbops closes its connection on one.
const MaxEventBytes = 65536

// maxDepth is the deepest element nesting Parse accepts, counting event as 1.
// bbops closes its connection on deeper nesting.
const maxDepth = 32

const (
	defaultVersion = "2.0"
	endTag         = "</event>"
	timeLayout     = "2006-01-02T15:04:05.000Z"
)

// ErrTooLarge reports an event over a size limit.
var ErrTooLarge = errors.New("cot: event too large")

// Event is one Cursor on Target event.
type Event struct {
	Version string // "2.0" when the event gives none
	UID     string
	Type    string
	How     string
	Time    time.Time // UTC, to the millisecond
	Start   time.Time
	Stale   time.Time

	// Attrs holds the other attributes in the order received. Name.Space is the
	// prefix as written, not a namespace URL.
	Attrs []xml.Attr

	Point Point

	// Detail is the whole detail element as received, or "" when there is none.
	// Marshal writes it as it stands, so code that builds one must escape its text.
	Detail string
}

// Point is a position. 9999999 in HAE, CE or LE means unknown.
type Point struct {
	Lat, Lon float64 // degrees
	HAE      float64 // metres above the ellipsoid
	CE, LE   float64 // circular and linear error, metres
}

// Parse reads one event document. It refuses what ATAK would drop, and content
// that would make a receiver of the forwarded event close its connection.
func Parse(doc []byte) (Event, error) {
	var (
		e                       Event
		dec                     = xml.NewDecoder(bytes.NewReader(doc))
		depth, points, details  int
		seenEvent, insideDetail bool
		detailStart             int64
	)
	for {
		start := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Event{}, fmt.Errorf("cot: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return Event{}, errors.New("cot: XML directive not allowed")
		case xml.ProcInst:
			if seenEvent && strings.EqualFold(t.Target, "xml") {
				return Event{}, errors.New("cot: XML declaration after the start of the event")
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return Event{}, errors.New("cot: text outside the event")
			}
		case xml.StartElement:
			if depth == 0 && seenEvent {
				return Event{}, errors.New("cot: more than one root element")
			}
			if depth++; depth > maxDepth {
				return Event{}, fmt.Errorf("cot: elements nested over %d deep", maxDepth)
			}
			if err := checkRepeated(t); err != nil {
				return Event{}, err
			}
			switch {
			case depth == 1:
				seenEvent = true
				err = e.readHeader(t.Name.Local, doc[start:])
			case depth == 2 && t.Name.Local == "point":
				points++
				e.Point, err = readPoint(t.Attr)
			case depth == 2 && t.Name.Local == "detail":
				details++
				insideDetail, detailStart = true, start
			}
			if err != nil {
				return Event{}, err
			}
		case xml.EndElement:
			if depth == 2 && insideDetail {
				insideDetail = false
				e.Detail = string(doc[detailStart:dec.InputOffset()])
			}
			depth--
		}
	}
	if err := checkWhole(e, seenEvent, points, details); err != nil {
		return Event{}, err
	}
	return e, nil
}

func checkWhole(e Event, seenEvent bool, points, details int) error {
	switch {
	case !seenEvent:
		return errors.New("cot: no event element")
	case points != 1:
		return fmt.Errorf("cot: event has %d point elements, want 1", points)
	case details > 1:
		return fmt.Errorf("cot: event has %d detail elements, want at most 1", details)
	case strings.Contains(e.Detail, endTag):
		// Legal inside CDATA, but every receiver would cut the stream there.
		return errors.New("cot: detail contains the text " + endTag)
	}
	return nil
}

// checkRepeated refuses an attribute given twice. encoding/xml keeps the last
// one where another receiver may keep the first.
func checkRepeated(el xml.StartElement) error {
	seen := make(map[xml.Name]bool, len(el.Attr))
	for _, a := range el.Attr {
		if seen[a.Name] {
			return fmt.Errorf("cot: %s has attribute %s more than once", el.Name.Local, a.Name.Local)
		}
		seen[a.Name] = true
	}
	return nil
}

// readHeader fills in the event's attributes from doc, which starts at its start
// tag. It reads the tag again raw, because Decoder.Token replaces the prefixes
// that Marshal has to write back.
func (e *Event) readHeader(root string, doc []byte) error {
	if root != "event" {
		return fmt.Errorf("cot: root element is %s, want event", root)
	}
	tok, err := xml.NewDecoder(bytes.NewReader(doc)).RawToken()
	if err != nil {
		return fmt.Errorf("cot: %w", err)
	}
	var at, start, stale string
	known := map[xml.Name]*string{
		{Local: "version"}: &e.Version,
		{Local: "uid"}:     &e.UID,
		{Local: "type"}:    &e.Type,
		{Local: "how"}:     &e.How,
		{Local: "time"}:    &at,
		{Local: "start"}:   &start,
		{Local: "stale"}:   &stale,
	}
	for _, a := range tok.(xml.StartElement).Attr {
		if dst := known[a.Name]; dst != nil {
			*dst = a.Value
		} else {
			e.Attrs = append(e.Attrs, a)
		}
	}
	e.Version = cmp.Or(e.Version, defaultVersion)
	for _, f := range []struct{ name, value string }{{"uid", e.UID}, {"type", e.Type}, {"how", e.How}} {
		if strings.TrimSpace(f.value) == "" {
			return fmt.Errorf("cot: event %s is missing or blank", f.name)
		}
	}
	for _, f := range []struct {
		name, value string
		dst         *time.Time
	}{{"time", at, &e.Time}, {"start", start, &e.Start}, {"stale", stale, &e.Stale}} {
		v, err := time.Parse(time.RFC3339, f.value)
		if err != nil {
			return fmt.Errorf("cot: event %s: %w", f.name, err)
		}
		// An offset can carry a year outside the four digits Marshal writes.
		if v = v.UTC().Truncate(time.Millisecond); v.Year() < 0 || v.Year() > 9999 {
			return fmt.Errorf("cot: event %s is out of range", f.name)
		}
		*f.dst = v
	}
	return nil
}

func readPoint(attrs []xml.Attr) (Point, error) {
	var p Point
	for _, f := range []struct {
		name  string
		limit float64
		dst   *float64
	}{
		{"lat", 90, &p.Lat},
		{"lon", 180, &p.Lon},
		{"hae", math.MaxFloat64, &p.HAE},
		{"ce", math.MaxFloat64, &p.CE},
		{"le", math.MaxFloat64, &p.LE},
	} {
		text, found := "", false
		for _, a := range attrs {
			if a.Name == (xml.Name{Local: f.name}) {
				text, found = a.Value, true
			}
		}
		if !found {
			return Point{}, fmt.Errorf("cot: point %s is missing", f.name)
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return Point{}, fmt.Errorf("cot: point %s: %w", f.name, err)
		}
		// Written so that NaN fails too.
		if !(math.Abs(v) <= f.limit) {
			return Point{}, fmt.Errorf("cot: point %s is out of range", f.name)
		}
		*f.dst = v
	}
	return p, nil
}

// Marshal returns the event as one document for a TAK stream: an XML
// declaration, a newline and the event, with nothing after its end tag. It
// returns ErrTooLarge over MaxEventBytes. It does not check the fields: an event
// not from Parse must have finite numbers and a well-formed Detail.
func (e Event) Marshal() ([]byte, error) {
	var b bytes.Buffer
	attr := func(name, value string) {
		b.WriteString(" " + name + `="`)
		_ = xml.EscapeText(&b, []byte(value)) // a Buffer write cannot fail
		b.WriteByte('"')
	}
	num := func(name string, v float64) { attr(name, strconv.FormatFloat(v, 'f', -1, 64)) }

	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<event")
	attr("version", cmp.Or(e.Version, defaultVersion))
	attr("uid", e.UID)
	attr("type", e.Type)
	attr("how", e.How)
	attr("time", e.Time.UTC().Format(timeLayout))
	attr("start", e.Start.UTC().Format(timeLayout))
	attr("stale", e.Stale.UTC().Format(timeLayout))
	for _, a := range e.Attrs {
		name := a.Name.Local
		if a.Name.Space != "" {
			name = a.Name.Space + ":" + name
		}
		attr(name, a.Value)
	}
	b.WriteString("><point")
	num("lat", e.Point.Lat)
	num("lon", e.Point.Lon)
	num("hae", e.Point.HAE)
	num("ce", e.Point.CE)
	num("le", e.Point.LE)
	b.WriteString("/>" + e.Detail + endTag)
	if b.Len() > MaxEventBytes {
		return nil, ErrTooLarge
	}
	return b.Bytes(), nil
}
