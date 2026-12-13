package inspect

import (
	"compress/gzip"
	"io"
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
	// BodyLimit is the most bytes of a request or response body recorded.
	// A longer body is recorded truncated, with its full size.
	BodyLimit int
	// Gzip reports whether the response to a request may be compressed;
	// nil means never. A response is compressed only when Gzip allows it,
	// the request's Accept-Encoding accepts gzip, the status is not 204 or
	// 304, and the handler has set no Content-Encoding of its own.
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
				cw.finish(p != nil)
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

func (b *requestBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	b.buf.record(p[:n])
	return n, err
}

func (b *requestBody) Close() error { return b.rc.Close() }

// wireCounter writes to the server's ResponseWriter and counts the bytes it
// accepts: the bytes on the wire, after compression.
type wireCounter struct {
	w http.ResponseWriter
	n int64
}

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

	wroteHeader  bool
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

// WriteHeader sends the response headers with code. Here the response
// becomes an event stream or not, and compressed or not; a stream's
// exchange entry is recorded. Informational (1xx) codes pass straight
// through.
func (cw *captureWriter) WriteHeader(code int) {
	if cw.wroteHeader || (code >= 100 && code < 200) {
		// Informational codes, and a superfluous second status (which the
		// server logs), go straight to the server.
		cw.wire.w.WriteHeader(code)
		return
	}
	cw.wroteHeader = true
	cw.status = code
	h := cw.Header()
	if cw.compresses(code) {
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		h.Del("Content-Length")
		cw.gz = gzip.NewWriter(&cw.wire)
	}
	cw.respType = h.Get("Content-Type")
	cw.respEncoding = h.Get("Content-Encoding")
	cw.stream = strings.HasPrefix(cw.respType, "text/event-stream")
	cw.wire.w.WriteHeader(code)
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
// writer, and records the bytes accepted. A first Write with no Content-Type
// set sniffs one from p, as the server would, so that the type survives
// compression and is recorded.
func (cw *captureWriter) Write(p []byte) (int, error) {
	if !cw.wroteHeader {
		h := cw.Header()
		if _, typed := h["Content-Type"]; !typed && len(p) > 0 && h.Get("Content-Encoding") == "" {
			h.Set("Content-Type", http.DetectContentType(p))
		}
		cw.WriteHeader(http.StatusOK)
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

// finish ends the response when the handler returns and records the final
// entry. After a panic it leaves the compressor open: the response is being
// aborted.
func (cw *captureWriter) finish(panicked bool) {
	if !cw.wroteHeader && !panicked {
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
