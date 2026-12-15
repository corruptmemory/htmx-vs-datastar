package firehosetest

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
)

// Column says how the page of one column talks to its handler: the
// requests it sends and how it reads the answers.
type Column struct {
	// Name is the column's name, such as "ds-sdk", which its log lines
	// carry.
	Name string
	// Base is the path the handler is served at.
	Base string
	// New returns the column's handler, served at base, over hose.
	New func(base string, hose *firehose.Hose) http.Handler
	// Wiring holds markup the page must carry, as it renders it: what
	// sends the requests below and where their answers go.
	Wiring []string
	// Start and Stop return the requests the Start and Stop buttons send.
	Start, Stop func() *http.Request
	// Rate returns the request the rate choice sends when value is chosen.
	// A value that is not a whole number is sent as a page would send text.
	Rate func(value string) *http.Request
	// Answer reads the answer to an action the hose carried out and
	// returns the status line it sets, failing t when the page would not
	// read it so.
	Answer func(t testing.TB, rec *httptest.ResponseRecorder) string
	// Stream returns the request the page sends for its update stream,
	// GET <base>/updates (lab contract).
	Stream func() *http.Request
	// Read returns the HTML of each event s has sent so far, failing t for
	// an event the page would not morph into the table. Call it only while
	// every other goroutine in the bubble is blocked.
	Read func(s *Stream, t testing.TB) []string
	// HandMade are requests the page never sends whose input is malformed.
	// Each must be answered 400 and change nothing.
	HandMade []*http.Request
}

// Datastar returns the Datastar column called name, served at base by the
// handler new makes. Start and Stop post the page's signals, none, {}, to
// /start and /stop; the rate choice posts {"rate": <rate>} to /rate. Its
// update stream is GET /updates with the signals, none. An action carried
// out is answered 200 text/html, the status line's text alone, with the
// headers datastar-selector #status and datastar-mode inner, by which
// Datastar puts it inside the status line.
func Datastar(name, base string, new func(string, *firehose.Hose) http.Handler) Column {
	const jsonCT = "application/json"
	quoted := func(path string) string { return "&#39;" + base + path + "&#39;" }
	return Column{
		Name: name,
		Base: base,
		New:  new,
		Wiring: []string{
			`data-on:click="@post(` + quoted("/start") + `)"`,
			`data-on:click="@post(` + quoted("/stop") + `)"`,
			`data-on:change="@post(` + quoted("/rate") + `, {payload: {rate: +el.value}})"`,
			`data-init="@get(` + quoted("/updates") + `,`,
			`<p id="status" role="status">`,
		},
		Start: func() *http.Request { return Request("POST", "/start", jsonCT, `{}`) },
		Stop:  func() *http.Request { return Request("POST", "/stop", jsonCT, `{}`) },
		Rate: func(value string) *http.Request {
			v := value
			if _, err := strconv.Atoi(value); err != nil {
				v = strconv.Quote(value)
			}
			return Request("POST", "/rate", jsonCT, `{"rate":`+v+`}`)
		},
		Answer: datastarAnswer,
		Stream: StreamRequest,
		Read:   (*Stream).Events,
		HandMade: []*http.Request{
			Request("POST", "/rate", jsonCT, `{"rate":`),
			Request("POST", "/rate", jsonCT, `{}`),
			Request("POST", "/rate", jsonCT, `{"rate":null}`),
			Request("POST", "/rate", jsonCT, `{"rate":"10"}`),
			Request("POST", "/rate", jsonCT, `{"rate":10.5}`),
			Request("POST", "/rate", jsonCT, `[10]`),
			Request("POST", "/rate", jsonCT, ``),
		},
	}
}

// StreamRequest returns the request a Datastar page sends for its update
// stream, with the signals it sends, none.
func StreamRequest() *http.Request {
	return httptest.NewRequest("GET", "/updates?datastar="+url.QueryEscape(`{}`), nil)
}

// datastarAnswer reads a Datastar column's answer to an action: 200
// text/html, the status line's text, escaped, with the headers that have
// Datastar put it inside #status.
func datastarAnswer(t testing.TB, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("answer %d %q %.120q, want 200 text/html", rec.Code, ct, rec.Body.String())
	}
	if sel, mode := rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"); sel != "#status" || mode != "inner" {
		t.Errorf("answer patches %q in mode %q, want #status, inner", sel, mode)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<") {
		t.Errorf("answer %q holds markup, want the status line's text", body)
	}
	return html.UnescapeString(body)
}

// PaneURL is the URL htmx sends as HX-Current-URL for a pane at base.
func PaneURL(base string) string { return "https://127.0.0.1:8445" + base + "/" }

// HTMX returns the htmx column, served at base by the handler new makes.
// Start and Stop post nothing to /start and /stop; the rate choice posts
// its field, rate=<rate>, to /rate. Its update stream is GET /updates, each
// unnamed message the table. Each request carries the pane's URL in
// HX-Current-URL, as htmx sends it. An action carried out is answered 200
// text/html, the status line's text alone, which the page swaps into the
// status line.
func HTMX(base string, new func(string, *firehose.Hose) http.Handler) Column {
	const form = "application/x-www-form-urlencoded"
	at := func(r *http.Request) *http.Request {
		r.Header.Set("HX-Request", "true")
		r.Header.Set("HX-Current-URL", PaneURL(base))
		return r
	}
	return Column{
		Name: "htmx",
		Base: base,
		New:  new,
		Wiring: []string{
			`hx-target:inherited="#status"`,
			`<select name="rate" hx-post="` + base + `/rate" hx-sync="this:replace">`,
			`hx-post="` + base + `/start"`,
			`hx-post="` + base + `/stop"`,
			`hx-sse:connect="` + base + `/updates"`,
			`hx-target="#hose" hx-swap="outerMorph"`,
			`<p id="status" role="status">`,
		},
		Start: func() *http.Request { return at(Request("POST", "/start", form, "")) },
		Stop:  func() *http.Request { return at(Request("POST", "/stop", form, "")) },
		Rate: func(value string) *http.Request {
			return at(Request("POST", "/rate", form, url.Values{"rate": {value}}.Encode()))
		},
		Answer: htmxAnswer,
		Stream: func() *http.Request {
			r := at(Request("GET", "/updates", "", ""))
			r.Header.Set("Accept", "text/html, text/event-stream")
			return r
		},
		Read: (*Stream).Messages,
		HandMade: []*http.Request{
			at(Request("POST", "/rate", form, "")),
			at(Request("POST", "/rate", form, "rate=")),
			at(Request("POST", "/rate", form, "rate=10&rate=20")),
			at(Request("POST", "/rate", form, "rate=%zz")),
			at(Request("POST", "/rate", form, "rate=1e1")),
			at(Request("POST", "/rate", form, "speed=10")),
		},
	}
}

// htmxAnswer reads the htmx column's answer to an action: 200 text/html,
// the status line's text, escaped.
func htmxAnswer(t testing.TB, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("answer %d %q %.120q, want 200 text/html", rec.Code, ct, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "<") {
		t.Errorf("answer %q holds markup, want the status line's text", body)
	}
	return html.UnescapeString(body)
}
