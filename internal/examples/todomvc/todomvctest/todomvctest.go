// Package todomvctest holds what the tests of example 11's columns share:
// the page's copy, readers of the app that a page, an answer or a stream
// event shows, the requests each column's page sends, and checks that every
// column must pass.
package todomvctest

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// Full is the error line's copy for an add to a full list.
const Full = "The list is full: 500 todos."

// Hostile is a title that must show as typed, escaped, everywhere it
// appears.
const Hostile = `<b>&amp;"'`

// Two lab sessions, as two browsers have.
const (
	SessA = session.ID("0123456789abcdef0123456789abcdef")
	SessB = session.ID("fedcba9876543210fedcba9876543210")
)

// Todo is one todo as HTML shows it.
type Todo struct {
	ID        int
	Title     string
	Completed bool
}

// Main is the main section as HTML shows it: whether it is hidden, whether
// its toggle-all box is checked, and the todos its list shows.
type Main struct {
	Hidden     bool
	AllChecked bool
	Todos      []Todo
}

// Footer is the footer as HTML shows it: whether it is hidden, the
// counter's HTML, such as "<strong>1</strong> item left", the route of the
// selected filter link, and whether "Clear completed" is hidden.
type Footer struct {
	Hidden      bool
	Count       string
	Selected    string
	ClearHidden bool
}

// App is the main section and the footer, as a page or a stream event shows
// them.
type App struct {
	Main   Main
	Footer Footer
}

var (
	itemRE      = regexp.MustCompile(`(?s)<li\b([^>]*)>\s*<div class="view">(.*?)</li>`)
	toggleRE    = regexp.MustCompile(`<input class="toggle" type="checkbox"([^>]*)>`)
	actionRE    = regexp.MustCompile(`/todos/(\d+)/completed\?completed=(true|false)`)
	allActionRE = regexp.MustCompile(`/todos/all/completed\?completed=(true|false)`)
	labelRE     = regexp.MustCompile(`(?s)<label>(.*?)</label>`)
	destroyRE   = regexp.MustCompile(`<button class="destroy"([^>]*)></button>`)
	editRE      = regexp.MustCompile(`<input class="edit" value="([^"]*)"`)
	mainRE      = regexp.MustCompile(`<section id="main" class="main"([^>]*)>`)
	toggleAllRE = regexp.MustCompile(`<input id="toggle-all" class="toggle-all" type="checkbox"([^>]*)>`)
	allLabelRE  = regexp.MustCompile(`<label for="toggle-all">Mark all as complete</label>`)
	footerRE    = regexp.MustCompile(`(?s)<footer id="footer" class="footer"([^>]*)>(.*?)</footer>`)
	countRE     = regexp.MustCompile(`(?s)<span class="todo-count">(.*?)</span>`)
	filterRE    = regexp.MustCompile(`<a href="([^"]*)"( class="selected")?>(All|Active|Completed)</a>`)
	clearRE     = regexp.MustCompile(`<button class="clear-completed"([^>]*)>Clear completed</button>`)
	hiddenRE    = regexp.MustCompile(`\shidden(?:[\s/>=]|$)`)
	checkedRE   = regexp.MustCompile(`\schecked(?:[\s/>=]|$)`)
	completedRE = regexp.MustCompile(`\sclass="completed"`)
)

// ParseTodos reads the todos that s, HTML holding the list's items, shows,
// in order. Each item must have a toggle box whose action asks for the
// state it lacks, a label with its title, a destroy button that deletes it
// and an edit field holding the title, and carry the class completed
// exactly when its box is checked; ParseTodos fails t otherwise.
func ParseTodos(t testing.TB, s string) []Todo {
	t.Helper()
	var list []Todo
	for _, li := range itemRE.FindAllStringSubmatch(s, -1) {
		box, label, edit := toggleRE.FindStringSubmatch(li[2]), labelRE.FindStringSubmatch(li[2]), editRE.FindStringSubmatch(li[2])
		if box == nil || label == nil || edit == nil {
			t.Fatalf("item %.300q lacks a toggle box, a label or an edit field", li[2])
		}
		action := actionRE.FindStringSubmatch(box[1])
		if action == nil {
			t.Fatalf("toggle box %q sends no state to /todos/<id>/completed", box[0])
		}
		id, _ := strconv.Atoi(action[1])
		td := Todo{ID: id, Title: html.UnescapeString(label[1]), Completed: checkedRE.MatchString(box[1])}
		if action[2] != strconv.FormatBool(!td.Completed) {
			t.Errorf("todo %d, completed %v: its box asks for completed=%s", id, td.Completed, action[2])
		}
		if completedRE.MatchString(li[1]) != td.Completed {
			t.Errorf("todo %d: item attributes %q, box checked %v", id, li[1], td.Completed)
		}
		if got := html.UnescapeString(edit[1]); got != td.Title {
			t.Errorf("todo %d: edit field holds %q, label %q", id, got, td.Title)
		}
		del := destroyRE.FindStringSubmatch(li[2])
		if del == nil || !regexp.MustCompile(`/todos/`+action[1]+`(?:&#39;|")`).MatchString(del[1]) {
			t.Errorf("todo %d: no destroy button that deletes it in %.300q", id, li[2])
		}
		list = append(list, td)
	}
	return list
}

// ParseMain reads the main section in s, if s holds one: whether it is
// hidden, its toggle-all box, which must be labelled "Mark all as
// complete", and every item in s.
func ParseMain(t testing.TB, s string) (Main, bool) {
	t.Helper()
	m := mainRE.FindStringSubmatch(s)
	if m == nil {
		return Main{}, false
	}
	box := toggleAllRE.FindStringSubmatch(s)
	if box == nil || !allLabelRE.MatchString(s) {
		t.Fatalf("main section without a toggle-all box labelled \"Mark all as complete\": %.300q", s)
	}
	checked := CheckToggleAll(t, box[0])
	return Main{Hidden: hiddenRE.MatchString(m[1]), AllChecked: checked, Todos: ParseTodos(t, s)}, true
}

// CheckToggleAll reads box, the toggle-all box's tag, and returns whether it
// is checked. Its action must ask for the state it lacks,
// /todos/all/completed?completed=false when checked and =true when not;
// CheckToggleAll fails t otherwise.
func CheckToggleAll(t testing.TB, box string) bool {
	t.Helper()
	checked := checkedRE.MatchString(box)
	action := allActionRE.FindStringSubmatch(box)
	if action == nil {
		t.Fatalf("toggle-all box %q sends no state to /todos/all/completed", box)
	}
	if action[1] != strconv.FormatBool(!checked) {
		t.Errorf("toggle-all box, checked %v, asks for completed=%s", checked, action[1])
	}
	return checked
}

// ParseFooter reads the footer in s, if s holds one. The footer must hold
// the counter, the links All, Active and Completed to #/, #/active and
// #/completed, in that order, one of them selected, and "Clear completed".
func ParseFooter(t testing.TB, s string) (Footer, bool) {
	t.Helper()
	m := footerRE.FindStringSubmatch(s)
	if m == nil {
		return Footer{}, false
	}
	f := Footer{Hidden: hiddenRE.MatchString(m[1])}
	count := countRE.FindStringSubmatch(m[2])
	clear := clearRE.FindStringSubmatch(m[2])
	if count == nil || clear == nil {
		t.Fatalf("footer without a counter or \"Clear completed\": %.300q", m[2])
	}
	f.Count, f.ClearHidden = count[1], hiddenRE.MatchString(clear[1])
	var routes []string
	for _, a := range filterRE.FindAllStringSubmatch(m[2], -1) {
		routes = append(routes, a[1]+" "+a[3])
		if a[2] != "" {
			if f.Selected != "" {
				t.Errorf("footer selects both %s and %s", f.Selected, a[1])
			}
			f.Selected = a[1]
		}
	}
	if got, want := strings.Join(routes, ", "), "#/ All, #/active Active, #/completed Completed"; got != want {
		t.Errorf("footer links %q, want %q", got, want)
	}
	if f.Selected == "" {
		t.Error("footer selects no filter")
	}
	return f, true
}

// ParseApp reads the main section and the footer in s, failing t when
// either is missing.
func ParseApp(t testing.TB, s string) App {
	t.Helper()
	m, ok := ParseMain(t, s)
	if !ok {
		t.Fatalf("no main section in %.300q", s)
	}
	f, ok := ParseFooter(t, s)
	if !ok {
		t.Fatalf("no footer in %.300q", s)
	}
	return App{Main: m, Footer: f}
}

// Of returns list as HTML shows it.
func Of(list []todos.Todo) []Todo {
	out := []Todo{}
	for _, td := range list {
		out = append(out, Todo{ID: td.ID, Title: td.Title, Completed: td.Completed})
	}
	return out
}

// Equal reports whether a and b hold the same todos in the same order.
func Equal(a, b []Todo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// List returns the todos sess holds in store, failing t when the store is
// closed.
func List(t testing.TB, store *todos.Store, sess session.ID) []Todo {
	t.Helper()
	list, err := store.List(sess)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return Of(list)
}

// Count returns the counter's HTML for n active todos.
func Count(n int) string {
	word := "items"
	if n == 1 {
		word = "item"
	}
	return "<strong>" + strconv.Itoa(n) + "</strong> " + word + " left"
}

// Start adds Milk, Bread and Eggs, ids 1, 2 and 3, to sess's list in store.
func Start(t testing.TB, store *todos.Store, sess session.ID) {
	t.Helper()
	for _, title := range []string{"Milk", "Bread", "Eggs"} {
		if _, err := store.Add(sess, title); err != nil {
			t.Fatalf("Add %q: %v", title, err)
		}
	}
}

// Fill adds todos to sess's list in store until it holds
// [todos.MaxTodos].
func Fill(t testing.TB, store *todos.Store, sess session.ID) {
	t.Helper()
	list, err := store.List(sess)
	if err != nil {
		t.Fatal(err)
	}
	for n := len(list); n < todos.MaxTodos; n++ {
		if _, err := store.Add(sess, "Todo "+strconv.Itoa(n+1)); err != nil {
			t.Fatalf("Add todo %d: %v", n+1, err)
		}
	}
}

// In returns r with sess as its lab session.
func In(sess session.ID, r *http.Request) *http.Request {
	return r.WithContext(session.With(r.Context(), sess))
}

// Request returns a request with method, path and, when not empty, body of
// content type ct.
func Request(method, path, ct, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	return r
}

// Serve serves r from h, in session sess, and returns what h wrote.
func Serve(h http.Handler, sess session.ID, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, In(sess, r))
	return rec
}

// Page returns the page h serves to sess, failing t unless it is 200.
func Page(t testing.TB, h http.Handler, sess session.ID) string {
	t.Helper()
	rec := Serve(h, sess, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d %.200q, want 200", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// Stream is a GET /stream request that a handler serves in a goroutine of a
// testing/synctest bubble.
type Stream struct {
	rec    *httptest.ResponseRecorder
	cancel context.CancelFunc
	done   chan struct{}
}

// OpenStream serves r, a stream request, from h in session sess, in a new
// goroutine of the bubble, with a context derived from t's, then waits
// until every goroutine in the bubble is blocked. The request ends at the
// latest when t's cleanup runs.
func OpenStream(t testing.TB, h http.Handler, sess session.ID, r *http.Request) *Stream {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	s := &Stream{rec: httptest.NewRecorder(), cancel: cancel, done: make(chan struct{})}
	r = r.WithContext(session.With(ctx, sess))
	go func() {
		defer close(s.done)
		h.ServeHTTP(s.rec, r)
	}()
	t.Cleanup(s.Close)
	synctest.Wait()
	return s
}

// Close ends the request, waits for the handler to return, then waits until
// every goroutine in the bubble is blocked. It may be called more than once.
func (s *Stream) Close() {
	s.cancel()
	<-s.done
	synctest.Wait()
}

// Ended reports whether the handler has returned.
func (s *Stream) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// Recorder returns the recorder the handler writes to. Read it only while
// every other goroutine in the bubble is blocked, as after synctest.Wait.
func (s *Stream) Recorder() *httptest.ResponseRecorder { return s.rec }

// Messages returns the data of each unnamed event sent so far, as htmx's
// hx-sse swaps it, failing t for a named event. Call it only while every
// other goroutine in the bubble is blocked.
func (s *Stream) Messages(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, e := range ssetest.Parse(t, s.rec.Body.Bytes()) {
		if e.Name != "" {
			t.Fatalf("event %q, want unnamed messages only", e.Name)
		}
		out = append(out, e.Data)
	}
	return out
}

// Events returns the HTML of each datastar-patch-elements event sent so far,
// failing t for any other event or one that names a selector or a mode.
// Call it only while every other goroutine in the bubble is blocked.
func (s *Stream) Events(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, e := range ssetest.Parse(t, s.rec.Body.Bytes()) {
		if e.Name != "datastar-patch-elements" {
			t.Fatalf("event %q, want datastar-patch-elements", e.Name)
		}
		var lines []string
		for _, line := range strings.Split(e.Data, "\n") {
			v, ok := strings.CutPrefix(line, "elements ")
			if !ok {
				t.Fatalf("data line %q, want only elements lines", line)
			}
			lines = append(lines, v)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return out
}
