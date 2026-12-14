package inspect

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/go-chi/chi/v5/middleware"
)

const testSess session.ID = "s1"

var testPane = Pane{Example: "demo", Column: "ds-sdk"}

// gzipOn is an Options.Gzip that always allows compression.
func gzipOn(*http.Request) bool { return true }

// newRequest returns a request carrying the test session.
func newRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	return req.WithContext(session.With(req.Context(), testSess))
}

// serve runs h behind Capture(st, o) for req, using testPane when o names
// no pane.
func serve(st *Store, o Options, h http.HandlerFunc, w http.ResponseWriter, req *http.Request) {
	if o.Pane == (Pane{}) {
		o.Pane = testPane
	}
	Capture(st, o)(h).ServeHTTP(w, req)
}

// capture serves req with h behind Capture and returns the recorder and the
// entries stored for the test session and example.
func capture(t *testing.T, o Options, h http.HandlerFunc, req *http.Request) (*httptest.ResponseRecorder, []Entry) {
	t.Helper()
	st := NewStore(100)
	defer st.Close()
	rec := httptest.NewRecorder()
	serve(st, o, h, rec, req)
	return rec, st.Recent(testSess, testPane.Example)
}

// kinds returns the Kind of each entry, in order.
func kinds(es []Entry) []Kind {
	out := make([]Kind, len(es))
	for i, e := range es {
		out[i] = e.Kind
	}
	return out
}

// onlyExchange returns the single entry in es, which must be an exchange.
func onlyExchange(t *testing.T, es []Entry) Entry {
	t.Helper()
	if len(es) != 1 || es[0].Kind != KindExchange {
		t.Fatalf("entries = %v, want one exchange", kinds(es))
	}
	return es[0]
}

// gunzip decodes b, a gzip stream that may be cut short after a flush, and
// reports whether the stream was complete.
func gunzip(t *testing.T, b []byte) (string, bool) {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(bytes.Clone(b)))
	if err != nil {
		t.Fatalf("gzip header: %v", err)
	}
	out, err := io.ReadAll(zr)
	switch {
	case err == nil:
		return string(out), true
	case errors.Is(err, io.ErrUnexpectedEOF):
		return string(out), false
	}
	t.Fatalf("gunzip: %v", err)
	return "", false
}

// writeBody is a handler that sends body as text/plain.
func writeBody(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, body)
	}
}

// tenKB is a repetitive 10 KB body.
var tenKB = strings.Repeat("0123456789abcdef", 640)

func TestCaptureExchange(t *testing.T) {
	req := newRequest(http.MethodGet, "https://lab.test/x/demo/ds-sdk/hello?n=1", nil)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Hx-Request", "true")
	req.Header.Set("Hx-Target", "#out")
	req.Header.Set("Datastar-Request", "true")
	req.Header.Set("User-Agent", "lab-test")
	rec, entries := capture(t, Options{BodyLimit: 1024}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<p>hi</p>")
	}, req)
	if got := rec.Body.String(); got != "<p>hi</p>" {
		t.Errorf("client got %q", got)
	}
	e := onlyExchange(t, entries)
	want := Entry{
		Seq:     e.Seq,
		Session: testSess,
		Pane:    testPane,
		Kind:    KindExchange,
		Req:     e.Req,
		At:      e.At,
		Method:  http.MethodGet,
		Path:    "/x/demo/ds-sdk/hello",
		Query:   "n=1",
		Proto:   "HTTP/1.1",
		Headers: map[string]string{
			"Accept":           "text/html",
			"Hx-Request":       "true",
			"Hx-Target":        "#out",
			"Datastar-Request": "true",
		},
		Status:    http.StatusOK,
		RespType:  "text/html; charset=utf-8",
		RespBody:  Body{Text: "<p>hi</p>", Size: 9},
		ElapsedMs: e.ElapsedMs,
		RawBytes:  9,
		WireBytes: 9,
	}
	if !reflect.DeepEqual(e, want) {
		t.Errorf("entry =\n%+v\nwant\n%+v", e, want)
	}
	if e.Req == 0 || e.At.IsZero() {
		t.Errorf("Req = %d, At = %v; want both set", e.Req, e.At)
	}
}

func TestCaptureSniffsContentType(t *testing.T) {
	for _, gz := range []bool{false, true} {
		req := newRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		o := Options{BodyLimit: 1024}
		if gz {
			o.Gzip = gzipOn
		}
		rec, entries := capture(t, o, func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "<p>no type set</p>")
		}, req)
		const want = "text/html; charset=utf-8"
		if got := rec.Result().Header.Get("Content-Type"); got != want {
			t.Errorf("gzip %v: Content-Type = %q, want %q", gz, got, want)
		}
		if got := onlyExchange(t, entries).RespType; got != want {
			t.Errorf("gzip %v: RespType = %q, want %q", gz, got, want)
		}
	}
}

// TestCaptureUntypedStatus covers a handler that sets a status but no
// Content-Type: the type is sniffed from the first write, as net/http does,
// whether or not the response is compressed.
func TestCaptureUntypedStatus(t *testing.T) {
	const page = "<p>invalid</p>"
	const html = "text/html; charset=utf-8"
	tests := []struct {
		name     string
		gzip     bool
		h        func(t *testing.T, rec *httptest.ResponseRecorder) http.HandlerFunc
		wantCode int
		wantType string // Content-Type on the wire and in RespType
		wantEnc  string // Content-Encoding on the wire and in RespEncoding
		wantBody string // the body as the client decodes it
	}{
		{"status, then a write", false, statusThenWrite(page), 422, html, "", page},
		{"status, then a write, gzip", true, statusThenWrite(page), 422, html, "gzip", page},
		{"status and nothing written, gzip", true, func(*testing.T, *httptest.ResponseRecorder) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(422) }
		}, 422, "", "", ""},
		{"status released by a flush, gzip", true, func(t *testing.T, rec *httptest.ResponseRecorder) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(422)
				w.(http.Flusher).Flush()
				if !rec.Flushed || rec.Code != 422 {
					t.Errorf("after Flush the client has status %d, flushed %v; want 422, true", rec.Code, rec.Flushed)
				}
				io.WriteString(w, page)
			}
		}, 422, "", "gzip", page},
		{"a second status while held", false, func(*testing.T, *httptest.ResponseRecorder) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(422)
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, page)
			}
		}, 422, html, "", page},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newRequest(http.MethodPost, "/", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			o := Options{BodyLimit: 1024}
			if tt.gzip {
				o.Gzip = gzipOn
			}
			st := NewStore(100)
			defer st.Close()
			rec := httptest.NewRecorder()
			serve(st, o, tt.h(t, rec), rec, req)
			e := onlyExchange(t, st.Recent(testSess, testPane.Example))

			h := rec.Result().Header
			if rec.Code != tt.wantCode || e.Status != tt.wantCode {
				t.Errorf("status %d, Status %d; want %d", rec.Code, e.Status, tt.wantCode)
			}
			if got := h.Get("Content-Type"); got != tt.wantType || e.RespType != tt.wantType {
				t.Errorf("Content-Type %q, RespType %q; want %q", got, e.RespType, tt.wantType)
			}
			if got := h.Get("Content-Encoding"); got != tt.wantEnc || e.RespEncoding != tt.wantEnc {
				t.Errorf("Content-Encoding %q, RespEncoding %q; want %q", got, e.RespEncoding, tt.wantEnc)
			}
			body := rec.Body.String()
			if tt.wantEnc == "gzip" {
				var complete bool
				if body, complete = gunzip(t, rec.Body.Bytes()); !complete {
					t.Error("gzip stream not closed")
				}
			}
			if body != tt.wantBody || e.RespBody.Text != tt.wantBody {
				t.Errorf("client got %q, RespBody %q; want %q", body, e.RespBody.Text, tt.wantBody)
			}
		})
	}
}

// statusThenWrite returns a handler that sends 422 with no Content-Type,
// then body.
func statusThenWrite(body string) func(*testing.T, *httptest.ResponseRecorder) http.HandlerFunc {
	return func(*testing.T, *httptest.ResponseRecorder) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(422)
			io.WriteString(w, body)
		}
	}
}

// clientView is what a client sees of a response: its status, its header
// without the fields that compression and the clock change, its body,
// gunzipped, and whether the server logged a superfluous WriteHeader call.
type clientView struct {
	status      int
	header      http.Header
	body        string
	trailer     http.Header
	superfluous bool
}

// noLogEntry is a chi log entry that logs nothing, so that Recoverer does not
// print a stack to the test output.
type noLogEntry struct{}

func (noLogEntry) Write(int, int, http.Header, time.Duration, any) {}
func (noLogEntry) Panic(any, []byte)                               {}

// quietLog gives each request a [noLogEntry].
func quietLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, middleware.WithLogEntry(r, noLogEntry{}))
	})
}

// clientSees serves h inside chi's Recoverer on a test server, sends it one
// GET that accepts gzip, and returns what the client sees and the response's
// Content-Encoding.
func clientSees(t *testing.T, h http.Handler) (v clientView, encoding string) {
	t.Helper()
	var serverLog bytes.Buffer
	srv := httptest.NewUnstartedServer(quietLog(middleware.Recoverer(h)))
	srv.Config.ErrorLog = log.New(&serverLog, "", 0)
	srv.Start()
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	srv.Close() // waits for the handler, so its log is complete
	v = clientView{status: resp.StatusCode, header: resp.Header.Clone(), body: string(b), trailer: resp.Trailer.Clone()}
	encoding = resp.Header.Get("Content-Encoding")
	if encoding == "gzip" {
		var complete bool
		if v.body, complete = gunzip(t, b); !complete {
			t.Error("gzip stream not closed")
		}
	}
	for _, name := range []string{"Content-Encoding", "Content-Length", "Date", "Vary"} {
		v.header.Del(name)
	}
	v.superfluous = strings.Contains(serverLog.String(), "superfluous response.WriteHeader")
	return v, encoding
}

// sameAsBare serves h twice, bare and behind Capture with gzip on, both as
// [clientSees] does, and fails the test unless the client sees the same both
// times. It returns what the client saw behind Capture, and the response's
// Content-Encoding there.
func sameAsBare(t *testing.T, h http.HandlerFunc) (clientView, string) {
	t.Helper()
	st := NewStore(100)
	defer st.Close()
	bare, _ := clientSees(t, h)
	captured, encoding := clientSees(t, Capture(st, Options{Pane: testPane, BodyLimit: 1024, Gzip: gzipOn})(h))
	if !reflect.DeepEqual(captured, bare) {
		t.Errorf("behind Capture the client sees\n%+v\nwithout it\n%+v", captured, bare)
	}
	return captured, encoding
}

// TestHeldStatusSnapshotsHeader covers a header set after WriteHeader, which
// net/http does not send.
func TestHeldStatusSnapshotsHeader(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Header().Set("X-After", "1")
		io.WriteString(w, "hi")
	})
	if v.status != http.StatusCreated || v.header.Get("X-After") != "" || v.body != "hi" || enc != "gzip" {
		t.Errorf("status %d, X-After %q, body %q, encoding %q; want 201, none, hi, gzip",
			v.status, v.header.Get("X-After"), v.body, enc)
	}
}

// TestHeldStatusKeepsTrailers covers headers set with [http.TrailerPrefix]
// after a held WriteHeader: net/http sends them as trailers.
func TestHeldStatusKeepsTrailers(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Header().Set("X-After", "1")
		w.Header().Set(http.TrailerPrefix+"X-Sum", "abc")
		io.WriteString(w, "hi")
		w.(http.Flusher).Flush() // trailers need a chunked response
	})
	if got := v.trailer.Get("X-Sum"); got != "abc" || v.header.Get("X-After") != "" || v.body != "hi" || enc != "gzip" {
		t.Errorf("trailer X-Sum %q, X-After %q, body %q, encoding %q; want abc, none, hi, gzip",
			got, v.header.Get("X-After"), v.body, enc)
	}
}

// TestHeldStatusKeepsDeclaredTrailers covers a header named in the Trailer
// header and set after a held WriteHeader: net/http sends it as a trailer.
func TestHeldStatusKeepsDeclaredTrailers(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "X-Check")
		w.WriteHeader(http.StatusOK)
		w.Header().Set("X-Check", "ok")
		io.WriteString(w, "hi")
	})
	if got := v.trailer.Get("X-Check"); got != "ok" || v.header.Get("X-Check") != "" || v.body != "hi" || enc != "gzip" {
		t.Errorf("trailer X-Check %q, header X-Check %q, body %q, encoding %q; want ok, none, hi, gzip",
			got, v.header.Get("X-Check"), v.body, enc)
	}
}

// TestHeldStatusInformational covers a 1xx status while a status is held:
// net/http logs it as superfluous, since the status is decided.
func TestHeldStatusInformational(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.WriteHeader(http.StatusEarlyHints)
		io.WriteString(w, "<p>x</p>")
	})
	if v.status != http.StatusAccepted || !v.superfluous || v.body != "<p>x</p>" || enc != "gzip" {
		t.Errorf("status %d, superfluous logged %v, body %q, encoding %q; want 202, true, <p>x</p>, gzip",
			v.status, v.superfluous, v.body, enc)
	}
}

// TestHeldHeaderReleased covers the snapshot of a held status's header: every
// way of sending the status lets it go.
func TestHeldHeaderReleased(t *testing.T) {
	tests := []struct {
		name string
		h    func(w http.ResponseWriter)
	}{
		{"a write", func(w http.ResponseWriter) { io.WriteString(w, "x") }},
		{"a flush", func(w http.ResponseWriter) { w.(http.Flusher).Flush() }},
		{"a flush error", func(w http.ResponseWriter) { http.NewResponseController(w).Flush() }},
		{"a return without a write", func(w http.ResponseWriter) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cw *captureWriter
			var heldInside bool
			_, _ = capture(t, Options{BodyLimit: 64}, func(w http.ResponseWriter, r *http.Request) {
				cw = w.(*captureWriter)
				w.WriteHeader(http.StatusAccepted)
				heldInside = cw.held && cw.heldHeader != nil
				tt.h(w)
			}, newRequest(http.MethodGet, "/", nil))
			if !heldInside {
				t.Fatal("status was not held")
			}
			if cw.held || cw.heldHeader != nil {
				t.Errorf("held %v, heldHeader %v after the response; want released", cw.held, cw.heldHeader)
			}
		})
	}
}

// TestPanicWhileHeldRecordsStatus covers the entry recorded for a handler that
// panics while its status is held.
func TestPanicWhileHeldRecordsStatus(t *testing.T) {
	st := NewStore(100)
	defer st.Close()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		serve(st, Options{BodyLimit: 64}, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
			panic("boom")
		}, httptest.NewRecorder(), newRequest(http.MethodGet, "/", nil))
	}()
	if recovered != "boom" {
		t.Errorf("recovered %v, want boom", recovered)
	}
	if e := onlyExchange(t, st.Recent(testSess, testPane.Example)); e.Status != http.StatusTeapot {
		t.Errorf("Status %d, want %d", e.Status, http.StatusTeapot)
	}
}

// TestHeldStatusIgnoresSecondStatus covers a second status while the first
// is held: net/http logs it as superfluous and still sniffs the type from the
// first Write.
func TestHeldStatusIgnoresSecondStatus(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "<p>x</p>")
	})
	const html = "text/html; charset=utf-8"
	if v.status != http.StatusAccepted || v.header.Get("Content-Type") != html || !v.superfluous || enc != "gzip" {
		t.Errorf("status %d, Content-Type %q, superfluous logged %v, encoding %q; want 202, %q, true, gzip",
			v.status, v.header.Get("Content-Type"), v.superfluous, enc, html)
	}
}

// TestPanicAfterUntypedStatus covers a panic after a status that is held for
// a type: net/http has recorded the status, so the 500 that Recoverer sends
// is superfluous. Capture sends the held status headers only, uncompressed.
func TestPanicAfterUntypedStatus(t *testing.T) {
	v, enc := sameAsBare(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		panic("boom")
	})
	if v.status != http.StatusOK || !v.superfluous || enc != "" {
		t.Errorf("status %d, superfluous logged %v, encoding %q; want 200, true, none", v.status, v.superfluous, enc)
	}
}

func TestCaptureTruncates(t *testing.T) {
	body := strings.Repeat("abcdefghij", 500)
	rec, entries := capture(t, Options{BodyLimit: 1024}, writeBody(body), newRequest(http.MethodGet, "/", nil))
	if rec.Body.Len() != 5000 {
		t.Errorf("client got %d bytes, want 5000", rec.Body.Len())
	}
	got := onlyExchange(t, entries).RespBody
	want := Body{Text: body[:1024], Size: 5000, Truncated: true}
	if got != want {
		t.Errorf("RespBody = {%d bytes, %d, %v}, want {%d bytes, %d, %v}",
			len(got.Text), got.Size, got.Truncated, len(want.Text), want.Size, want.Truncated)
	}
}

func TestCaptureRequestBody(t *testing.T) {
	const sent = `{"failAt":12}`
	tests := []struct {
		name  string
		limit int
		read  int // bytes the handler reads; -1 for all
		want  Body
	}{
		{"read whole", 1024, -1, Body{Text: sent, Size: 13}},
		{"not read", 1024, 0, Body{}},
		{"read in part", 1024, 5, Body{Text: `{"fai`, Size: 5}},
		{"over the limit", 4, -1, Body{Text: `{"fa`, Size: 13, Truncated: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var handlerGot string
			_, entries := capture(t, Options{BodyLimit: tt.limit}, func(w http.ResponseWriter, r *http.Request) {
				var b []byte
				var err error
				if tt.read < 0 {
					b, err = io.ReadAll(r.Body)
				} else {
					b = make([]byte, tt.read)
					_, err = io.ReadFull(r.Body, b)
				}
				if err != nil {
					t.Errorf("handler read: %v", err)
				}
				handlerGot = string(b)
				w.WriteHeader(http.StatusNoContent)
			}, newRequest(http.MethodPost, "/", strings.NewReader(sent)))
			if tt.read < 0 && handlerGot != sent {
				t.Errorf("handler read %q, want %q", handlerGot, sent)
			}
			if got := onlyExchange(t, entries).ReqBody; got != tt.want {
				t.Errorf("ReqBody = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// testEvents are the events the stream tests send.
var testEvents = []sse.Event{
	{Name: "datastar-patch-elements", Data: "elements <p>1</p>"},
	{Name: "datastar-patch-signals", Data: `signals {"n":2}`},
	{Data: "three\nlines\nhere"},
}

func TestCaptureStreamEvents(t *testing.T) {
	st := NewStore(100)
	defer st.Close()
	rec := httptest.NewRecorder()
	var eventsAfterSend []int // event entries recorded after each Send
	serve(st, Options{BodyLimit: 1024}, func(w http.ResponseWriter, r *http.Request) {
		sw, err := sse.NewWriter(w, r)
		if err != nil {
			t.Fatalf("NewWriter: %v", err)
		}
		for _, e := range testEvents {
			rec.Flushed = false
			if err := sw.Send(e); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if !rec.Flushed {
				t.Error("Send did not flush the client's writer")
			}
			n := 0
			for _, got := range st.Recent(testSess, testPane.Example) {
				if got.Kind == KindEvent {
					n++
				}
			}
			eventsAfterSend = append(eventsAfterSend, n)
		}
	}, rec, newRequest(http.MethodGet, "/stream", nil))

	entries := st.Recent(testSess, testPane.Example)
	wantKinds := []Kind{KindExchange, KindEvent, KindEvent, KindEvent, KindEnd}
	if !reflect.DeepEqual(kinds(entries), wantKinds) {
		t.Fatalf("kinds = %v, want %v", kinds(entries), wantKinds)
	}
	if want := []int{1, 2, 3}; !reflect.DeepEqual(eventsAfterSend, want) {
		t.Errorf("event entries after each Send = %v, want %v", eventsAfterSend, want)
	}
	ex := entries[0]
	if ex.Status != http.StatusOK || ex.RespType != "text/event-stream" || ex.RespBody != (Body{}) {
		t.Errorf("exchange = status %d, type %q, body %+v; want 200, text/event-stream, no body",
			ex.Status, ex.RespType, ex.RespBody)
	}
	for i, want := range testEvents {
		if got := entries[1+i].Event; got == nil || got.Name != want.Name || got.Data != want.Data {
			t.Errorf("event %d = %+v, want %+v", i, got, want)
		}
	}
	for _, e := range entries {
		if e.Req != ex.Req {
			t.Errorf("%s entry has Req %d, want %d", e.Kind, e.Req, ex.Req)
		}
	}
	end := entries[4]
	if n := int64(rec.Body.Len()); end.RawBytes != n || end.WireBytes != n {
		t.Errorf("end RawBytes %d, WireBytes %d; client got %d", end.RawBytes, end.WireBytes, n)
	}
	if got, err := sse.ParseAll(rec.Body.Bytes()); err != nil || !reflect.DeepEqual(got, testEvents) {
		t.Errorf("client events = %+v, %v; want %+v", got, err, testEvents)
	}
}

// TestCaptureTruncatesEvents covers an event whose data is longer than the
// body limit: the client gets all of it, and the entry the limit's worth.
func TestCaptureTruncatesEvents(t *testing.T) {
	const limit = 1024
	sent := sse.Event{Name: "datastar-patch-elements", Data: strings.Repeat("0123456789abcdef", 3*limit/16)}
	rec, entries := capture(t, Options{BodyLimit: limit}, func(w http.ResponseWriter, r *http.Request) {
		sw, err := sse.NewWriter(w, r)
		if err != nil {
			t.Fatalf("NewWriter: %v", err)
		}
		if err := sw.Send(sent); err != nil {
			t.Fatalf("Send: %v", err)
		}
	}, newRequest(http.MethodGet, "/stream", nil))
	if got, want := rec.Body.String(), string(sent.Bytes()); got != want {
		t.Errorf("client got %d bytes, want the %d sent unchanged", len(got), len(want))
	}
	if want := []Kind{KindExchange, KindEvent, KindEnd}; !reflect.DeepEqual(kinds(entries), want) {
		t.Fatalf("kinds = %v, want %v", kinds(entries), want)
	}
	got := entries[1].Event
	if got.Name != sent.Name || got.Data != sent.Data[:limit] || got.Size != len(sent.Data) {
		t.Errorf("recorded event %q with %d bytes of data, Size %d; want %q with the first %d, Size %d",
			got.Name, len(got.Data), got.Size, sent.Name, limit, len(sent.Data))
	}
}

func TestCaptureFlusher(t *testing.T) {
	rec, entries := capture(t, Options{BodyLimit: 1024}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write(testEvents[0].Bytes())
		f, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("the capture writer is not an http.Flusher")
		}
		f.Flush()
	}, newRequest(http.MethodGet, "/stream", nil))
	if !rec.Flushed {
		t.Error("Flush did not reach the client's writer")
	}
	if want := []Kind{KindExchange, KindEvent, KindEnd}; !reflect.DeepEqual(kinds(entries), want) {
		t.Errorf("kinds = %v, want %v", kinds(entries), want)
	}
}

func TestCaptureGzip(t *testing.T) {
	t.Run("body", func(t *testing.T) {
		req := newRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate, br")
		rec, entries := capture(t, Options{BodyLimit: 64 << 10, Gzip: gzipOn}, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Length", "10240")
			io.WriteString(w, tenKB)
		}, req)
		h := rec.Result().Header
		if got := h.Get("Content-Encoding"); got != "gzip" {
			t.Errorf("Content-Encoding = %q, want gzip", got)
		}
		if got := h.Values("Vary"); !reflect.DeepEqual(got, []string{"Accept-Encoding"}) {
			t.Errorf("Vary = %q, want Accept-Encoding", got)
		}
		if got := h.Get("Content-Length"); got != "" {
			t.Errorf("Content-Length = %q, want none", got)
		}
		if got, complete := gunzip(t, rec.Body.Bytes()); got != tenKB || !complete {
			t.Errorf("gunzip gave %d bytes (complete %v), want the 10240-byte body", len(got), complete)
		}
		e := onlyExchange(t, entries)
		if e.RawBytes != 10240 || e.WireBytes != int64(rec.Body.Len()) || e.WireBytes >= e.RawBytes {
			t.Errorf("RawBytes %d, WireBytes %d, client got %d; want 10240, the client's count, and fewer",
				e.RawBytes, e.WireBytes, rec.Body.Len())
		}
		if e.RespEncoding != "gzip" || e.RespBody.Text != tenKB {
			t.Errorf("RespEncoding %q, RespBody %d bytes; want gzip and the readable body",
				e.RespEncoding, len(e.RespBody.Text))
		}
	})

	t.Run("stream", func(t *testing.T) {
		req := newRequest(http.MethodGet, "/stream", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		var sent []sse.Event
		// check asserts that the bytes the client has so far decode to the
		// events sent so far.
		check := func() {
			t.Helper()
			text, complete := gunzip(t, rec.Body.Bytes())
			if complete {
				t.Error("gzip stream closed while the handler runs")
			}
			got, err := sse.ParseAll([]byte(text))
			if err != nil || len(got) != len(sent) || (len(sent) > 0 && !reflect.DeepEqual(got, sent)) {
				t.Errorf("after %d events the client decodes %+v, %v", len(sent), got, err)
			}
		}
		st := NewStore(100)
		defer st.Close()
		serve(st, Options{BodyLimit: 1024, Gzip: gzipOn}, func(w http.ResponseWriter, r *http.Request) {
			sw, err := sse.NewWriter(w, r)
			if err != nil {
				t.Fatalf("NewWriter: %v", err)
			}
			check()
			for _, e := range testEvents {
				if err := sw.Send(e); err != nil {
					t.Fatalf("Send: %v", err)
				}
				sent = append(sent, e)
				check()
			}
		}, rec, req)

		text, complete := gunzip(t, rec.Body.Bytes())
		if !complete {
			t.Error("gzip stream not closed when the handler returned")
		}
		entries := st.Recent(testSess, testPane.Example)
		end := entries[len(entries)-1]
		if end.Kind != KindEnd || end.RespEncoding != "gzip" {
			t.Fatalf("last entry = %s with encoding %q, want end with gzip", end.Kind, end.RespEncoding)
		}
		if end.RawBytes != int64(len(text)) || end.WireBytes != int64(rec.Body.Len()) {
			t.Errorf("end RawBytes %d, WireBytes %d; want %d decoded, %d on the wire",
				end.RawBytes, end.WireBytes, len(text), rec.Body.Len())
		}
	})
}

// gzipCase serves a 10 KB text body, or what h writes when it is not nil,
// with Accept-Encoding set to accept, and returns the recorder and the one
// exchange entry.
func gzipCase(t *testing.T, o Options, accept string, h http.HandlerFunc) (*httptest.ResponseRecorder, Entry) {
	t.Helper()
	req := newRequest(http.MethodGet, "/", nil)
	if accept != "" {
		req.Header.Set("Accept-Encoding", accept)
	}
	if h == nil {
		h = writeBody(tenKB)
	}
	o.BodyLimit = 64 << 10
	rec, entries := capture(t, o, h, req)
	return rec, onlyExchange(t, entries)
}

func TestCaptureNoGzipWithoutAcceptEncoding(t *testing.T) {
	for _, accept := range []string{"", "deflate, br", "gzip;q=0", "br, gzip; q=0.0"} {
		rec, e := gzipCase(t, Options{Gzip: gzipOn}, accept, nil)
		if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
			t.Errorf("Accept-Encoding %q: Content-Encoding = %q, want none", accept, got)
		}
		if rec.Body.String() != tenKB {
			t.Errorf("Accept-Encoding %q: client did not get the plain body", accept)
		}
		if e.RawBytes != 10240 || e.WireBytes != 10240 || e.RespEncoding != "" {
			t.Errorf("Accept-Encoding %q: RawBytes %d, WireBytes %d, RespEncoding %q; want 10240, 10240, none",
				accept, e.RawBytes, e.WireBytes, e.RespEncoding)
		}
	}
}

func TestCaptureGzipDecision(t *testing.T) {
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
	}
	tests := []struct {
		name     string
		gzip     func(*http.Request) bool
		accept   string
		h        http.HandlerFunc
		wantEnc  string // Content-Encoding on the wire and in RespEncoding
		wantVary bool
	}{
		{"on", gzipOn, "gzip", nil, "gzip", true},
		{"q above zero", gzipOn, "br;q=1.0, GZIP;q=0.5", nil, "gzip", true},
		{"switch off", func(*http.Request) bool { return false }, "gzip", nil, "", false},
		{"no switch", nil, "gzip", nil, "", false},
		{"204", gzipOn, "gzip", status(http.StatusNoContent), "", false},
		{"304", gzipOn, "gzip", status(http.StatusNotModified), "", false},
		{"handler's own encoding", gzipOn, "gzip", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Encoding", "br")
			io.WriteString(w, "already encoded")
		}, "br", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, e := gzipCase(t, Options{Gzip: tt.gzip}, tt.accept, tt.h)
			h := rec.Result().Header
			if got := h.Get("Content-Encoding"); got != tt.wantEnc || e.RespEncoding != tt.wantEnc {
				t.Errorf("Content-Encoding %q, RespEncoding %q; want %q", got, e.RespEncoding, tt.wantEnc)
			}
			if got := h.Get("Vary") == "Accept-Encoding"; got != tt.wantVary {
				t.Errorf("Vary = %q, want Accept-Encoding: %v", h.Get("Vary"), tt.wantVary)
			}
			if tt.wantEnc == "gzip" {
				if got, complete := gunzip(t, rec.Body.Bytes()); got != tenKB || !complete {
					t.Errorf("gunzip gave %d bytes (complete %v)", len(got), complete)
				}
			}
			if tt.wantEnc != "gzip" && e.WireBytes != e.RawBytes {
				t.Errorf("WireBytes %d != RawBytes %d without gzip", e.WireBytes, e.RawBytes)
			}
		})
	}
}

// informWriter is a ResponseWriter that records every status passed to
// WriteHeader, informational ones included, and hands the final one to its
// recorder.
type informWriter struct {
	*httptest.ResponseRecorder
	codes []int
}

func (w *informWriter) WriteHeader(code int) {
	w.codes = append(w.codes, code)
	if code >= 200 {
		w.ResponseRecorder.WriteHeader(code)
	}
}

func TestCaptureInformational(t *testing.T) {
	st := NewStore(100)
	defer st.Close()
	w := &informWriter{ResponseRecorder: httptest.NewRecorder()}
	req := newRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	serve(st, Options{BodyLimit: 1024, Gzip: gzipOn}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", "</static/app.css>; rel=preload")
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusAccepted)
		io.WriteString(w, "accepted")
	}, w, req)
	if want := []int{http.StatusEarlyHints, http.StatusAccepted}; !reflect.DeepEqual(w.codes, want) {
		t.Errorf("statuses sent = %v, want %v", w.codes, want)
	}
	e := onlyExchange(t, st.Recent(testSess, testPane.Example))
	if e.Status != http.StatusAccepted || e.RespEncoding != "gzip" {
		t.Errorf("Status %d, RespEncoding %q; want 202, gzip", e.Status, e.RespEncoding)
	}
}

func TestCaptureAbortStillEnds(t *testing.T) {
	stream := func(w http.ResponseWriter, r *http.Request) {
		sw, err := sse.NewWriter(w, r)
		if err != nil {
			panic(err)
		}
		sw.Send(testEvents[0])
		panic(http.ErrAbortHandler)
	}
	tests := []struct {
		name       string
		gzip       bool
		h          http.HandlerFunc
		wantKinds  []Kind
		wantStatus int
		wantBody   string // RespBody.Text of the exchange, when not a stream
	}{
		{"stream", false, stream, []Kind{KindExchange, KindEvent, KindEnd}, http.StatusOK, ""},
		{"stream with gzip", true, stream, []Kind{KindExchange, KindEvent, KindEnd}, http.StatusOK, ""},
		{"body", false, func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "<p>partial")
			panic(http.ErrAbortHandler)
		}, []Kind{KindExchange}, http.StatusOK, "<p>partial"},
		{"before headers", false, func(w http.ResponseWriter, r *http.Request) {
			panic(http.ErrAbortHandler)
		}, []Kind{KindExchange}, 0, ""},
		{"status held for a type", false, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(422)
			panic(http.ErrAbortHandler)
		}, []Kind{KindExchange}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := NewStore(100)
			defer st.Close()
			rec := httptest.NewRecorder()
			req := newRequest(http.MethodGet, "/", nil)
			o := Options{BodyLimit: 1024}
			if tt.gzip {
				req.Header.Set("Accept-Encoding", "gzip")
				o.Gzip = gzipOn
			}
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				serve(st, o, tt.h, rec, req)
			}()
			if recovered != http.ErrAbortHandler {
				t.Errorf("recovered %v, want http.ErrAbortHandler", recovered)
			}
			entries := st.Recent(testSess, testPane.Example)
			if !reflect.DeepEqual(kinds(entries), tt.wantKinds) {
				t.Fatalf("kinds = %v, want %v", kinds(entries), tt.wantKinds)
			}
			last := entries[len(entries)-1]
			if last.Status != tt.wantStatus || last.RespBody.Text != tt.wantBody {
				t.Errorf("last entry: status %d, body %q; want %d, %q",
					last.Status, last.RespBody.Text, tt.wantStatus, tt.wantBody)
			}
			if tt.gzip {
				if _, complete := gunzip(t, rec.Body.Bytes()); complete {
					t.Error("gzip stream was closed after a panic")
				}
			}
		})
	}
}

func TestCaptureLiveOverHTTP2(t *testing.T) {
	st := NewStore(100)
	defer st.Close()
	next := make(chan struct{})
	h := Capture(st, Options{Pane: testPane, BodyLimit: 1024, Gzip: gzipOn})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw, err := sse.NewWriter(w, r)
		if err != nil {
			t.Errorf("NewWriter: %v", err)
			return
		}
		for _, e := range testEvents {
			if err := sw.Send(e); err != nil {
				t.Errorf("Send: %v", err)
				return
			}
			select {
			case <-next:
			case <-r.Context().Done():
				return
			}
		}
	}))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(session.With(r.Context(), testSess)))
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	// The deadline only matters when events stop arriving.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.ProtoMajor != 2 || !resp.Uncompressed {
		t.Fatalf("proto %s, uncompressed %v; want HTTP/2 and a gzip response", resp.Proto, resp.Uncompressed)
	}
	// Each event must arrive before the handler is let go to send the next.
	var sp sse.Splitter
	buf := make([]byte, 4096)
	for _, want := range testEvents {
		var got []sse.Event
		for len(got) == 0 {
			n, err := resp.Body.Read(buf)
			got = sp.Feed(buf[:n])
			if err != nil && len(got) == 0 {
				t.Fatalf("waiting for %q: %v", want.Name, err)
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		next <- struct{}{}
	}
	if rest, err := io.ReadAll(resp.Body); err != nil || len(rest) != 0 {
		t.Fatalf("after the events: %q, %v", rest, err)
	}

	entries := st.Recent(testSess, testPane.Example)
	wantKinds := []Kind{KindExchange, KindEvent, KindEvent, KindEvent, KindEnd}
	if !reflect.DeepEqual(kinds(entries), wantKinds) {
		t.Fatalf("kinds = %v, want %v", kinds(entries), wantKinds)
	}
	if end := entries[4]; end.Proto != "HTTP/2.0" || end.RespEncoding != "gzip" {
		t.Errorf("end entry proto %q, encoding %q; want HTTP/2.0, gzip", end.Proto, end.RespEncoding)
	}
}
