package inspect

import (
	"compress/gzip"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// nextReq numbers requests across every Capture in the process.
var nextReq atomic.Uint64

// Options configures [Capture].
type Options struct {
	// Pane is the example and column whose traffic is recorded.
	Pane Pane
	// BodyLimit is the most bytes of a request or response body, or of an
	// event's data, recorded. A longer body is recorded truncated, with its
	// full size; longer data is cut, with its full size in the event's Size.
	BodyLimit int
	// Gzip reports whether the response to a request may be compressed;
	// nil means never. A response is compressed only when Gzip allows it,
	// the request's Accept-Encoding accepts gzip, the status is not 204 or
	// 304, and the handler has set no Content-Encoding of its own. A response
	// with neither a Content-Type nor a body is not compressed.
	Gzip func(*http.Request) bool
}

// Capture returns middleware that records the traffic of one pane in st.
//
// A response whose Content-Type starts with text/event-stream gives a
// [KindExchange] entry when its headers are written, a [KindEvent] entry for
// each complete event when it is flushed, and a [KindEnd] entry with the
// byte totals when the handler returns. Any other response gives one
// [KindExchange] entry, with its body, when the handler returns. The final
// entry is recorded even when the handler panics; the panic then continues
// with the same value, so [http.ErrAbortHandler] still reaches the server.
//
// Statuses follow the rules of the server's own writer: the header is fixed
// when the handler gives the status, a second status is superfluous, and a
// status given before the handler panicked is sent before the panic
// continues, unless the panic is [http.ErrAbortHandler]. A middleware that
// recovers the panic and then gives a status of its own, such as a 500, finds
// it superfluous, as it would without Capture.
//
// The request body is recorded as the handler reads it, and only what it
// reads. The writer the handler gets supports [http.Flusher] and
// [http.NewResponseController]: a flush flushes the compressor and then the
// server's writer, so each flushed event reaches the client decodable.
func Capture(st *Store, o Options) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cw := &captureWriter{
				st:       st,
				o:        o,
				r:        r,
				start:    time.Now(),
				wire:     wireCounter{w: w},
				rc:       http.NewResponseController(w),
				respBody: bodyBuffer{limit: o.BodyLimit},
				reqBody:  &requestBody{buf: bodyBuffer{limit: o.BodyLimit}},
				splitter: sse.Splitter{Limit: o.BodyLimit},
				base: Entry{
					Session: session.From(r.Context()),
					Pane:    o.Pane,
					Req:     nextReq.Add(1),
					Method:  r.Method,
					Path:    r.URL.Path,
					Query:   r.URL.RawQuery,
					Proto:   r.Proto,
					Headers: recordedHeaders(r.Header),
				},
			}
			// The handler gets a shallow copy, so the server's request
			// keeps its own body. An empty body stays http.NoBody.
			hr := r.WithContext(r.Context())
			if r.Body != nil && r.Body != http.NoBody {
				cw.reqBody.rc = r.Body
				hr.Body = cw.reqBody
			}
			defer func() {
				p := recover()
				cw.finish(p)
				if p != nil {
					panic(p)
				}
			}()
			next.ServeHTTP(cw, hr)
		})
	}
}

// recordedHeaders returns the request headers the wire inspector shows:
// Accept, Content-Type, Datastar-Request and every Hx-* header.
func recordedHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	for name, values := range h {
		switch {
		case name == "Accept", name == "Content-Type", name == "Datastar-Request",
			strings.HasPrefix(name, "Hx-"):
			out[name] = strings.Join(values, ", ")
		}
	}
	return out
}

// acceptsGzip reports whether an Accept-Encoding value lists gzip with a
// quality above zero.
func acceptsGzip(accept string) bool {
	for _, part := range strings.Split(accept, ",") {
		coding, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		name, value, ok := strings.Cut(params, "=")
		if ok && strings.EqualFold(strings.TrimSpace(name), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			return err == nil && q > 0
		}
		return true
	}
	return false
}

// bodyBuffer keeps the first limit bytes written to it and counts them all.
type bodyBuffer struct {
	limit int
	text  []byte
	size  int64
}

// record appends p, as far as the limit allows, and counts all of it.
func (b *bodyBuffer) record(p []byte) {
	if room := b.limit - len(b.text); room > 0 {
		b.text = append(b.text, p[:min(room, len(p))]...)
	}
	b.size += int64(len(p))
}

// body returns what was recorded.
func (b *bodyBuffer) body() Body {
	return Body{Text: string(b.text), Size: b.size, Truncated: b.size > int64(len(b.text))}
}

// requestBody is the request body the handler reads; it records each read.
type requestBody struct {
	rc  io.ReadCloser
	buf bodyBuffer
}

// Read reads from the request body into p and records what it read.
func (b *requestBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	b.buf.record(p[:n])
	return n, err
}

// Close closes the request body.
func (b *requestBody) Close() error { return b.rc.Close() }

// wireCounter writes to the server's ResponseWriter and counts the bytes it
// accepts: the bytes on the wire, after compression.
type wireCounter struct {
	w http.ResponseWriter
	n int64
}

// Write writes p to the server's ResponseWriter and adds the bytes it
// accepted to the count.
func (c *wireCounter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// captureWriter is the ResponseWriter Capture gives the handler. A write
// passes through three layers, innermost first: it is recorded (raw bytes,
// the body or the events), compressed when gzip applies, and counted as it
// goes to the server's writer (wire bytes). Like any ResponseWriter it is not
// safe for concurrent use.
type captureWriter struct {
	st    *Store
	o     Options
	r     *http.Request
	start time.Time
	base  Entry // the request's fields, shared by all its entries

	wire wireCounter              // the server's writer, counted
	rc   *http.ResponseController // flushes the server's writer
	gz   *gzip.Writer             // writes to wire; nil unless compressing

	wroteHeader  bool        // the status is decided
	held         bool        // the status waits for the first Write to sniff a type
	heldHeader   http.Header // the header as it stood when the held status was given
	superfluous  []int       // statuses given while one was held, for the server to log
	status       int
	respType     string
	respEncoding string
	stream       bool // the response is an event stream

	raw      int64        // body bytes the handler has written
	respBody bodyBuffer   // the body, unless the response is a stream
	reqBody  *requestBody // the request body as the handler reads it
	splitter sse.Splitter // cuts a stream into events
	pending  []sse.Event  // complete events not yet flushed
}

// Header returns the server writer's header map.
func (cw *captureWriter) Header() http.Header { return cw.wire.w.Header() }

// WriteHeader records code as the response's status. A status that allows
// a body, given while the handler has set no Content-Type and no
// Content-Encoding, is held until the first Write, which sniffs the type from
// its bytes as the server would; a flush, or the handler's return, sends a
// held status untyped. Any other status is sent at once. As on the server's
// own writer, the header is fixed here: a held status is sent with the header
// as it stood at this call, so a header set later is not sent, except as a
// trailer: one set with [http.TrailerPrefix], or named in the Trailer header
// as it stood at this call. When the status is sent, the response becomes an
// event stream or not, and compressed or not, and a stream's exchange entry
// is recorded.
//
// A status given after the first is superfluous and goes to the server's
// writer, which logs it. One given while the first is held goes there just
// after the first is sent, so the first Write still sniffs the type.
// Informational (1xx) codes given before the status pass straight through.
func (cw *captureWriter) WriteHeader(code int) {
	switch {
	case cw.held:
		cw.superfluous = append(cw.superfluous, code)
		return
	case cw.wroteHeader, code >= 100 && code < 200:
		cw.wire.w.WriteHeader(code)
		return
	}
	cw.wroteHeader = true
	cw.status = code
	h := cw.Header()
	if _, typed := h["Content-Type"]; !typed && h.Get("Content-Encoding") == "" &&
		code != http.StatusNoContent && code != http.StatusNotModified {
		cw.held = true
		cw.heldHeader = h.Clone()
		return
	}
	cw.sendHeader(true)
}

// release sends the held status with the header as it stood when the status
// was given, and typ as its Content-Type unless typ is "", compressing it as
// [captureWriter.sendHeader] does when compress is set. Headers set since for
// the server to send as trailers, with [http.TrailerPrefix] or under a name
// the held header's Trailer declares, are put back once the status is sent.
// It then passes each status given while this one was held to the server's
// writer, which logs it as superfluous.
func (cw *captureWriter) release(typ string, compress bool) {
	h := cw.Header()
	declared := map[string]bool{}
	for _, v := range cw.heldHeader.Values("Trailer") {
		for name := range strings.SplitSeq(v, ",") {
			declared[http.CanonicalHeaderKey(strings.TrimSpace(name))] = true
		}
	}
	trailers := http.Header{}
	for name, values := range h {
		if strings.HasPrefix(name, http.TrailerPrefix) || declared[name] {
			trailers[name] = values
		}
	}
	clear(h)
	maps.Copy(h, cw.heldHeader)
	if typ != "" {
		h.Set("Content-Type", typ)
	}
	cw.held, cw.heldHeader = false, nil
	cw.sendHeader(compress)
	for name := range declared {
		delete(h, name)
	}
	maps.Copy(h, trailers)
	for _, code := range cw.superfluous {
		cw.wire.w.WriteHeader(code)
	}
	cw.superfluous = nil
}

// sendHeader sends the status WriteHeader recorded, compressing the response
// when compress is set and [captureWriter.compresses] allows it, and records
// a stream's exchange entry.
func (cw *captureWriter) sendHeader(compress bool) {
	h := cw.Header()
	if compress && cw.compresses(cw.status) {
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		h.Del("Content-Length")
		cw.gz = gzip.NewWriter(&cw.wire)
	}
	cw.respType = h.Get("Content-Type")
	cw.respEncoding = h.Get("Content-Encoding")
	cw.stream = strings.HasPrefix(cw.respType, "text/event-stream")
	cw.wire.w.WriteHeader(cw.status)
	if cw.stream {
		cw.st.Add(cw.exchange())
	}
}

// compresses reports whether a response with status code is gzipped.
func (cw *captureWriter) compresses(code int) bool {
	return cw.o.Gzip != nil && cw.o.Gzip(cw.r) &&
		acceptsGzip(strings.Join(cw.r.Header.Values("Accept-Encoding"), ",")) &&
		code != http.StatusNoContent && code != http.StatusNotModified &&
		cw.Header().Get("Content-Encoding") == ""
}

// Write sends p through the compressor, when there is one, to the server's
// writer, and records the bytes accepted. The first Write of a response
// without a Content-Type sniffs one from p, as the server would, so that the
// type survives compression and is recorded; an empty Write sends nothing.
func (cw *captureWriter) Write(p []byte) (int, error) {
	if !cw.wroteHeader {
		cw.WriteHeader(http.StatusOK)
	}
	if cw.held {
		if len(p) == 0 {
			return 0, nil
		}
		cw.release(http.DetectContentType(p), true)
	}
	var n int
	var err error
	if cw.gz != nil {
		n, err = cw.gz.Write(p)
	} else {
		n, err = cw.wire.Write(p)
	}
	cw.raw += int64(n)
	if cw.stream {
		cw.pending = append(cw.pending, cw.splitter.Feed(p[:n])...)
	} else {
		cw.respBody.record(p[:n])
	}
	return n, err
}

// FlushError flushes the compressor, then the server's writer, and records
// an entry for each event completed since the last flush. It returns the
// first error.
func (cw *captureWriter) FlushError() error {
	if !cw.wroteHeader {
		cw.WriteHeader(http.StatusOK)
	}
	if cw.held {
		cw.release("", true)
	}
	var err error
	if cw.gz != nil {
		err = cw.gz.Flush()
	}
	if err == nil {
		err = cw.rc.Flush()
	}
	cw.recordEvents()
	return err
}

// Flush is FlushError for handlers that use [http.Flusher]. Like the
// server's own writer, it drops the error.
func (cw *captureWriter) Flush() { _ = cw.FlushError() }

// Unwrap returns the server's writer, for [http.ResponseController].
func (cw *captureWriter) Unwrap() http.ResponseWriter { return cw.wire.w }

// finish ends the response when the handler returns, or panics with p, and
// records the final entry. A status still held is sent untyped and
// uncompressed, since nothing was written, and then any status given after
// it. After a panic with [http.ErrAbortHandler] the held status stays unsent:
// the response is being aborted. After any other panic it is sent, headers
// only, before the panic continues, since the server would send it once a
// middleware recovers the panic; a status that middleware sets is then
// superfluous. After any panic the compressor is left open.
func (cw *captureWriter) finish(p any) {
	panicked := p != nil
	switch {
	case cw.held && p == http.ErrAbortHandler:
		cw.status = 0 // never sent
	case cw.held:
		cw.release("", false)
	case !cw.wroteHeader && !panicked:
		// The server sends 200 for a handler that wrote nothing.
		cw.status = http.StatusOK
		cw.respType = cw.Header().Get("Content-Type")
		cw.respEncoding = cw.Header().Get("Content-Encoding")
	}
	if cw.gz != nil && !panicked {
		// An error here means the client is gone; there is no one to tell.
		_ = cw.gz.Close()
	}
	cw.recordEvents()
	if cw.stream {
		cw.st.Add(cw.entry(KindEnd))
		return
	}
	e := cw.exchange()
	e.RespBody = cw.respBody.body()
	cw.st.Add(e)
}

// recordEvents records an entry for each pending event.
func (cw *captureWriter) recordEvents() {
	for _, ev := range cw.pending {
		e := cw.entry(KindEvent)
		e.Event = &ev
		cw.st.Add(e)
	}
	cw.pending = nil
}

// exchange returns an exchange entry with the request body read so far.
func (cw *captureWriter) exchange() Entry {
	e := cw.entry(KindExchange)
	e.ReqBody = cw.reqBody.buf.body()
	return e
}

// entry returns an entry of kind with everything known about the request
// and response now.
func (cw *captureWriter) entry(kind Kind) Entry {
	e := cw.base
	e.Kind = kind
	e.At = time.Now()
	e.ElapsedMs = e.At.Sub(cw.start).Milliseconds()
	e.Status = cw.status
	e.RespType = cw.respType
	e.RespEncoding = cw.respEncoding
	e.RawBytes = cw.raw
	e.WireBytes = cw.wire.n
	return e
}
