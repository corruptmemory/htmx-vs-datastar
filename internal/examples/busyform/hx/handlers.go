// Package hx serves the slow-save form in htmx 4, with handlers written on
// the standard library.
package hx

import (
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the form served at base, saving to desk, one list of
// customers for each session.
//
//   - GET / renders the page: the empty form, the status line and the
//     session's customers.
//   - POST /save saves the form fields name, email, plan and seats, after
//     the desk's delay of one to three seconds. A draft that fails
//     validation is answered 422 with the form, holding the fields as sent
//     and each field's message, and #form-msg emptied out of band. A saved
//     customer is answered with the cleared form, and a message in
//     #form-msg and #saved out of band. A save that cannot finish, because
//     the request ended first or the desk is closed, stores nothing and is
//     answered 503.
func New(base string, desk *customers.Desk) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		templ.Handler(Page(base, desk.List(session.From(r.Context())))).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /save", func(w http.ResponseWriter, r *http.Request) {
		d := customers.Draft{
			Name:  r.FormValue("name"),
			Email: r.FormValue("email"),
			Plan:  r.FormValue("plan"),
			Seats: r.FormValue("seats"),
		}
		sess := session.From(r.Context())
		c, err := desk.Save(r.Context(), sess, d)
		var ve *customers.ValidationError
		switch {
		case errors.As(err, &ve):
			templ.Handler(Failed(base, d, ve), templ.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(w, r)
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			templ.Handler(Success(base, c, desk.List(sess))).ServeHTTP(w, r)
		}
	})
	return mux
}
