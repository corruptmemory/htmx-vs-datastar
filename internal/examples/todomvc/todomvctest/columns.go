package todomvctest

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Outcome is what the list made of an action.
type Outcome int

// The outcomes of an action.
const (
	// Done is an action the list carried out.
	Done Outcome = iota
	// Nothing is an add whose title is empty once normalized: nothing is
	// added and the field keeps its text.
	Nothing
	// Refused is an add to a full list: nothing is added, the field keeps its
	// text and the error line shows [Full].
	Refused
	// NotFound is an action on an id the list does not hold.
	NotFound
)

// Column says how the page of one column talks to its handler: the
// requests it sends and how it reads the answers.
type Column struct {
	// Name is the column's name, such as "ds-sdk", which its log lines
	// carry.
	Name string
	// Base is the path the handler is served at.
	Base string
	// New returns the column's handler, served at base, over store.
	New func(base string, store *todos.Store) http.Handler
	// Add, SetCompleted, SetAllCompleted, Rename, Delete and
	// ClearCompleted return the requests the page sends to add a todo with
	// title, to set todo id completed or not, to set every todo so, to give
	// todo id a title, to delete it, and to clear the completed todos, each
	// with the page showing every todo, the route #/.
	Add             func(title string) *http.Request
	SetCompleted    func(id string, completed bool) *http.Request
	SetAllCompleted func(completed bool) *http.Request
	Rename          func(id, title string) *http.Request
	Delete          func(id string) *http.Request
	ClearCompleted  func() *http.Request
	// Answer checks the answer to an action, an add when add is set, whose
	// outcome was out, and returns the error line it sets, or "" when it
	// sets none. It fails t when the page would not read the answer that
	// way, or when an add's answer does not empty the field exactly when the
	// add was carried out.
	Answer func(t testing.TB, rec *httptest.ResponseRecorder, out Outcome, add bool) string
	// Shows returns the todos and the footer that h shows sess under route,
	// such as "#/active", beyond the page, which shows every todo: in
	// Datastar the first event of a stream opened with that route, in htmx
	// the answer to the request the route's link sends. The raw HTML comes
	// last.
	Shows func(t testing.TB, h http.Handler, sess session.ID, route string) ([]Todo, Footer, string)
	// HandMade are requests the page never sends whose input is malformed.
	// Each must be answered 400 and change nothing.
	HandMade []*http.Request
}

// Datastar returns the Datastar column called name, served at base by the
// handler new makes. Its add posts the signals, {"title": …}, to /todos; a
// toggle box posts to /todos/<id>/completed?completed=true or false, the
// toggle-all box to /todos/all/completed?completed=…, an edit posts
// {"title": …} to /todos/<id>/title, a destroy button deletes /todos/<id>
// and "Clear completed" deletes /todos/completed, the others carrying the
// signals as the page sends them. Its stream is GET /stream with the
// route as the signal filter. An add carried out is answered 200
// application/json, signals that empty the field, title, and the error
// line, _error; an add to a full list sets the error line alone; an add of
// an empty title, and every other action carried out, is answered 204 with
// no body, the stream bringing the change.
func Datastar(name, base string, new func(string, *todos.Store) http.Handler) Column {
	const jsonCT = "application/json"
	signals := `{"title":""}`
	return Column{
		Name: name,
		Base: base,
		New:  new,
		Add: func(title string) *http.Request {
			b, _ := json.Marshal(map[string]string{"title": title})
			return Request("POST", "/todos", jsonCT, string(b))
		},
		SetCompleted: func(id string, completed bool) *http.Request {
			return Request("POST", "/todos/"+id+"/completed?completed="+strconv.FormatBool(completed), jsonCT, signals)
		},
		SetAllCompleted: func(completed bool) *http.Request {
			return Request("POST", "/todos/all/completed?completed="+strconv.FormatBool(completed), jsonCT, signals)
		},
		Rename: func(id, title string) *http.Request {
			b, _ := json.Marshal(map[string]string{"title": title})
			return Request("POST", "/todos/"+id+"/title", jsonCT, string(b))
		},
		Delete: func(id string) *http.Request {
			return Request("DELETE", "/todos/"+id+"?datastar="+url.QueryEscape(signals), "", "")
		},
		ClearCompleted: func() *http.Request {
			return Request("DELETE", "/todos/completed?datastar="+url.QueryEscape(signals), "", "")
		},
		Answer: datastarAnswer,
		Shows: func(t testing.TB, h http.Handler, sess session.ID, route string) ([]Todo, Footer, string) {
			t.Helper()
			s := OpenStream(t, h, sess, StreamRequest(route))
			defer s.Close()
			events := s.Events(t)
			if len(events) != 1 {
				t.Fatalf("stream opened with %d events, want 1", len(events))
			}
			app := ParseApp(t, events[0])
			return app.Main.Todos, app.Footer, events[0]
		},
		HandMade: []*http.Request{
			Request("POST", "/todos", jsonCT, `{"title":`),
			Request("POST", "/todos", jsonCT, `{"title":7}`),
			Request("POST", "/todos", jsonCT, ``),
			Request("POST", "/todos/1/title", jsonCT, `{"title":`),
			Request("POST", "/todos/1/title", jsonCT, `["Milk"]`),
			Request("POST", "/todos/x/title", jsonCT, `{"title":"Milk"}`),
			Request("POST", "/todos/1/completed?completed=maybe", jsonCT, signals),
			Request("POST", "/todos/1/completed", jsonCT, signals),
			Request("POST", "/todos/x/completed?completed=true", jsonCT, signals),
			Request("POST", "/todos/-1/completed?completed=true", jsonCT, signals),
			Request("POST", "/todos/1.5/completed?completed=true", jsonCT, signals),
			Request("POST", "/todos/99999999999999999999/completed?completed=true", jsonCT, signals),
			Request("POST", "/todos/all/completed?completed=yes", jsonCT, signals),
			Request("DELETE", "/todos/x", "", ""),
			Request("DELETE", "/todos/-2", "", ""),
			Request("GET", "/stream?datastar="+url.QueryEscape(`{"filter":`), "", ""),
			Request("GET", "/stream?datastar="+url.QueryEscape(`{"filter":3}`), "", ""),
		},
	}
}

// StreamRequest returns the request a Datastar page sends for its stream
// under route, such as "#/active": the route is the signal filter.
func StreamRequest(route string) *http.Request {
	b, _ := json.Marshal(map[string]string{"filter": route})
	return httptest.NewRequest("GET", "/stream?datastar="+url.QueryEscape(string(b)), nil)
}

// datastarAnswer reads a Datastar column's answer: 200 application/json
// signals for an add carried out or refused, 404 for an id the list does
// not hold, and 204 with no body otherwise.
func datastarAnswer(t testing.TB, rec *httptest.ResponseRecorder, out Outcome, add bool) string {
	t.Helper()
	switch {
	case out == NotFound:
		if rec.Code != http.StatusNotFound {
			t.Fatalf("answer %d %.120q, want 404", rec.Code, rec.Body.String())
		}
		return ""
	case !add || out == Nothing:
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("answer %d %.120q, want 204 with no body", rec.Code, rec.Body.String())
		}
		return ""
	}
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || ct != "application/json" {
		t.Fatalf("answer %d %q %.120q, want 200 application/json", rec.Code, ct, rec.Body.String())
	}
	var signals map[string]*string
	if err := json.Unmarshal(rec.Body.Bytes(), &signals); err != nil {
		t.Fatalf("answer %q: %v", rec.Body.String(), err)
	}
	line, ok := signals["_error"]
	if !ok || line == nil {
		t.Fatalf("answer %q sets no _error signal", rec.Body.String())
	}
	title, emptied := signals["title"]
	if want := out == Done; emptied != want || emptied && (title == nil || *title != "") {
		t.Errorf("answer %q: want the field emptied: %v", rec.Body.String(), want)
	}
	if len(signals) > 2 || len(signals) == 2 && !emptied {
		t.Errorf("answer %q sets signals beyond _error and title", rec.Body.String())
	}
	return *line
}

// PaneURL is the URL htmx sends as HX-Current-URL for a pane at base showing
// route.
func PaneURL(base, route string) string { return "https://127.0.0.1:8445" + base + "/" + route }

// HTMX returns the htmx column, served at base by the handler new makes. Its
// add posts the form field title to /todos; a toggle box posts to
// /todos/<id>/completed?completed=true or false, the toggle-all box to
// /todos/all/completed?completed=…, an edit posts its field title to
// /todos/<id>/title, a destroy button deletes /todos/<id> and "Clear
// completed" deletes /todos/completed. Each request carries the pane's URL
// in HX-Current-URL, whose fragment is the route. An action carried out is
// answered 200 text/html, an add of an empty title 204 with no body, an add
// to a full list 409 with [Full] as its body, which the form puts in the
// error line, and an id the list does not hold 404. An add answered 200
// resets the form and empties the error line.
func HTMX(base string, new func(string, *todos.Store) http.Handler) Column {
	const form = "application/x-www-form-urlencoded"
	at := func(r *http.Request) *http.Request {
		r.Header.Set("HX-Request", "true")
		r.Header.Set("HX-Current-URL", PaneURL(base, ""))
		return r
	}
	return Column{
		Name: "htmx",
		Base: base,
		New:  new,
		Add: func(title string) *http.Request {
			return at(Request("POST", "/todos", form, url.Values{"title": {title}}.Encode()))
		},
		SetCompleted: func(id string, completed bool) *http.Request {
			return at(Request("POST", "/todos/"+id+"/completed?completed="+strconv.FormatBool(completed), "", ""))
		},
		SetAllCompleted: func(completed bool) *http.Request {
			return at(Request("POST", "/todos/all/completed?completed="+strconv.FormatBool(completed), "", ""))
		},
		Rename: func(id, title string) *http.Request {
			return at(Request("POST", "/todos/"+id+"/title", form, url.Values{"title": {title}}.Encode()))
		},
		Delete:         func(id string) *http.Request { return at(Request("DELETE", "/todos/"+id, "", "")) },
		ClearCompleted: func() *http.Request { return at(Request("DELETE", "/todos/completed", "", "")) },
		Answer:         htmxAnswer,
		Shows: func(t testing.TB, h http.Handler, sess session.ID, route string) ([]Todo, Footer, string) {
			t.Helper()
			r := FilterRequest(base, route)
			rec := Serve(h, sess, r)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /todos under %q = %d %.200q, want 200", route, rec.Code, rec.Body.String())
			}
			raw := rec.Body.String()
			f, ok := ParseFooter(t, raw)
			if !ok {
				t.Fatalf("answer under %q carries no footer: %.300q", route, raw)
			}
			return ParseTodos(t, raw), f, raw
		},
		HandMade: []*http.Request{
			at(Request("POST", "/todos", form, "title=%zz")),
			at(Request("POST", "/todos", form, "title=Milk&title=Bread")),
			at(Request("POST", "/todos/1/title", form, "title=a&title=b")),
			at(Request("POST", "/todos/x/title", form, "title=Milk")),
			at(Request("POST", "/todos/1/completed?completed=maybe", "", "")),
			at(Request("POST", "/todos/1/completed", "", "")),
			at(Request("POST", "/todos/x/completed?completed=true", "", "")),
			at(Request("POST", "/todos/-1/completed?completed=true", "", "")),
			at(Request("POST", "/todos/1.5/completed?completed=true", "", "")),
			at(Request("POST", "/todos/99999999999999999999/completed?completed=true", "", "")),
			at(Request("POST", "/todos/all/completed?completed=on", "", "")),
			at(Request("DELETE", "/todos/x", "", "")),
			at(Request("DELETE", "/todos/-2", "", "")),
		},
	}
}

// FilterRequest returns the request an htmx page at base sends when its
// route becomes route, such as "#/active".
func FilterRequest(base, route string) *http.Request {
	r := httptest.NewRequest("GET", "/todos", nil)
	r.Header.Set("HX-Request", "true")
	r.Header.Set("HX-Current-URL", PaneURL(base, route))
	return r
}

// htmxStatus is the status the htmx column answers each outcome with.
var htmxStatus = map[Outcome]int{Done: http.StatusOK, Nothing: http.StatusNoContent, Refused: http.StatusConflict, NotFound: http.StatusNotFound}

// htmxAnswer reads the htmx column's answer. A refusal's body is the error
// line; an add carried out empties it out of band. The add form resets
// itself after a 200 answer, so the status alone says whether the field is
// emptied.
func htmxAnswer(t testing.TB, rec *httptest.ResponseRecorder, out Outcome, add bool) string {
	t.Helper()
	if want := htmxStatus[out]; rec.Code != want {
		t.Fatalf("answer %d %.120q, want %d", rec.Code, rec.Body.String(), want)
	}
	if out == Nothing && rec.Body.Len() != 0 {
		t.Errorf("answer to an empty add %.120q, want no body", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); rec.Body.Len() > 0 && !strings.HasPrefix(ct, "text/html") {
		t.Errorf("answer of type %q, want text/html", ct)
	}
	const cleared = `<p id="todo-error" hx-swap-oob="innerHTML"></p>`
	if got, want := strings.Contains(rec.Body.String(), cleared), add && out == Done; got != want {
		t.Errorf("answer %.300q empties the error line: %v, want %v", rec.Body.String(), got, want)
	}
	if out == Refused {
		return html.UnescapeString(rec.Body.String())
	}
	return ""
}
