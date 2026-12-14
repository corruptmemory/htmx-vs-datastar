package sse

// This file holds the parser of event streams: the Splitter, which the wire
// inspector uses, and ParseAll, which tests use. No handler uses them, so the
// lab's source viewer shows sse.go alone (see Files).

import (
	"bytes"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"
)

// Splitter cuts a stream of bytes into events. The zero value is ready to
// use.
type Splitter struct {
	// Limit, when positive, is the most bytes of one event's data, or of one
	// line, that the splitter holds; it counts the rest. A longer Data is cut
	// back to a whole UTF-8 character, and Size gives its full length. Zero
	// means no limit.
	Limit int

	line    held   // the line's field name, then an event, id or retry value
	field   string // once the line's colon is read: data, event, id, retry, or - to skip
	lineLen int    // bytes of the line so far
	cr      bool   // the line's last byte so far is '\r'
	space   bool   // a space here starts the value, and is dropped

	cur     Event
	data    held // the event's data lines, joined by '\n'
	hasData bool // the event has a data line
	started bool // the event has seen a field
}

// maxName is the most bytes of a field name a [Splitter] holds: enough for
// the longest it knows, retry, ending a line with no colon in \r\n.
const maxName = len("retry\r")

// Feed consumes p and returns the events it completes, keeping any partial
// event for the next call. Lines end in \n or \r\n, comment lines are
// ignored, and unknown fields are skipped.
func (s *Splitter) Feed(p []byte) []Event {
	var out []Event
	for {
		line, rest, found := bytes.Cut(p, []byte("\n"))
		s.read(line)
		if !found {
			return out
		}
		if e, ok := s.endLine(); ok {
			out = append(out, e)
		}
		p = rest
	}
}

// read reads part, the next bytes of the current line.
func (s *Splitter) read(part []byte) {
	if len(part) == 0 {
		return
	}
	s.lineLen += len(part)
	s.cr = part[len(part)-1] == '\r'
	if s.field == "" {
		name, value, found := bytes.Cut(part, []byte(":"))
		s.line.add(name, maxName)
		if !found {
			return
		}
		s.setField()
		part, s.space = value, true
	}
	if s.space && len(part) > 0 {
		part, s.space = bytes.TrimPrefix(part, []byte(" ")), false
	}
	switch s.field {
	case "data":
		s.data.add(part, s.Limit)
	case "event", "id", "retry":
		s.line.add(part, s.Limit)
	}
}

// setField takes the line's field from the name in s.line, and empties it.
func (s *Splitter) setField() {
	switch s.field = string(s.line.b); s.field {
	case "data":
		if s.hasData {
			s.data.add([]byte("\n"), s.Limit)
		}
		s.hasData = true
	case "event", "id", "retry":
	default:
		s.field = "-"
	}
	s.line.reset()
}

// endLine ends the current line, and returns the event a blank line ends.
func (s *Splitter) endLine() (e Event, ok bool) {
	if s.lineLen == 0 || (s.lineLen == 1 && s.cr) {
		e, ok = s.cur, s.started
		if e.Data = s.data.text(); s.data.cut() {
			e.Size = s.data.n
		}
		s.cur, s.hasData, s.started = Event{}, false, false
		s.data.reset()
	} else {
		if s.cr && s.field == "data" {
			s.data.dropLast()
		} else if s.cr && s.field != "-" {
			s.line.dropLast()
		}
		if s.field == "" { // no colon: the line is the name, the value empty
			s.setField()
		}
		switch s.field {
		case "event":
			s.cur.Name = s.line.text()
		case "id":
			s.cur.ID = s.line.text()
		case "retry":
			if ms, err := strconv.Atoi(string(s.line.b)); err == nil && !s.line.cut() {
				s.cur.Retry = time.Duration(ms) * time.Millisecond
			}
		}
		s.started = s.started || s.field != "-"
	}
	s.line.reset()
	s.field, s.lineLen, s.cr, s.space = "", 0, false, false
	return e, ok
}

// held keeps the first bytes added to it, up to a limit, and counts them all.
type held struct {
	b []byte // the bytes kept
	n int    // the bytes added
}

// add keeps as much of p as limit allows, all of it when limit is not
// positive, and counts all of it.
func (h *held) add(p []byte, limit int) {
	h.n += len(p)
	if limit > 0 {
		p = p[:max(0, min(len(p), limit-len(h.b)))]
	}
	h.b = append(h.b, p...)
}

// dropLast takes back the last byte added.
func (h *held) dropLast() {
	h.n--
	h.b = h.b[:min(len(h.b), h.n)]
}

// cut reports whether some bytes added were not kept.
func (h *held) cut() bool { return h.n > len(h.b) }

// text returns the bytes kept, without a partial UTF-8 character at their
// end when they were cut.
func (h *held) text() string {
	b := h.b
	for i := len(b) - 1; h.cut() && i >= max(0, len(b)-utf8.UTFMax); i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				b = b[:i]
			}
			break
		}
	}
	return string(b)
}

// reset empties h, keeping its storage.
func (h *held) reset() { h.b, h.n = h.b[:0], 0 }

// ParseAll returns the events in b, with no limit on their data. It returns
// an error when b ends in a partial event.
func ParseAll(b []byte) ([]Event, error) {
	var s Splitter
	events := s.Feed(b)
	if s.lineLen > 0 || s.started {
		return events, errors.New("sse: trailing partial event")
	}
	return events, nil
}
