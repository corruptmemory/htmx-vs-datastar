// Package inspect is the server half of the lab's wire inspector. [Capture]
// is middleware that records every request a pane makes and every response
// it gets, one entry per event for event streams, and counts the response's
// bytes before and after compression. A [Store] keeps a bounded history of
// those entries per session and pane and publishes new ones to subscribers.
package inspect

import (
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// Pane names one column of one example: the iframe whose traffic an entry
// belongs to.
type Pane struct {
	// Example is the example's slug, such as "dashboard".
	Example string `json:"example"`
	// Column is the column's name, such as "ds-sdk".
	Column string `json:"column"`
}

// Kind says what an [Entry] describes.
type Kind string

const (
	// KindExchange is a request and its response. For an event stream it is
	// recorded when the response headers are written and carries no response
	// body; for any other response it is recorded when the handler returns
	// and carries the response body.
	KindExchange Kind = "exchange"
	// KindEvent is one server-sent event, recorded when it is flushed.
	KindEvent Kind = "event"
	// KindEnd is the end of an event stream, with its byte totals.
	KindEnd Kind = "end"
)

// Body is a recorded request or response body: at most the capture's body
// limit of text, and the full size.
type Body struct {
	// Text is the body, or its first bytes when Truncated.
	Text string `json:"text"`
	// Size is the body's full length in bytes.
	Size int64 `json:"size"`
	// Truncated reports whether Text holds less than the whole body.
	Truncated bool `json:"truncated"`
}

// Entry is one record in the wire inspector. Every entry carries what was
// known about its request and response when it was recorded; bodies appear
// only in [KindExchange] entries, and the event only in [KindEvent] ones.
type Entry struct {
	// Seq orders entries; the [Store] assigns it, starting at 1.
	Seq uint64 `json:"seq"`
	// Session is the lab session the request belongs to.
	Session session.ID `json:"-"`
	// Pane is the example and column that made the request.
	Pane Pane `json:"pane"`
	// Kind says what the entry describes.
	Kind Kind `json:"kind"`
	// Req identifies the request; all entries for one request share it.
	Req uint64 `json:"req"`
	// At is when the entry was recorded.
	At time.Time `json:"at"`
	// Method is the request method.
	Method string `json:"method"`
	// Path is the request path.
	Path string `json:"path"`
	// Query is the raw query string, without the "?".
	Query string `json:"query"`
	// Proto is the request protocol, such as "HTTP/2.0".
	Proto string `json:"proto"`
	// Headers holds the request headers the libraries send: Accept,
	// Content-Type, Datastar-Request and every Hx-* header, keyed by
	// canonical name, with repeated values joined by ", ".
	Headers map[string]string `json:"headers"`
	// ReqBody is the part of the request body the handler read.
	ReqBody Body `json:"reqBody"`
	// Status is the response status; 0 until the headers are written, and
	// when the handler panicked before writing them.
	Status int `json:"status"`
	// RespType is the response Content-Type.
	RespType string `json:"respType"`
	// RespEncoding is the response Content-Encoding sent on the wire: "gzip"
	// when the capture compressed the response, otherwise whatever the
	// handler set.
	RespEncoding string `json:"respEncoding,omitempty"`
	// RespBody is the response body of a response that is not an event
	// stream.
	RespBody Body `json:"respBody"`
	// Event is the server-sent event of a [KindEvent] entry. Data longer than
	// the capture's body limit is cut, and Size then gives its full length.
	Event *sse.Event `json:"event,omitempty"`
	// ElapsedMs is the time from the request's arrival to At, in
	// milliseconds.
	ElapsedMs int64 `json:"elapsedMs"`
	// RawBytes is the number of response body bytes the handler had written
	// when the entry was recorded.
	RawBytes int64 `json:"rawBytes"`
	// WireBytes is the number of response body bytes, after compression,
	// that the server's ResponseWriter had accepted by then. Headers, HTTP/2
	// framing and TLS are not counted, and bytes accepted may still sit in
	// the server's buffers.
	WireBytes int64 `json:"wireBytes"`
}
