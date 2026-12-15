package lab

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/go-chi/chi/v5"
)

// newPagesLab returns a router serving a lab built from cfg and examples.
// The lab and its store are closed when the test ends.
func newPagesLab(t *testing.T, cfg Config, examples ...Example) chi.Router {
	t.Helper()
	st := inspect.NewStore(10)
	l, err := New(cfg, clock.System{}, st, examples)
	if err != nil {
		st.Close()
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		l.Close()
		st.Close()
	})
	r := chi.NewRouter()
	l.Routes(r)
	return r
}

// get serves a GET of target with sess through r and returns the status and
// body.
func get(t *testing.T, r chi.Router, target string, sess session.ID) (int, string) {
	t.Helper()
	tl := &testLab{router: r}
	rec := tl.serve(newRequest(t.Context(), http.MethodGet, target, nil, sess))
	return rec.Code, rec.Body.String()
}

// assertInOrder reports an error unless body contains every one of parts,
// each after the one before.
func assertInOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(body[at:], p)
		if i < 0 {
			t.Errorf("%q not found after %q", p, body[max(0, at-60):at])
			return
		}
		at += i + len(p)
	}
}

// render renders c with children child and returns the HTML.
func render(t *testing.T, c templ.Component, child string) string {
	t.Helper()
	var buf bytes.Buffer
	ctx := templ.WithChildren(context.Background(), templ.Raw(child))
	if err := c.Render(ctx, &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

// paneSection returns the part of a comparison page that belongs to col:
// from its pane's start to the next pane's.
func paneSection(t *testing.T, body string, col Column) string {
	t.Helper()
	start := strings.Index(body, `id="pane-`+string(col)+`"`)
	if start < 0 {
		t.Fatalf("no pane for %s", col)
	}
	rest := body[start+1:]
	if end := strings.Index(rest, `id="pane-`); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func TestIndexGroupsExamples(t *testing.T) {
	app, _ := testExample("orders", nil, nil)
	app.Number, app.Title, app.Lede = "1", "Live orders", "Orders as they arrive."
	probe, _ := testExample("search", nil, nil)
	probe.Number, probe.Title, probe.Lede, probe.Group = "8a", "Server search", "Search as you type.", Probes

	tests := []struct {
		name     string
		examples []Example
		want     []string // in this order
		notWant  []string
	}{
		{
			name:     "one of each, probe listed first",
			examples: []Example{probe, app},
			want: []string{
				"Business-app patterns", `href="/x/orders"`, "1", "Live orders", "Orders as they arrive.",
				"Capability probes", `href="/x/search"`, "8a", "Server search", "Search as you type.",
			},
			notWant: []string{"No examples yet"},
		},
		{
			name:     "none",
			examples: nil,
			want:     []string{"Business-app patterns", "No examples yet", "Capability probes", "No examples yet"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPagesLab(t, Config{}, tt.examples...)
			code, body := get(t, r, "/", sess1)
			if code != http.StatusOK {
				t.Fatalf("GET / = %d, want 200", code)
			}
			assertInOrder(t, body, tt.want...)
			for _, s := range tt.notWant {
				if strings.Contains(body, s) {
					t.Errorf("index contains %q", s)
				}
			}
			for _, s := range []string{"/static/lab/lab.css", "/static/css/tokens.css"} {
				if !strings.Contains(body, s) {
					t.Errorf("index lacks %q", s)
				}
			}
			for _, s := range []string{"compare.js", "htmx.min.js", "datastar.js"} {
				if strings.Contains(body, s) {
					t.Errorf("index loads %q", s)
				}
			}
		})
	}
}

// latencyInput matches a latency radio button.
var latencyInput = regexp.MustCompile(`<input[^>]*name="latency_ms"[^>]*>`)

// checkedLatencies returns the values of the checked latency radio buttons
// in body.
func checkedLatencies(body string) []string {
	var out []string
	value := regexp.MustCompile(`value="(\d+)"`)
	for _, tag := range latencyInput.FindAllString(body, -1) {
		if strings.Contains(tag, " checked") {
			out = append(out, value.FindStringSubmatch(tag)[1])
		}
	}
	return out
}

// gzipChecked reports whether body's gzip checkbox is checked.
func gzipChecked(t *testing.T, body string) bool {
	t.Helper()
	tag := regexp.MustCompile(`<input[^>]*name="gzip"[^>]*>`).FindString(body)
	if tag == "" {
		t.Fatalf("no gzip checkbox")
	}
	return strings.Contains(tag, " checked")
}

func TestCompareRendersPanes(t *testing.T) {
	ex, _ := testExample("demo", nil, nil)
	ex.Number, ex.Title, ex.Lede = "7", "Demo pattern", "What the demo shows."
	ex.Notes = "Purpose.\n\n## Findings\n\nNone yet.\n\n<script>alert(1)</script>\n"
	setSources := func(col Column, srcs ...Source) {
		impl := ex.Impls[col]
		impl.Sources = srcs
		ex.Impls[col] = impl
	}
	setSources(DSSDK, Source{Path: "internal/examples/demo/dssdk/handlers.go", Kind: SourceGo, Text: "if a < b {}", Lines: 9})
	setSources(DSRaw,
		Source{Path: "internal/examples/demo/dsraw/handlers.go", Kind: SourceGo, Text: "package dsraw", Lines: 12},
		Source{Path: "internal/sse/sse.go", Kind: SourceGo, Text: "package sse", Lines: 30, Shared: true},
	)
	setSources(HTMX,
		Source{Path: "internal/examples/demo/hx/views.templ", Kind: SourceTempl, Text: "templ Page()", Lines: 5},
		Source{Path: "internal/examples/demo/hx/handlers.go", Kind: SourceGo, Text: "package hx", Lines: 4},
	)
	for _, col := range []Column{DSSDK, HTMX} {
		impl := ex.Impls[col]
		impl.Domain = []string{"internal/domain/demo", "internal/domain/other"}
		ex.Impls[col] = impl
	}

	tests := []struct {
		name        string
		cfg         Config
		form        string // posted to /lab/prefs first, unless empty
		wantLatency string
		wantGzip    bool
	}{
		{"lab defaults", Config{DefaultLatencyMS: 50, Gzip: true}, "", "50", true},
		{"session prefs", Config{}, "latency_ms=200&gzip=on", "200", true},
		{"gzip off", Config{Gzip: true}, "gzip=off", "0", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPagesLab(t, tt.cfg, ex)
			if tt.form != "" {
				tl := &testLab{router: r}
				if rec := tl.serve(formRequest(t.Context(), "/lab/prefs", tt.form, sess1)); rec.Code != http.StatusNoContent {
					t.Fatalf("POST /lab/prefs = %d, want 204", rec.Code)
				}
			}
			code, body := get(t, r, "/x/demo", sess1)
			if code != http.StatusOK {
				t.Fatalf("GET /x/demo = %d, want 200", code)
			}
			if got := checkedLatencies(body); len(got) != 1 || got[0] != tt.wantLatency {
				t.Errorf("checked latencies = %v, want [%s]", got, tt.wantLatency)
			}
			if got := gzipChecked(t, body); got != tt.wantGzip {
				t.Errorf("gzip checked = %v, want %v", got, tt.wantGzip)
			}
			assertInOrder(t, body,
				`data-slug="demo"`,
				`<span class="num">7</span>`, "Demo pattern", "What the demo shows.",
				"Datastar + SDK", `src="/x/demo/ds-sdk/"`,
				"Datastar, raw", `src="/x/demo/ds-raw/"`,
				"htmx 4", `src="/x/demo/htmx/"`,
				`<section class="notes">`, "<h2>Findings</h2>",
			)
			for _, s := range []string{"Reset", "Kill streams", "/static/lab/compare.js", "/static/lab/lab.css"} {
				if !strings.Contains(body, s) {
					t.Errorf("page lacks %q", s)
				}
			}
			for _, s := range []string{"<script>alert", "htmx.min.js", "datastar.js"} {
				if strings.Contains(body, s) {
					t.Errorf("page contains %q", s)
				}
			}
			for _, col := range Columns {
				pane := paneSection(t, body, col)
				for _, id := range []string{"wire-", "totals-", "server-", "client-"} {
					if !strings.Contains(pane, `id="`+id+string(col)+`"`) {
						t.Errorf("%s pane lacks #%s%s", col, id, col)
					}
				}
			}
			counts := map[Column]string{DSSDK: "9 lines", DSRaw: "12 lines + 30 shared", HTMX: "9 lines"}
			for col, want := range counts {
				pane := paneSection(t, body, col)
				if !strings.Contains(pane, want) {
					t.Errorf("%s pane lacks the counts %q", col, want)
				}
				if col != DSRaw && strings.Contains(pane, "shared") {
					t.Errorf("%s pane mentions shared code it does not have", col)
				}
			}
			for _, col := range Columns {
				pane := paneSection(t, body, col)
				listed := strings.Contains(pane, "<code>internal/domain/demo</code>") &&
					strings.Contains(pane, "<code>internal/domain/other</code>")
				if want := col != DSRaw; listed != want {
					t.Errorf("%s pane lists the domain packages: %v, want %v", col, listed, want)
				}
			}
			if !strings.Contains(paneSection(t, body, DSSDK), "if a &lt; b {}") {
				t.Errorf("ds-sdk source text missing or not escaped")
			}
			assertInOrder(t, paneSection(t, body, HTMX), "views.templ", "handlers.go", "templ Page()", "package hx")
		})
	}
}

// iframeTag matches an iframe's start tag.
var iframeTag = regexp.MustCompile(`<iframe[^>]*>`)

func TestCompareTiming(t *testing.T) {
	const (
		keystrokeLine = "keystroke → drawn: no keystroke timed yet"
		framesLine    = "frames shown: none yet"
	)
	tests := []struct {
		timing Timing
		want   string // the iframes' data-timing; empty for no attribute and no timing line
		line   string // the timing line's first text
	}{
		{NoTiming, "", ""},
		{UntilAnswered, "answered", keystrokeLine},
		{UntilNextFrame, "frame", keystrokeLine},
		{CountFrames, "frames", framesLine},
	}
	for _, tt := range tests {
		t.Run(cmp.Or(string(tt.timing), "none"), func(t *testing.T) {
			ex, _ := testExample("demo", nil, nil)
			ex.Timing = tt.timing
			r := newPagesLab(t, Config{}, ex)
			code, body := get(t, r, "/x/demo", sess1)
			if code != http.StatusOK {
				t.Fatalf("GET /x/demo = %d, want 200", code)
			}
			if tt.want == "" {
				for _, s := range []string{"data-timing", `id="timing-`, "keystroke", "frames shown"} {
					if strings.Contains(body, s) {
						t.Errorf("page without timing contains %q", s)
					}
				}
				return
			}
			for _, col := range Columns {
				pane := paneSection(t, body, col)
				frame := iframeTag.FindString(pane)
				if want := `data-timing="` + tt.want + `"`; !strings.Contains(frame, want) {
					t.Errorf("%s iframe %q lacks %s", col, frame, want)
				}
				line := `<p id="timing-` + string(col) + `" class="timing">` + tt.line + `</p>`
				assertInOrder(t, pane, "<iframe", line, `id="wire-`+string(col)+`"`)
				for _, other := range []string{keystrokeLine, framesLine} {
					if other != tt.line && strings.Contains(pane, other) {
						t.Errorf("%s pane with timing %q contains %q", col, tt.timing, other)
					}
				}
			}
		})
	}
}

func TestCompareOpenAsUser(t *testing.T) {
	for _, open := range []bool{true, false} {
		t.Run(fmt.Sprint("open=", open), func(t *testing.T) {
			ex, _ := testExample("demo", nil, nil)
			ex.OpenAsUser = open
			r := newPagesLab(t, Config{}, ex)
			code, body := get(t, r, "/x/demo", sess1)
			if code != http.StatusOK {
				t.Fatalf("GET /x/demo = %d, want 200", code)
			}
			for _, col := range Columns {
				pane := paneSection(t, body, col)
				head := pane[:strings.Index(pane, "</header>")]
				href := `href="/x/demo/` + string(col) + `/?user=Bea"`
				if open {
					for _, want := range []string{href, `target="_blank"`, "open as Bea"} {
						if !strings.Contains(head, want) {
							t.Errorf("%s pane head lacks %s: %s", col, want, head)
						}
					}
				} else if strings.Contains(head, "open as") || strings.Contains(head, "?user=") {
					t.Errorf("%s pane head has an open-as link: %s", col, head)
				}
			}
		})
	}
}

func TestDatastarPageLayout(t *testing.T) {
	body := render(t, DatastarPage("Live dashboard"), "<p>child</p>")
	assertInOrder(t, body,
		"<title>Live dashboard</title>",
		"/static/vendor/modern-normalize.css", "/static/css/tokens.css", "/static/css/base.css", "/static/css/components.css",
		`<script type="module" src="/static/vendor/datastar/datastar.js">`,
		`<pre id="lab-signals" data-json-signals`,
		`<script defer src="/static/lab/pane.js" data-library="datastar">`,
		"<p>child</p>",
	)
	if !regexp.MustCompile(`<pre id="lab-signals"[^>]*hidden`).MatchString(body) {
		t.Errorf("#lab-signals is not hidden")
	}
	if strings.Contains(body, "htmx") || strings.Contains(body, "lab.css") {
		t.Errorf("Datastar page loads htmx or the lab's own CSS")
	}
}

func TestHTMXPageLayout(t *testing.T) {
	tests := []struct {
		name string
		exts []string
		want []string
	}{
		{"no extensions", nil, []string{
			"<title>Live</title>", "/static/css/components.css",
			`<script src="/static/vendor/htmx/htmx.min.js">`,
			`<script defer src="/static/lab/pane.js" data-library="htmx">`, "<p>child</p>",
		}},
		{"hx-sse", []string{"hx-sse"}, []string{
			"<title>Live</title>", "/static/css/components.css",
			`<script src="/static/vendor/htmx/htmx.min.js">`,
			`<script src="/static/vendor/htmx/ext/hx-sse.min.js">`,
			`<script defer src="/static/lab/pane.js" data-library="htmx">`, "<p>child</p>",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := render(t, HTMXPage("Live", tt.exts), "<p>child</p>")
			assertInOrder(t, body, tt.want...)
			if len(tt.exts) == 0 && strings.Contains(body, "/ext/") {
				t.Errorf("page loads an extension it was not given")
			}
			if strings.Contains(body, "datastar") || strings.Contains(body, "lab.css") {
				t.Errorf("htmx page loads Datastar or the lab's own CSS")
			}
		})
	}
}

func TestCompareUnknown404(t *testing.T) {
	ex, _ := testExample("demo", nil, nil)
	r := newPagesLab(t, Config{}, ex)
	if code, _ := get(t, r, "/x/nope", sess1); code != http.StatusNotFound {
		t.Errorf("GET /x/nope = %d, want 404", code)
	}
}

// TestPageRoutes checks that the index and comparison routes live beside the
// pane mounts without taking their requests.
func TestPageRoutes(t *testing.T) {
	tests := []struct {
		target     string
		sess       session.ID
		wantStatus int
		wantBody   string // a substring
	}{
		{"/", sess1, 200, "Business-app patterns"},
		{"/x/demo", sess1, 200, `src="/x/demo/ds-sdk/"`},
		{"/x/demo/ds-sdk/", sess1, 200, "ds-sdk /"},
		{"/x/demo/htmx/page", sess1, 200, "htmx /page"},
		{"/x/demo/ds-raw", sess1, 308, ""},
		{"/x/demo/elm", sess1, 404, ""},
		{"/x/nope", sess1, 404, ""},
		{"/x/nope/ds-sdk/", sess1, 404, ""},
		{"/", "", 400, "no lab session"},
		{"/x/demo", "", 400, "no lab session"},
	}
	for _, tt := range tests {
		t.Run(tt.target+" "+string(tt.sess), func(t *testing.T) {
			ex, _ := testExample("demo", nil, nil)
			r := newPagesLab(t, Config{}, ex)
			code, body := get(t, r, tt.target, tt.sess)
			if code != tt.wantStatus {
				t.Fatalf("GET %s = %d, want %d", tt.target, code, tt.wantStatus)
			}
			if !strings.Contains(body, tt.wantBody) {
				t.Errorf("body lacks %q", tt.wantBody)
			}
		})
	}
}

func TestRenderNotes(t *testing.T) {
	tests := []struct {
		name    string
		md      string
		present []string
		absent  []string
	}{
		{"table", "| a | b |\n|---|--:|\n| 1 | 2 |\n", []string{"<table>", "<th>a</th>", "<td>1</td>"}, []string{"| a |"}},
		{"raw html left out", "<script>alert(1)</script>\n\ntext\n", []string{"text"}, []string{"<script>"}},
		{"dangerous link left out", "[x](javascript:alert(1))\n", []string{"x"}, []string{"javascript:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html, err := renderNotes(tt.md)
			if err != nil {
				t.Fatalf("renderNotes: %v", err)
			}
			for _, s := range tt.present {
				if !strings.Contains(html, s) {
					t.Errorf("%q lacks %q", html, s)
				}
			}
			for _, s := range tt.absent {
				if strings.Contains(html, s) {
					t.Errorf("%q has %q", html, s)
				}
			}
		})
	}
}

func TestDatastarPageScripts(t *testing.T) {
	body := render(t, DatastarPage("T", "/static/a.js"), "<p>child</p>")
	assertInOrder(t, body,
		`<script defer src="/static/a.js">`,
		`<script type="module" src="/static/vendor/datastar/datastar.js">`,
		"</head>", "<p>child</p>",
	)
}

func TestHTMXPageScripts(t *testing.T) {
	body := render(t, HTMXPage("T", []string{"hx-sse"}, "/static/a.js"), "<p>child</p>")
	// The extension must follow htmx itself, so only the deferred script
	// goes ahead of the library.
	assertInOrder(t, body,
		`<script defer src="/static/a.js">`,
		`<script src="/static/vendor/htmx/htmx.min.js">`,
		`<script src="/static/vendor/htmx/ext/hx-sse.min.js">`,
		"</head>", "<p>child</p>",
	)
}
