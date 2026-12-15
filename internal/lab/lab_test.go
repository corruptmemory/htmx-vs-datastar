package lab

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/go-chi/chi/v5"
)

const (
	sess1 session.ID = "s1"
	sess2 session.ID = "s2"
)

// fakeState is an Observable for tests. Its snapshot counts the changes made
// with change; one-slot channels keep it safe to use from the lab's
// goroutines and the test's.
type fakeState struct {
	n        chan int        // one slot: the number of changes so far
	watch    chan struct{}   // what Watch returns; holds one waiting notice
	watching chan int        // one slot: watches not yet stopped
	resets   chan session.ID // the session of each Reset, in order
}

func newFakeState() *fakeState {
	f := &fakeState{
		n:        make(chan int, 1),
		watch:    make(chan struct{}, 1),
		watching: make(chan int, 1),
		resets:   make(chan session.ID, 16),
	}
	f.n <- 0
	f.watching <- 0
	return f
}

func (f *fakeState) Snapshot(session.ID) any {
	n := <-f.n
	f.n <- n
	return map[string]int{"n": n}
}

func (f *fakeState) Watch(session.ID) (<-chan struct{}, func()) {
	f.watching <- <-f.watching + 1
	return f.watch, func() { f.watching <- <-f.watching - 1 }
}

func (f *fakeState) Reset(sess session.ID) { f.resets <- sess }

// change counts one more change and notifies the watcher, unless a notice is
// already waiting.
func (f *fakeState) change() {
	f.n <- <-f.n + 1
	select {
	case f.watch <- struct{}{}:
	default:
	}
}

// watches returns the number of watches not yet stopped.
func (f *fakeState) watches() int {
	n := <-f.watching
	f.watching <- n
	return n
}

// echoHandler answers with its column and the path it sees.
func echoHandler(col Column) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s", col, r.URL.Path)
	})
}

// testExample returns an example with the given slug whose columns are fakes
// served by handler (echoHandler when nil), and the fakes. Its Close sends
// the slug on closes, when closes is not nil.
func testExample(slug string, handler func(Column) http.Handler, closes chan<- string) (Example, map[Column]*fakeState) {
	if handler == nil {
		handler = echoHandler
	}
	states := map[Column]*fakeState{}
	impls := map[Column]Impl{}
	for _, col := range Columns {
		states[col] = newFakeState()
		impls[col] = Impl{Handler: handler(col), State: states[col]}
	}
	ex := Example{Slug: slug, Number: "0", Title: "Demo", Group: AppPatterns, Impls: impls}
	if closes != nil {
		ex.Close = func() { closes <- slug }
	}
	return ex, states
}

// testLab is a lab serving one example, "demo", whose columns are fakes.
type testLab struct {
	lab    *Lab
	store  *inspect.Store
	router chi.Router
	states map[Column]*fakeState
}

// newTestLab returns a lab built from cfg that serves the example "demo",
// with handler giving each column's handler (echoHandler when nil). The lab
// and its store are closed when the test ends.
func newTestLab(t *testing.T, cfg Config, handler func(Column) http.Handler) *testLab {
	t.Helper()
	return newTestLabKeeping(t, cfg, handler, 100)
}

// newTestLabKeeping is newTestLab with a store that keeps the newest perPane
// entries of each column.
func newTestLabKeeping(t *testing.T, cfg Config, handler func(Column) http.Handler, perPane int) *testLab {
	t.Helper()
	ex, states := testExample("demo", handler, nil)
	st := inspect.NewStore(perPane)
	l, err := New(cfg, clock.System{}, st, []Example{ex})
	if err != nil {
		st.Close()
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		select {
		case <-l.quit: // the test closed the lab itself
		default:
			l.Close()
		}
		st.Close()
	})
	r := chi.NewRouter()
	l.Routes(r)
	return &testLab{lab: l, store: st, router: r, states: states}
}

// newRequest returns a request carrying sess, or no session when sess is "".
func newRequest(ctx context.Context, method, target string, body io.Reader, sess session.ID) *http.Request {
	req := httptest.NewRequestWithContext(ctx, method, target, body)
	if sess != "" {
		req = req.WithContext(session.With(req.Context(), sess))
	}
	return req
}

// formRequest returns a POST of the URL-encoded form body to target.
func formRequest(ctx context.Context, target, body string, sess session.ID) *http.Request {
	req := newRequest(ctx, http.MethodPost, target, strings.NewReader(body), sess)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

// serve sends req through the lab's routes and returns the response.
func (tl *testLab) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	tl.router.ServeHTTP(rec, req)
	return rec
}

// captureLog sends the standard logger's output to the returned buffer until
// the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func TestNewRejects(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		edit    func(ex *Example) // applied to the second of two examples
		wantErr string
	}{
		{"duplicate slug", Config{}, func(ex *Example) { ex.Slug = "one" }, `duplicate example slug "one"`},
		{"missing column", Config{}, func(ex *Example) { delete(ex.Impls, HTMX) }, `example "two" has no htmx column`},
		{"unknown column", Config{}, func(ex *Example) { ex.Impls["elm"] = ex.Impls[HTMX] }, `example "two" has an unknown column "elm"`},
		{"no handler", Config{}, func(ex *Example) {
			impl := ex.Impls[DSRaw]
			impl.Handler = nil
			ex.Impls[DSRaw] = impl
		}, `example "two", column ds-raw: no handler`},
		{"no state", Config{}, func(ex *Example) {
			impl := ex.Impls[DSSDK]
			impl.State = nil
			ex.Impls[DSSDK] = impl
		}, `example "two", column ds-sdk: no state`},
		{"empty slug", Config{}, func(ex *Example) { ex.Slug = "" }, `example slug "" is not`},
		{"slug with a slash", Config{}, func(ex *Example) { ex.Slug = "a/b" }, `example slug "a/b" is not`},
		{"default latency", Config{DefaultLatencyMS: 75}, func(*Example) {}, "default latency 75 ms is not one of 0, 50, 200, 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			one, _ := testExample("one", nil, nil)
			two, _ := testExample("two", nil, nil)
			tt.edit(&two)
			st := inspect.NewStore(10)
			defer st.Close()
			l, err := New(tt.cfg, clock.System{}, st, []Example{one, two})
			if err == nil {
				l.Close()
				t.Fatalf("New succeeded, want an error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("New error = %q, want it to contain %q", err, tt.wantErr)
			}
			if l != nil {
				t.Errorf("New returned a lab with its error")
			}
		})
	}
}

func TestValidateTiming(t *testing.T) {
	tests := []struct {
		timing  Timing
		wantErr string // empty for none
	}{
		{NoTiming, ""},
		{UntilAnswered, ""},
		{UntilNextFrame, ""},
		{CountFrames, ""},
		{"soon", `example "demo" has an unknown timing "soon"`},
	}
	for _, tt := range tests {
		t.Run(cmp.Or(string(tt.timing), "none"), func(t *testing.T) {
			ex, _ := testExample("demo", nil, nil)
			ex.Timing = tt.timing
			err := ex.validate()
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("validate() = %v, want nil", err)
			case tt.wantErr != "" && err == nil:
				t.Errorf("validate() = nil, want an error containing %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("validate() = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestPaneMount(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		sess       session.ID
		wantStatus int
		wantBody   string // trimmed
		wantLoc    string
	}{
		{"path relative to the column", "/x/demo/ds-sdk/hello", sess1, 200, "ds-sdk /hello", ""},
		{"column root", "/x/demo/ds-sdk/", sess1, 200, "ds-sdk /", ""},
		{"query kept", "/x/demo/htmx/search?q=jo", sess1, 200, "htmx /search", ""},
		{"each column its own handler", "/x/demo/ds-raw/stream", sess1, 200, "ds-raw /stream", ""},
		{"no trailing slash", "/x/demo/htmx?mode=poll", sess1, 308, "", "/x/demo/htmx/?mode=poll"},
		{"unknown slug", "/x/nope/ds-sdk/", sess1, 404, "404 page not found", ""},
		{"unknown column", "/x/demo/elm/", sess1, 404, "404 page not found", ""},
		{"unknown column, no slash", "/x/demo/elm", sess1, 404, "404 page not found", ""},
		{"no session", "/x/demo/ds-sdk/hello", "", 400, "no lab session", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := newTestLab(t, Config{}, nil)
			rec := tl.serve(newRequest(t.Context(), http.MethodGet, tt.target, nil, tt.sess))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantLoc != "" {
				if got := rec.Header().Get("Location"); got != tt.wantLoc {
					t.Errorf("Location = %q, want %q", got, tt.wantLoc)
				}
				return
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

func TestPaneMountRecordsFullPath(t *testing.T) {
	tl := newTestLab(t, Config{}, nil)
	tl.serve(newRequest(t.Context(), http.MethodGet, "/x/demo/ds-sdk/hello", nil, sess1))
	entries := tl.store.Recent(sess1, "demo")
	if len(entries) != 1 {
		t.Fatalf("store holds %d entries, want 1", len(entries))
	}
	e := entries[0]
	if want := (inspect.Pane{Example: "demo", Column: "ds-sdk"}); e.Pane != want {
		t.Errorf("entry pane = %+v, want %+v", e.Pane, want)
	}
	if e.Path != "/x/demo/ds-sdk/hello" {
		t.Errorf("entry path = %q, want the full path /x/demo/ds-sdk/hello", e.Path)
	}
}

func TestPaneGzipFollowsPrefs(t *testing.T) {
	tests := []struct {
		name     string
		cfgGzip  bool
		form     string // posted to /lab/prefs first, unless empty
		wantGzip bool
	}{
		{"default on", true, "", true},
		{"default off", false, "", false},
		{"session turns it off", true, "gzip=off", false},
		{"session turns it on", false, "gzip=on", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := newTestLab(t, Config{Gzip: tt.cfgGzip}, nil)
			if tt.form != "" {
				if rec := tl.serve(formRequest(t.Context(), "/lab/prefs", tt.form, sess1)); rec.Code != http.StatusNoContent {
					t.Fatalf("POST /lab/prefs = %d, want 204", rec.Code)
				}
			}
			req := newRequest(t.Context(), http.MethodGet, "/x/demo/ds-sdk/", nil, sess1)
			req.Header.Set("Accept-Encoding", "gzip")
			rec := tl.serve(req)
			if got := rec.Header().Get("Content-Encoding") == "gzip"; got != tt.wantGzip {
				t.Errorf("gzipped = %v, want %v", got, tt.wantGzip)
			}
		})
	}
}

func TestReset(t *testing.T) {
	tl := newTestLab(t, Config{}, nil)
	tl.store.Add(inspect.Entry{Session: sess1, Pane: inspect.Pane{Example: "demo", Column: "htmx"}})
	tl.store.Add(inspect.Entry{Session: sess2, Pane: inspect.Pane{Example: "demo", Column: "htmx"}})

	rec := tl.serve(newRequest(t.Context(), http.MethodPost, "/lab/reset/demo", nil, sess1))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST /lab/reset/demo = %d, want 204", rec.Code)
	}
	for _, col := range Columns {
		select {
		case got := <-tl.states[col].resets:
			if got != sess1 {
				t.Errorf("%s: Reset(%q), want Reset(%q)", col, got, sess1)
			}
		default:
			t.Errorf("%s: Reset was not called", col)
		}
	}
	if got := tl.store.Recent(sess1, "demo"); len(got) != 0 {
		t.Errorf("Recent(s1, demo) holds %d entries after reset, want none", len(got))
	}
	if got := tl.store.Recent(sess2, "demo"); len(got) != 1 {
		t.Errorf("Recent(s2, demo) holds %d entries, want the other session's 1 kept", len(got))
	}
}

func TestNoSession(t *testing.T) {
	tests := []struct{ method, target string }{
		{http.MethodGet, "/lab/stream/demo"},
		{http.MethodGet, "/lab/prefs"},
		{http.MethodPost, "/lab/prefs"},
		{http.MethodPost, "/lab/reset/demo"},
		{http.MethodPost, "/lab/kill/demo"},
		{http.MethodGet, "/x/demo/ds-sdk/"},
		{http.MethodPost, "/x/demo/htmx/start"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			tl := newTestLab(t, Config{}, nil)
			rec := tl.serve(newRequest(t.Context(), tt.method, tt.target, nil, ""))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != "no lab session" {
				t.Errorf("body = %q, want %q", got, "no lab session")
			}
		})
	}
}

func TestUnknownExample(t *testing.T) {
	tests := []struct{ method, target string }{
		{http.MethodGet, "/lab/stream/nope"},
		{http.MethodPost, "/lab/reset/nope"},
		{http.MethodPost, "/lab/kill/nope"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			tl := newTestLab(t, Config{}, nil)
			if rec := tl.serve(newRequest(t.Context(), tt.method, tt.target, nil, sess1)); rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404", rec.Code)
			}
		})
	}
}

func TestClose(t *testing.T) {
	logged := captureLog(t)
	closes := make(chan string, 8)
	one, _ := testExample("one", nil, closes)
	two, _ := testExample("two", nil, closes)
	st := inspect.NewStore(10)
	defer st.Close()
	l, err := New(Config{}, clock.System{}, st, []Example{one, two})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	l.Close()
	l.Close()
	close(closes)
	var got []string
	for slug := range closes {
		got = append(got, slug)
	}
	if strings.Join(got, ",") != "one,two" {
		t.Errorf("example Close calls = %v, want [one two]", got)
	}
	if !strings.Contains(logged.String(), "lab: Lab closed twice") {
		t.Errorf("second Close logged %q, want a line saying the lab was closed twice", logged)
	}
}
