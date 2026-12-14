// Package sse writes, splits and parses server-sent events using only the
// standard library.
package sse

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Event is one server-sent event. In its wire form a field with its zero
// value is omitted, and Size never appears.
type Event struct {
	// Name is the event's type, sent as its event field; an event without
	// one reaches a client as a plain message.
	Name string `json:"name,omitempty"`
	// ID is the event's id field.
	ID string `json:"id,omitempty"`
	// Retry is the event's retry field, the reconnection delay it asks the
	// client to use, sent in whole milliseconds.
	Retry time.Duration `json:"retry,omitempty"`
	// Data is the event's data, one data field per line.
	Data string `json:"data"`
	// Size is the full length in bytes of the data of an event whose Data a
	// [Splitter]'s Limit cut, and zero otherwise. [Event.Bytes] and
	// [Writer.Send] ignore it.
	Size int `json:"size,omitempty"`
}

// Bytes returns the event's wire form: its event, id and retry fields when
// set, one data line per line of Data (none when Data is empty), and a blank
// line.
func (e Event) Bytes() []byte {
	var b bytes.Buffer
	if e.Name != "" {
		b.WriteString("event: " + e.Name + "\n")
	}
	if e.ID != "" {
		b.WriteString("id: " + e.ID + "\n")
	}
	if e.Retry > 0 {
		b.WriteString("retry: " + strconv.FormatInt(e.Retry.Milliseconds(), 10) + "\n")
	}
	if e.Data != "" {
		for _, line := range strings.Split(e.Data, "\n") {
			b.WriteString("data: " + line + "\n")
		}
	}
	b.WriteString("\n")
	return b.Bytes()
}

// Writer streams events to one HTTP response.
type Writer struct {
	w  http.ResponseWriter
	r  *http.Request
	rc *http.ResponseController
}

// NewWriter sets the event-stream headers on w and flushes them. It returns
// the flush error when w cannot flush.
func NewWriter(w http.ResponseWriter, r *http.Request) (*Writer, error) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	sw := &Writer{w: w, r: r, rc: http.NewResponseController(w)}
	if err := sw.rc.Flush(); err != nil {
		return nil, err
	}
	return sw, nil
}

// Send writes the events in one write and flushes them. Once the request is
// done it writes nothing and returns the request context's error.
func (w *Writer) Send(events ...Event) error {
	if err := w.r.Context().Err(); err != nil {
		return err
	}
	var b []byte
	for _, e := range events {
		b = append(b, e.Bytes()...)
	}
	if _, err := w.w.Write(b); err != nil {
		return err
	}
	return w.rc.Flush()
}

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
