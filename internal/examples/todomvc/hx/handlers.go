// Package hx serves TodoMVC in htmx 4, with handlers written on the
// standard library.
package hx

import (
	"errors"
	"html"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns TodoMVC served at base, over store, which keeps each
// session's list:
//
//   - GET / renders the page, every todo shown.
//   - GET /todos answers the items under the page's route, with the footer,
//     its link for the route selected, out of band.
//   - POST /todos adds a todo with the form field title.
//   - POST /todos/{id}/completed and POST /todos/all/completed set todo id,
//     or every todo, completed or not, as the query parameter completed
//     says: true or false.
//   - POST /todos/{id}/title gives todo id the form field title; a title
//     left empty deletes the todo.
//   - DELETE /todos/{id} deletes todo id, and DELETE /todos/completed every
//     completed todo.
//
// The page's route is the fragment of the URL in htmx's HX-Current-URL
// header. The answer to each action is the content for the request's own
// target, then what [Changed] carries out of band: an add's the new item, a
// todo's its item, or nothing when the route no longer shows it or it has
// gone, and the others' every item the route shows. An add carried out also empties
// the error line; an add of an empty title is answered 204 with no body,
// and one to a full list 409 with the reason. An id not in the list is
// answered 404, with the answer for a todo that has gone. Malformed input
// is answered 400, and anything asked of a closed store 503.
func New(base string, store *todos.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		list, err := store.List(session.From(r.Context()))
		if err != nil {
			fail(w, err)
			return
		}
		render(w, r, http.StatusOK, Page(base, list))
	})
	mux.HandleFunc("GET /todos", func(w http.ResponseWriter, r *http.Request) {
		list, err := store.List(session.From(r.Context()))
		if err != nil {
			fail(w, err)
			return
		}
		f := route(r)
		render(w, r, http.StatusOK, templ.Join(Items(base, list, f), Footer(base, list, f, true)))
	})
	mux.HandleFunc("POST /todos", func(w http.ResponseWriter, r *http.Request) {
		title, ok := formTitle(w, r)
		if !ok {
			return
		}
		sess := session.From(r.Context())
		td, err := store.Add(sess, title)
		switch {
		case errors.Is(err, todos.ErrEmpty):
			w.WriteHeader(http.StatusNoContent)
			return
		case errors.Is(err, todos.ErrFull):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusConflict)
			write(w, r, html.EscapeString("The list is full: "+strconv.Itoa(todos.MaxTodos)+" todos."))
			return
		case err != nil:
			fail(w, err)
			return
		}
		list, err := store.List(sess)
		if err != nil {
			fail(w, err)
			return
		}
		// The first todo shows the main section, sent whole.
		f, whole := route(r), len(list) == 1
		var item templ.Component = templ.NopComponent
		if !whole && f.Shows(td) {
			item = Item(base, td)
		}
		render(w, r, http.StatusOK, templ.Join(item, Changed(base, list, f, whole), ErrorCleared()))
	})
	mux.HandleFunc("POST /todos/all/completed", func(w http.ResponseWriter, r *http.Request) {
		if completed, ok := wanted(w, r); ok {
			sess := session.From(r.Context())
			changed(w, r, base, store, sess, store.SetAllCompleted(sess, completed))
		}
	})
	mux.HandleFunc("POST /todos/{id}/completed", func(w http.ResponseWriter, r *http.Request) {
		id, ok := todoID(w, r)
		if !ok {
			return
		}
		if completed, ok := wanted(w, r); ok {
			sess := session.From(r.Context())
			changedTodo(w, r, base, store, sess, id, store.SetCompleted(sess, id, completed))
		}
	})
	mux.HandleFunc("POST /todos/{id}/title", func(w http.ResponseWriter, r *http.Request) {
		id, ok := todoID(w, r)
		if !ok {
			return
		}
		title, ok := formTitle(w, r)
		if !ok {
			return
		}
		sess := session.From(r.Context())
		_, err := store.Rename(sess, id, title)
		changedTodo(w, r, base, store, sess, id, err)
	})
	mux.HandleFunc("DELETE /todos/completed", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		changed(w, r, base, store, sess, store.ClearCompleted(sess))
	})
	mux.HandleFunc("DELETE /todos/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := todoID(w, r); ok {
			sess := session.From(r.Context())
			changedTodo(w, r, base, store, sess, id, store.Delete(sess, id))
		}
	})
	return mux
}

// changed answers an action on the whole list whose outcome is err: every
// item the page's route shows, for the list, then what [Changed] carries.
// When the list is left empty the main section is sent whole, hidden.
func changed(w http.ResponseWriter, r *http.Request, base string, store *todos.Store, sess session.ID, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	list, err := store.List(sess)
	if err != nil {
		fail(w, err)
		return
	}
	f, whole := route(r), len(list) == 0
	var items templ.Component = templ.NopComponent
	if !whole {
		items = Items(base, list, f)
	}
	render(w, r, http.StatusOK, templ.Join(items, Changed(base, list, f, whole)))
}

// changedTodo answers an action on todo id whose outcome is err: the todo's
// item, for the item, or nothing when the page's route no longer shows it
// or it has gone, then what [Changed] carries. An id not in the list is
// answered 404, as a todo that has gone. When the list is left empty the
// main section is sent whole, hidden.
func changedTodo(w http.ResponseWriter, r *http.Request, base string, store *todos.Store, sess session.ID, id int, err error) {
	status := http.StatusOK
	if errors.Is(err, todos.ErrNotFound) {
		status = http.StatusNotFound
	} else if err != nil {
		fail(w, err)
		return
	}
	list, err := store.List(sess)
	if err != nil {
		fail(w, err)
		return
	}
	f, whole := route(r), len(list) == 0
	var item templ.Component = templ.NopComponent
	for _, td := range list {
		if td.ID == id && f.Shows(td) {
			item = Item(base, td)
		}
	}
	render(w, r, status, templ.Join(item, Changed(base, list, f, whole)))
}

// route returns the page's route, the fragment of the URL in r's
// HX-Current-URL header: [All] when there is none or the app does not
// route it.
func route(r *http.Request) Filter {
	u, err := url.Parse(r.Header.Get("HX-Current-URL"))
	if err != nil || u.Fragment == "" {
		return All
	}
	return ParseFilter("#" + u.Fragment)
}

// formTitle returns r's form field title, empty when there is none. When
// the form cannot be read or holds the field more than once, it answers
// 400 and returns false.
func formTitle(w http.ResponseWriter, r *http.Request) (string, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
		return "", false
	}
	if len(r.PostForm["title"]) > 1 {
		http.Error(w, "bad form: one title at most", http.StatusBadRequest)
		return "", false
	}
	return r.PostForm.Get("title"), true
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

// fail answers err, an error from the store: 503 for a closed store and
// 500 for anything else.
func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, todos.ErrClosed) {
		status = http.StatusServiceUnavailable
	}
	http.Error(w, err.Error(), status)
}

// render answers r with status and c as HTML. A failed write is logged,
// unless the client has gone.
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("todomvc htmx %s: %v", r.URL.Path, err)
	}
}

// write writes s, the body of r's answer. A failed write is logged, unless
// the client has gone.
func write(w http.ResponseWriter, r *http.Request, s string) {
	if _, err := w.Write([]byte(s)); err != nil && r.Context().Err() == nil {
		log.Printf("todomvc htmx %s: %v", r.URL.Path, err)
	}
}
