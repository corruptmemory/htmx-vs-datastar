// Package dsraw serves TodoMVC in Datastar, with handlers written on the
// standard library and a small shared package of Datastar framing.
package dsraw

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns TodoMVC served at base, over store, which keeps each
// session's list:
//
//   - GET / renders the page, every todo shown.
//   - GET /stream sends a patch of the app under the route the signal
//     filter names, then another each time the session's list changes,
//     until the request ends or the store is closed.
//   - POST /todos reads the signal title and adds a todo with it.
//   - POST /todos/{id}/completed and POST /todos/all/completed set todo id,
//     or every todo, completed or not, as the query parameter completed
//     says: true or false.
//   - POST /todos/{id}/title reads the signal title and gives it to todo
//     id; a title left empty deletes the todo.
//   - DELETE /todos/{id} deletes todo id, and DELETE /todos/completed every
//     completed todo.
//
// An add carried out is answered with application/json, which Datastar
// patches into the signals: an empty field, title, and an empty error line,
// _error. An add to a full list is answered with the error line alone, so
// the field keeps its text. Every other action carried out, and an add of
// an empty title, is answered 204 with no body: the stream brings the
// change. An id not in the list is answered 404, malformed input 400, and
// anything asked of a closed store 503.
func New(base string, store *todos.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		list, err := store.List(session.From(r.Context()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		render(w, r, ds.Page(base, list))
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		sess := session.From(r.Context())
		changes, stop, err := store.Updates(sess)
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer stop()
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f := ds.ParseFilter(sig.Filter)
		for {
			list, err := store.List(sess)
			if err != nil {
				return
			}
			html, err := dsraw.RenderString(r.Context(), ds.App(base, list, f))
			if err != nil {
				logStream(r, err)
				return
			}
			// Patches the elements with the ids main and footer, morphing
			// each.
			if err := stream.PatchElements(html, dsraw.Patch{}); err != nil {
				logStream(r, err)
				return
			}
			select {
			case <-r.Context().Done():
				return
			case _, ok := <-changes:
				if !ok {
					return
				}
			}
		}
	})
	mux.HandleFunc("POST /todos", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		_, err := store.Add(session.From(r.Context()), sig.Title)
		switch {
		case err == nil:
			answer(w, r, ds.Added)
		case errors.Is(err, todos.ErrFull):
			answer(w, r, ds.Full)
		case errors.Is(err, todos.ErrEmpty):
			w.WriteHeader(http.StatusNoContent)
		default:
			fail(w, err)
		}
	})
	mux.HandleFunc("POST /todos/all/completed", func(w http.ResponseWriter, r *http.Request) {
		if completed, ok := wanted(w, r); ok {
			act(w, store.SetAllCompleted(session.From(r.Context()), completed))
		}
	})
	mux.HandleFunc("POST /todos/{id}/completed", func(w http.ResponseWriter, r *http.Request) {
		id, ok := todoID(w, r)
		if !ok {
			return
		}
		if completed, ok := wanted(w, r); ok {
			act(w, store.SetCompleted(session.From(r.Context()), id, completed))
		}
	})
	mux.HandleFunc("POST /todos/{id}/title", func(w http.ResponseWriter, r *http.Request) {
		id, ok := todoID(w, r)
		if !ok {
			return
		}
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		_, err := store.Rename(session.From(r.Context()), id, sig.Title)
		act(w, err)
	})
	mux.HandleFunc("DELETE /todos/completed", func(w http.ResponseWriter, r *http.Request) {
		act(w, store.ClearCompleted(session.From(r.Context())))
	})
	mux.HandleFunc("DELETE /todos/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := todoID(w, r); ok {
			act(w, store.Delete(session.From(r.Context()), id))
		}
	})
	return mux
}

// todoID returns the todo id in r's path. When it is not a whole number of
// zero or more, it answers 400 and returns false.
func todoID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 0 {
		http.Error(w, "bad todo id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// wanted returns the state r's query parameter completed asks for. When it
// is neither true nor false, it answers 400 and returns false.
func wanted(w http.ResponseWriter, r *http.Request) (completed, ok bool) {
	switch r.URL.Query().Get("completed") {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	http.Error(w, "bad completed: want true or false", http.StatusBadRequest)
	return false, false
}

// act answers an action whose outcome is err: 204 with no body when the
// store carried it out, the stream bringing the change; otherwise as
// [fail] does.
func act(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fail answers err, an error from the store: 404 for an id not in the
// list, 503 for a closed store, and 500 for anything else.
func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, todos.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, todos.ErrClosed):
		status = http.StatusServiceUnavailable
	}
	http.Error(w, err.Error(), status)
}

// answer answers r with signals, as JSON, which Datastar patches into the
// page's signals. A failed write is logged, unless the client has gone.
func answer(w http.ResponseWriter, r *http.Request, signals map[string]string) {
	b, err := json.Marshal(signals)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write(b); err != nil && r.Context().Err() == nil {
		log.Printf("todomvc ds-raw %s: %v", r.URL.Path, err)
	}
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("todomvc ds-raw %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("todomvc ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
