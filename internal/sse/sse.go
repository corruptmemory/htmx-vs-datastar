// Package sse writes, splits and parses server-sent events using only the
// standard library.
package sse

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"time"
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
