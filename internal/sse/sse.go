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
)

// Event is one server-sent event. The zero value of a field means the field
// is omitted from the wire form.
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

// Send writes e and flushes it. Once the request is done it writes nothing
// and returns the request context's error.
func (w *Writer) Send(e Event) error {
	if err := w.r.Context().Err(); err != nil {
		return err
	}
	if _, err := w.w.Write(e.Bytes()); err != nil {
		return err
	}
	return w.rc.Flush()
}

// Splitter cuts a stream of bytes into events. The zero value is ready to
// use.
type Splitter struct {
	buf     []byte // incomplete trailing line
	cur     Event
	data    []string
	started bool // the current event has seen a field
}

// Feed consumes p and returns the events it completes, keeping any partial
// event for the next call. Lines end in \n or \r\n, comment lines are
// ignored, and unknown fields are skipped.
func (s *Splitter) Feed(p []byte) []Event {
	s.buf = append(s.buf, p...)
	var out []Event
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			return out
		}
		line := strings.TrimSuffix(string(s.buf[:i]), "\r")
		s.buf = s.buf[i+1:]
		if line == "" {
			if s.started {
				s.cur.Data = strings.Join(s.data, "\n")
				out = append(out, s.cur)
			}
			s.cur, s.data, s.started = Event{}, nil, false
			continue
		}
		if line[0] == ':' {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			s.cur.Name = value
		case "id":
			s.cur.ID = value
		case "retry":
			if ms, err := strconv.Atoi(value); err == nil {
				s.cur.Retry = time.Duration(ms) * time.Millisecond
			}
		case "data":
			s.data = append(s.data, value)
		default:
			continue
		}
		s.started = true
	}
}

// ParseAll returns the events in b. It returns an error when b ends in a
// partial event.
func ParseAll(b []byte) ([]Event, error) {
	var s Splitter
	events := s.Feed(b)
	if len(s.buf) > 0 || s.started {
		return events, errors.New("sse: trailing partial event")
	}
	return events, nil
}
