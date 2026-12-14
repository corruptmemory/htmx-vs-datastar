// Package hx serves the shared live list in htmx 4, with handlers written on
// the standard library and a small shared server-sent events writer.
package hx

import (
	"errors"
	"html"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// New returns the list served at base, over list, which every session
// shares:
//
//   - GET / renders the page for the user the query parameter user names,
//     Ada when it names none.
//   - GET /stream sends a message of the whole list, then another each time
//     the list or its count of open streams changes, until the request ends
//     or the list is closed.
//   - POST /add adds the form field text to the list for the user the query
//     parameter user names.
//   - POST /items/{id}/done sets the item done when the form field done is
//     "on", and not done when there is none.
//   - DELETE /items/{id} deletes the item.
//
// An action the list carries out is answered 200 with no body; one it
// refuses, with the reason as the body: 422 for empty text, 409 for a full
// list, 404 for an item that is gone. Malformed input is answered 400, and
// anything asked of a closed list 503.
func New(base string, list *livelist.List) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		v, err := list.View()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		render(w, r, Page(base, livelist.UserName(r.URL.Query().Get("user")), v))
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		changes, leave, err := list.Subscribe()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer leave()
		stream, err := sse.NewWriter(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// The first notice is this stream's own arrival, so the first
		// message is the whole list with the count that includes it.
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
				var b strings.Builder
				if err := List(base, v).Render(r.Context(), &b); err != nil {
					logStream(r, err)
					return
				}
				// An unnamed message is swapped into the section that
				// opened the stream, replacing the list.
				if err := stream.Send(sse.Event{Data: b.String()}); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	mux.HandleFunc("POST /add", func(w http.ResponseWriter, r *http.Request) {
		_, err := list.Add(r.PostFormValue("text"), livelist.UserName(r.URL.Query().Get("user")))
		act(w, r, err)
	})
	mux.HandleFunc("POST /items/{id}/done", func(w http.ResponseWriter, r *http.Request) {
		id, ok := itemID(w, r)
		if !ok {
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
			return
		}
		var done bool
		switch v := r.PostForm["done"]; {
		case len(v) == 0:
		case len(v) == 1 && v[0] == "on":
			done = true
		default:
			http.Error(w, `bad done: want "on" or none`, http.StatusBadRequest)
			return
		}
		act(w, r, list.SetDone(id, done))
	})
	mux.HandleFunc("DELETE /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := itemID(w, r); ok {
			act(w, r, list.Delete(id))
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

// act answers r for err, the outcome of an action: 200 with no body when
// the list carried it out, which empties the error line; the reason, with
// its status, when the list refused it; and 503 when the list is closed.
func act(w http.ResponseWriter, r *http.Request, err error) {
	var status int
	var msg string
	switch {
	case err == nil:
		return
	case errors.Is(err, livelist.ErrEmpty):
		status, msg = http.StatusUnprocessableEntity, "Type something to add."
	case errors.Is(err, livelist.ErrFull):
		status, msg = http.StatusConflict, "The list is full: "+strconv.Itoa(livelist.MaxItems)+" items."
	case errors.Is(err, livelist.ErrNotFound):
		status, msg = http.StatusNotFound, "That item is no longer on the list."
	case errors.Is(err, livelist.ErrClosed):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// htmx swaps an error answer too, so the reason lands in the error line.
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := io.WriteString(w, html.EscapeString(msg)); err != nil && r.Context().Err() == nil {
		log.Printf("livelist htmx %s: %v", r.URL.Path, err)
	}
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("livelist htmx %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("livelist htmx %s: stream: %v", r.URL.Path, err)
	}
}
