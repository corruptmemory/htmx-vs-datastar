// Package dsraw serves the admin table in Datastar, with handlers written on
// the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the admin table served at base, over the users in store, one
// list for each session. Every request but GET / carries the page's
// signals, GET /rows only those of the query, or none with back=1;
// malformed signals are answered 400, a closed store 503.
//
//   - GET / renders the page at the query in the address.
//   - GET /rows, whose request carries the query's signals alone, patches
//     the signals of the table at that query, clearing the selection and
//     the edit signals, then the table, then pushes the address of that
//     query onto the browser's history. With back=1 the request carries no
//     signals, the table is at the query of the address's other
//     parameters, and nothing is pushed.
//   - GET /users/{id}/edit patches the user's edit signals with its fields,
//     then the user's row as an edit row, whose name field takes focus.
//   - GET /users/{id} patches the user's display row, whose Edit takes
//     focus, and removes its edit signals.
//   - PUT /users/{id} saves the user's edit signals, patches the display
//     row, whose Edit takes focus, and removes them, or, when they are
//     invalid, answers text/html, the edit row with the messages, which
//     Datastar patches by its id.
//   - DELETE /users/{id} deletes the user and patches the table with a
//     message.
//   - POST /bulk/activate and POST /bulk/deactivate set the selected users
//     active or inactive and patch the table with a message.
//
// A user that no longer exists patches the table with [ds.Gone]. Every
// patch of the table clears the selection and removes the edit signals.
func New(base string, store *users.Store) http.Handler {
	mux := http.NewServeMux()
	// table patches the table at the signals' query, with msg.
	table := func(w http.ResponseWriter, r *http.Request, sig ds.Signals, msg string) {
		p, err := store.List(session.From(r.Context()), sig.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		if stream, ok := newStream(w, r); ok {
			logStream(r, patchTable(r.Context(), stream, base, p, false, len(sig.Edit) > 0, msg))
		}
	}
	// fail answers err from the store: ErrNotFound with the table and
	// ds.Gone, ErrClosed, its only other error, with 503.
	fail := func(w http.ResponseWriter, r *http.Request, sig ds.Signals, err error) {
		if errors.Is(err, users.ErrNotFound) {
			table(w, r, sig, ds.Gone)
			return
		}
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	}
	// closeRow answers with u's display row, whose Edit takes focus, then
	// removes u's edit signals.
	closeRow := func(w http.ResponseWriter, r *http.Request, u users.User) {
		stream, ok := newStream(w, r)
		if !ok {
			return
		}
		err := patchElement(r.Context(), stream, ds.Row(base, u, true))
		if err == nil {
			err = stream.PatchSignals(ds.Edited(u))
		}
		logStream(r, err)
	}

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := store.List(session.From(r.Context()), users.ParseQuery(r.URL.Query()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		templ.Handler(ds.Page(base, p)).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /rows", func(w http.ResponseWriter, r *http.Request) {
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		// After Back or Forward the query is the address's, which the
		// signals do not hold yet.
		back := r.URL.Query().Get("back") == "1"
		q := sig.Query()
		if back {
			q = users.ParseQuery(r.URL.Query())
		}
		p, err := store.List(session.From(r.Context()), q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		stream, ok := newStream(w, r)
		if !ok {
			return
		}
		// The request carries no edit signals, so it cannot say whether a
		// row is open: the answer removes them whatever the page holds.
		if err := patchTable(r.Context(), stream, base, p, back, true, ""); err != nil || back {
			logStream(r, err)
			return
		}
		// A new history entry, so that Back returns to this one.
		logStream(r, stream.ExecuteScript(fmt.Sprintf(`history.pushState({}, "", %q)`, ds.URL(base, p.Query))))
	})
	mux.HandleFunc("GET /users/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		u, err := store.Get(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, sig, err)
			return
		}
		stream, ok := newStream(w, r)
		if !ok {
			return
		}
		// The signals go first, so the edit row's inputs bind to u's fields.
		if err := stream.PatchSignals(ds.Editing(u)); err != nil {
			logStream(r, err)
			return
		}
		logStream(r, patchElement(r.Context(), stream, ds.EditRow(base, u, nil)))
	})
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		u, err := store.Get(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, sig, err)
			return
		}
		closeRow(w, r, u)
	})
	mux.HandleFunc("PUT /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		sess, id := session.From(r.Context()), userID(r)
		e := sig.EditOf(id)
		u, err := store.Update(sess, id, users.Edit{Name: e.Name, Email: e.Email, Role: e.Role})
		var ve *users.ValidationError
		if errors.As(err, &ve) {
			// The inputs keep what was typed; the rest of the row is the
			// stored user's.
			if u, err = store.Get(sess, id); err != nil {
				fail(w, r, sig, err)
				return
			}
			// One text/html body, not a stream: Datastar morphs it into the
			// row with its id.
			templ.Handler(ds.EditRow(base, u, ve)).ServeHTTP(w, r)
			return
		}
		if err != nil {
			fail(w, r, sig, err)
			return
		}
		closeRow(w, r, u)
	})
	mux.HandleFunc("DELETE /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		u, err := store.Delete(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, sig, err)
			return
		}
		table(w, r, sig, "Deleted "+u.Name+".")
	})
	mux.HandleFunc("POST /bulk/{action}", func(w http.ResponseWriter, r *http.Request) {
		var active bool
		switch r.PathValue("action") {
		case "activate":
			active = true
		case "deactivate":
		default:
			http.NotFound(w, r)
			return
		}
		sig, ok := readSignals(w, r)
		if !ok {
			return
		}
		msg := ds.NoneSelected
		if ids := sig.SelectedIDs(); len(ids) > 0 {
			n, err := store.SetActive(session.From(r.Context()), ids, active)
			if err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			msg = ds.BulkMessage(active, n)
		}
		table(w, r, sig, msg)
	})
	return mux
}

// readSignals reads the page's signals from r. When they are malformed it
// answers 400 and reports false.
func readSignals(w http.ResponseWriter, r *http.Request) (ds.Signals, bool) {
	var sig ds.Signals
	if err := dsraw.ReadSignals(r, &sig); err != nil {
		http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
		return sig, false
	}
	return sig, true
}

// newStream starts an event stream on w. When it cannot, it answers 500
// and reports false.
func newStream(w http.ResponseWriter, r *http.Request) (*dsraw.Stream, bool) {
	stream, err := dsraw.NewStream(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return stream, true
}

// userID returns the user ID in r's path, or 0, which no user has, when it
// is not a number.
func userID(r *http.Request) int {
	id, _ := strconv.Atoi(r.PathValue("id"))
	return id
}

// patchElement renders c with ctx and patches the element with its id.
func patchElement(ctx context.Context, stream *dsraw.Stream, c templ.Component) error {
	html, err := dsraw.RenderString(ctx, c)
	if err != nil {
		return err
	}
	return stream.PatchElements(html, dsraw.Patch{})
}

// patchTable patches the signals of the table at p, removing the
// selection, q too when withQ is set, and the edit signals when editing is
// set; then it replaces the table with the one at p and msg, without a
// morph, so that no box keeps a tick.
func patchTable(ctx context.Context, stream *dsraw.Stream, base string, p users.Page, withQ, editing bool, msg string) error {
	if err := stream.PatchSignals(ds.Shown(p, withQ, editing)); err != nil {
		return err
	}
	html, err := dsraw.RenderString(ctx, ds.Section(base, p, msg))
	if err != nil {
		return err
	}
	return stream.PatchElements(html, dsraw.Patch{Mode: "replace"})
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("admintable ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
