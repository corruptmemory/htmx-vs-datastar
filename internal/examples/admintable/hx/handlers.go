// Package hx serves the admin table in htmx 4, with handlers written on the
// standard library.
package hx

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the admin table served at base, over the users in store, one
// list for each session. The table's query travels as the parameters q,
// role, sort, desc and page; a closed store is answered 503.
//
//   - GET / renders the page at the query in the address. It also answers
//     htmx's history restore, which asks for the page at an address that
//     an earlier answer pushed.
//   - GET /rows answers with the table at the query in the address, and
//     pushes that query's address onto the browser's history.
//   - GET /users/{id}/edit answers with the user's edit row, whose Save
//     carries the query in the address and whose name field takes focus.
//   - GET /users/{id} answers with the user's display row, whose Edit takes
//     focus.
//   - PUT /users/{id} saves the form fields name, email and role and
//     answers with the display row, whose Edit takes focus, or, when they
//     are invalid, 422 with the edit row and the messages, which htmx
//     morphs into the row, as HX-Reswap asks, so focus stays where it was.
//   - DELETE /users/{id} deletes the user and answers with the table and a
//     message.
//   - POST /bulk/activate and POST /bulk/deactivate set the users in the
//     form's id fields active or inactive and answer with the table and a
//     message.
//
// A user that no longer exists is answered with the table and [Gone], in
// place of the row the request targets.
func New(base string, store *users.Store) http.Handler {
	mux := http.NewServeMux()
	// table answers with the table at the query in v, with msg.
	table := func(w http.ResponseWriter, r *http.Request, v url.Values, msg string) {
		p, err := store.List(session.From(r.Context()), users.ParseQuery(v))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		templ.Handler(Section(base, p, msg)).ServeHTTP(w, r)
	}
	// fail answers err from the store: ErrNotFound with the table at the
	// query in v and Gone, swapped for the section; ErrClosed, its only
	// other error, with 503.
	fail := func(w http.ResponseWriter, r *http.Request, v url.Values, err error) {
		if errors.Is(err, users.ErrNotFound) {
			w.Header().Set("HX-Retarget", "#users")
			table(w, r, v, Gone)
			return
		}
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	}

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := store.List(session.From(r.Context()), users.ParseQuery(r.URL.Query()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		templ.Handler(Page(base, p)).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /rows", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		p, err := store.List(session.From(r.Context()), users.ParseQuery(v))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("HX-Push-Url", URL(base, p.Query))
		templ.Handler(Section(base, p, "")).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /users/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		u, err := store.Get(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, v, err)
			return
		}
		e := users.Edit{Name: u.Name, Email: u.Email, Role: string(u.Role)}
		templ.Handler(EditRow(base, u, e, nil, users.ParseQuery(v))).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		u, err := store.Get(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, r.URL.Query(), err)
			return
		}
		templ.Handler(Row(base, u, true)).ServeHTTP(w, r)
	})
	mux.HandleFunc("PUT /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		e := users.Edit{Name: r.PostFormValue("name"), Email: r.PostFormValue("email"), Role: r.PostFormValue("role")}
		sess, id := session.From(r.Context()), userID(r)
		u, err := store.Update(sess, id, e)
		var ve *users.ValidationError
		if errors.As(err, &ve) {
			// The fields keep what was typed; the rest of the row is the
			// stored user's.
			if u, err = store.Get(sess, id); err != nil {
				fail(w, r, v, err)
				return
			}
			// A morph keeps the row's elements, and focus with them.
			w.Header().Set("HX-Reswap", "outerMorph")
			templ.Handler(EditRow(base, u, e, ve, users.ParseQuery(v)), templ.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(w, r)
			return
		}
		if err != nil {
			fail(w, r, v, err)
			return
		}
		templ.Handler(Row(base, u, true)).ServeHTTP(w, r)
	})
	mux.HandleFunc("DELETE /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		u, err := store.Delete(session.From(r.Context()), userID(r))
		if err != nil {
			fail(w, r, v, err)
			return
		}
		table(w, r, v, "Deleted "+u.Name+".")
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
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
			return
		}
		var ids []int
		for _, s := range r.PostForm["id"] {
			if id, err := strconv.Atoi(s); err == nil {
				ids = append(ids, id)
			}
		}
		msg := NoneSelected
		if len(ids) > 0 {
			n, err := store.SetActive(session.From(r.Context()), ids, active)
			if err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			msg = BulkMessage(active, n)
		}
		table(w, r, r.PostForm, msg)
	})
	return mux
}

// userID returns the user ID in r's path, or 0, which no user has, when it
// is not a number.
func userID(r *http.Request) int {
	id, _ := strconv.Atoi(r.PathValue("id"))
	return id
}
