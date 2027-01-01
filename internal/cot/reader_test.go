package cot

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
)

// result is one event, or the error Next gave in its place.
type result struct {
	event string
	err   error
}

// readAll calls Next until it gives a final error.
func readAll(r *Reader) []result {
	var out []result
	for {
		ev, err := r.Next()
		out = append(out, result{string(ev), err})
		if err != nil && !errors.Is(err, ErrTooLarge) {
			return out
		}
	}
}

// model is the reference: it searches the whole input at once, as the
// requirement is worded, where Reader sees it in pieces.
func model(in string, limit int) []result {
	var out []result
	for {
		i := strings.Index(in, "<event")
		if i < 0 {
			return append(out, result{"", io.EOF})
		}
		in = in[i:]
		j := strings.Index(in, "</event>")
		if j < 0 {
			return append(out, result{"", io.ErrUnexpectedEOF})
		}
		if n := j + len("</event>"); n > limit {
			out = append(out, result{"", ErrTooLarge})
		} else {
			out = append(out, result{in[:n], nil})
		}
		in = in[j+len("</event>"):]
	}
}

// pieces serves its input in reads of the given sizes, in a cycle.
type pieces struct {
	in    []byte
	sizes []byte
	n     int
}

func (p *pieces) Read(b []byte) (int, error) {
	if len(p.in) == 0 {
		return 0, io.EOF
	}
	size := len(p.in)
	if len(p.sizes) > 0 {
		size = int(p.sizes[p.n%len(p.sizes)]) + 1
		p.n++
	}
	n := copy(b, p.in[:min(size, len(p.in))])
	p.in = p.in[n:]
	return n, nil
}

// spec: cot-codec / Stream splitting
func TestReaderSplitsAtAnyByte(t *testing.T) {
	const a, b = `<event uid="a"><detail/></event>`, `<event uid="b"></event>`
	stream := decl + a + "\r\n  " + b + "\n\n" + `<?xml version="1.0"?>` + a
	want := []result{{a, nil}, {b, nil}, {a, nil}, {"", io.EOF}}
	if got := readAll(NewReader(iotest.OneByteReader(strings.NewReader(stream)), 100)); !reflect.DeepEqual(got, want) {
		t.Errorf("one byte at a time: %v", got)
	}
	for cut := range len(stream) + 1 {
		in := io.MultiReader(strings.NewReader(stream[:cut]), strings.NewReader(stream[cut:]))
		if got := readAll(NewReader(in, 100)); !reflect.DeepEqual(got, want) {
			t.Errorf("cut at %d: %v", cut, got)
		}
	}
}

// Reader looks at most 4096 bytes at a time, so each tag is put across that
// boundary at every offset, with no '>' before it.
//
// spec: cot-codec / Stream splitting
func TestReaderTagsAcrossItsBuffer(t *testing.T) {
	for n := 4096 - 10; n <= 4096+1; n++ {
		junk := strings.Repeat("j", n)
		ev := "<event" + strings.Repeat("e", n-6) + "</event>"
		want := []result{{"<event></event>", nil}, {ev, nil}, {"", io.EOF}}
		if got := readAll(NewReader(strings.NewReader(junk+"<event></event>"+ev), 9999)); !reflect.DeepEqual(got, want) {
			t.Errorf("offset %d: got %d results", n, len(got))
		}
		// The same end tag must be found while an oversized event is discarded.
		want[1] = result{"", ErrTooLarge}
		if got := readAll(NewReader(strings.NewReader(junk+"<event></event>"+ev), 100)); !reflect.DeepEqual(got, want) {
			t.Errorf("offset %d, oversized: got %d results", n, len(got))
		}
	}
}

// spec: cot-codec / Stream splitting
func TestReaderSkipsAuthDocument(t *testing.T) {
	const ev = `<event uid="a"></event>`
	auth := decl + `<auth><cot username="u" password="hunter2" uid="a"/></auth>`
	got := readAll(NewReader(strings.NewReader(auth+decl+ev), 100))
	if want := []result{{ev, nil}, {"", io.EOF}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

// spec: cot-codec / Stream splitting
func TestReaderEnd(t *testing.T) {
	broken := errors.New("connection reset")
	for _, c := range []struct {
		name string
		in   io.Reader
		want error
	}{
		{"between events", strings.NewReader(" \n"), io.EOF},
		{"inside an event", strings.NewReader(`<event uid="a"><detail>`), io.ErrUnexpectedEOF},
		{"inside an oversized event", strings.NewReader(`<event>` + strings.Repeat("x", 200)), io.ErrUnexpectedEOF},
		{"read error", io.MultiReader(strings.NewReader(`<event>`), iotest.ErrReader(broken)), broken},
	} {
		if ev, err := NewReader(c.in, 100).Next(); err != c.want || ev != nil {
			t.Errorf("%s: got %q, %v, want %v", c.name, ev, err, c.want)
		}
	}
}

// spec: cot-codec / Oversized events
func TestReaderOversized(t *testing.T) {
	// 15 bytes of tags, so these are 5000 and 5001 bytes long.
	at := "<event>" + strings.Repeat("x", 4985) + "</event>"
	over := "<event>" + strings.Repeat("x", 4986) + "</event>"
	got := readAll(NewReader(strings.NewReader(over+at+over+at), 5000))
	want := []result{{"", ErrTooLarge}, {at, nil}, {"", ErrTooLarge}, {at, nil}, {"", io.EOF}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %d results: %.80v", len(got), got)
	}
}

// endless serves n bytes of one event, or of no event, without holding them.
type endless struct {
	head string
	n    int
}

func (e *endless) Read(b []byte) (int, error) {
	if e.n <= 0 {
		return 0, io.EOF
	}
	n := copy(b, e.head)
	e.head = e.head[n:]
	for i := n; i < len(b); i++ {
		b[i] = '>'
		if i%2 == 0 {
			b[i] = 'x'
		}
	}
	e.n -= len(b)
	return len(b), nil
}

// 256 KiB pass through a reader limited to 1 KiB. Allocation is what would grow
// if discarded bytes were kept.
//
// spec: cot-codec / Oversized events
func TestReaderMemoryIsBounded(t *testing.T) {
	for _, head := range []string{"<event>", "<auth>"} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := NewReader(&endless{head: head, n: 256 << 10}, 1024).Next()
		runtime.ReadMemStats(&after)
		if err == nil {
			t.Errorf("%s: no error at the end of the stream", head)
		}
		if got := after.TotalAlloc - before.TotalAlloc; got > 64<<10 {
			t.Errorf("%s: allocated %d bytes", head, got)
		}
	}
}

var readerSeeds = []struct {
	in    string
	limit uint16
}{
	{decl + "<event a='1'></event>\n" + decl + "<event></event>", 100},
	{"<event>12345678</event><event></event><event", 15},
	{"</event><event</event></event><event><event></event>", 30},
	{strings.Repeat("j", 4093) + "<event>" + strings.Repeat("x", 4090) + "</event>", 4200},
}

// spec: cot-codec / Stream splitting
func TestReaderSeedsReachEveryBranch(t *testing.T) {
	seen := map[error]bool{}
	for _, s := range readerSeeds {
		for _, r := range model(s.in, int(s.limit)) {
			seen[r.err] = true
		}
	}
	for _, want := range []error{nil, ErrTooLarge, io.EOF, io.ErrUnexpectedEOF} {
		if !seen[want] {
			t.Errorf("no seed gives %v", want)
		}
	}
}

// spec: cot-codec / Stream splitting
// spec: cot-codec / Oversized events
func FuzzReaderMatchesModel(f *testing.F) {
	for _, s := range readerSeeds {
		f.Add([]byte(s.in), []byte{0, 6, 200}, s.limit)
	}
	f.Fuzz(func(t *testing.T, in, sizes []byte, limit uint16) {
		got := readAll(NewReader(&pieces{in: bytes.Clone(in), sizes: sizes}, int(limit)))
		if want := model(string(in), int(limit)); !reflect.DeepEqual(got, want) {
			t.Errorf("got  %v\nwant %v", got, want)
		}
	})
}
