package cot

import (
	"bufio"
	"bytes"
	"io"
)

const startTag = "<event"

// Reader splits a byte stream into events where ATAK and TAK Server do: from
// "<event" through the next literal "</event>".
type Reader struct {
	br  *bufio.Reader
	max int
}

// NewReader returns a Reader that refuses an event over maxBytes.
func NewReader(r io.Reader, maxBytes int) *Reader {
	return &Reader{br: bufio.NewReaderSize(r, 4096), max: maxBytes}
}

// Next returns the next event's bytes, which the caller owns and which may still
// fail Parse; the stream stays usable when they do. What comes before the event
// is discarded, a login document with its password included.
//
// An event over the limit is discarded through its end and reported as
// ErrTooLarge, after which Next may be called again. Any other error is final:
// io.EOF when the stream closes between events, io.ErrUnexpectedEOF inside one,
// or the underlying reader's error.
//
// Next does not return while an event never ends, however many bytes arrive, so
// an idle limit must count events and not bytes.
func (r *Reader) Next() ([]byte, error) {
	var (
		buf               []byte
		started, tooLarge bool
	)
	for {
		// An end tag ends in '>', so it can only be at the end of a chunk.
		chunk, err := r.br.ReadSlice('>')
		buf = append(buf, chunk...)
		if !started {
			if i := bytes.Index(buf, []byte(startTag)); i >= 0 {
				started, buf = true, buf[i:]
			} else {
				buf = keepTail(buf, len(startTag)-1)
			}
		}
		done := started && bytes.HasSuffix(buf, []byte(endTag))
		if started && len(buf) > r.max {
			tooLarge = true
			buf = keepTail(buf, len(endTag)-1)
		}
		switch {
		case done && tooLarge:
			return nil, ErrTooLarge
		case done:
			return buf, nil
		case err == io.EOF && started:
			return nil, io.ErrUnexpectedEOF
		case err != nil && err != bufio.ErrBufferFull:
			return nil, err
		}
	}
}

// keepTail moves the last n bytes to the front, so that a tag split between two
// chunks is still found and the buffer does not grow.
func keepTail(buf []byte, n int) []byte {
	if len(buf) <= n {
		return buf
	}
	return buf[:copy(buf, buf[len(buf)-n:])]
}
