// Package dsraw serves the shared live list in Datastar, with handlers
// written on the standard library and a small shared package of Datastar
// framing.
package dsraw

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/ds"
)

// New returns the list served at base, over list, which every session
// shares:
//
//   - GET / renders the page for the user the query parameter user names,
//     Ada when it names none.
//   - GET /stream sends a patch of the whole list, then another each time
//     the list or its count of open streams changes, until the request ends
//     or the list is closed.
//   - POST /add reads the signal text and adds it to the list for the user
//     the query parameter user names.
//   - POST /items/{id}/done sets the item done, or not done, as the query
//     parameter done says: true or false.
//   - DELETE /items/{id} deletes the item.
//
// An add the list carries out is answered with application/json, which
// Datastar patches into the signals: an empty error line, _error, and an
// empty field, text. A done box or a Delete the list carries out is
// answered 204 with no body, the page having emptied the error line as it
// sent the request. An action the list refuses is answered with the
// reason in _error alone.
// Malformed input is answered 400, and anything asked of a closed list 503.
func New(base string, list *livelist.List) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		v, err := list.View()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		render(w, r, ds.Page(base, livelist.UserName(r.URL.Query().Get("user")), v))
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		changes, leave, err := list.Subscribe()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer leave()
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// The first notice is this stream's own arrival, so the first patch
		// is the whole list with the count that includes it.
		for {
			select {
			case <-r.Context().Done():
				return
			case _, ok := <-changes:
				if !ok {
					return
				}
				v, err := list.View()
				if err != nil {
					return
				}
				html, err := dsraw.RenderString(r.Context(), ds.List(base, v))
				if err != nil {
					logStream(r, err)
					return
				}
				// Patches the element with the list's id, morphing it.
				if err := stream.PatchElements(html, dsraw.Patch{}); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	mux.HandleFunc("POST /add", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		_, err := list.Add(sig.Text, livelist.UserName(r.URL.Query().Get("user")))
		act(w, r, err, ds.Added)
	})
	mux.HandleFunc("POST /items/{id}/done", func(w http.ResponseWriter, r *http.Request) {
		id, ok := itemID(w, r)
		if !ok {
			return
		}
		var done bool
		switch r.URL.Query().Get("done") {
		case "true":
			done = true
		case "false":
		default:
			http.Error(w, "bad done: want true or false", http.StatusBadRequest)
			return
		}
		act(w, r, list.SetDone(id, done), nil)
	})
	mux.HandleFunc("DELETE /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := itemID(w, r); ok {
			act(w, r, list.Delete(id), nil)
		}
	})
	return mux
}

// itemID returns the item id in r's path. When it is not a whole number of
// zero or more, it answers 400 and returns false.
func itemID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 0 {
		http.Error(w, "bad item id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// act answers r for err, the outcome of an action: done when the list
// carried it out, or 204 with no body when done is nil; the reason when the
// list refused it; and 503 when the list is closed.
func act(w http.ResponseWriter, r *http.Request, err error, done map[string]string) {
	if err == nil && done == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err == nil {
		answer(w, r, done)
		return
	}
	if msg, ok := ds.Refusal(err); ok {
		answer(w, r, ds.Refused(msg))
		return
	}
	status := http.StatusInternalServerError
	if errors.Is(err, livelist.ErrClosed) {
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
		log.Printf("livelist ds-raw %s: %v", r.URL.Path, err)
	}
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("livelist ds-raw %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("livelist ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
