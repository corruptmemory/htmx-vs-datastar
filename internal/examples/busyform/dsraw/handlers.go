// Package dsraw serves the slow-save form in Datastar, with handlers written
// on the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"context"
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the form served at base, saving to desk, one list of
// customers for each session.
//
//   - GET / renders the page: the empty form, the status line and the
//     session's customers.
//   - POST /save saves the signals, which are answered 400 when malformed,
//     after the desk's delay of one to three seconds. A draft that fails
//     validation replaces #customer-form with the form and each field's
//     message, then empties #form-msg. A saved customer patches the cleared
//     form, then a message in #form-msg, then #saved, then signals that
//     empty the fields. A save that cannot finish, because the request ended
//     first or the desk is closed, stores nothing and is answered 503.
func New(base string, desk *customers.Desk) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		templ.Handler(ds.Page(base, desk.List(session.From(r.Context())))).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /save", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		ctx, sess := r.Context(), session.From(r.Context())
		c, err := desk.Save(ctx, sess, sig.Draft())
		var ve *customers.ValidationError
		if err != nil && !errors.As(err, &ve) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if ve != nil {
			// The form with errors is replaced, not morphed: a morph leaves
			// an unchanged data-init alone, so a second failure on the same
			// field would not focus it.
			if patchElement(ctx, stream, ds.Form(base, ve), dsraw.Patch{Mode: "replace"}) == nil {
				patchElement(ctx, stream, ds.Status(""), dsraw.Patch{})
			}
			return
		}
		if patchElement(ctx, stream, ds.Form(base, nil), dsraw.Patch{}) != nil ||
			patchElement(ctx, stream, ds.Status(ds.SavedMessage(c)), dsraw.Patch{}) != nil ||
			patchElement(ctx, stream, ds.Saved(desk.List(sess)), dsraw.Patch{}) != nil {
			return
		}
		stream.PatchSignals(ds.Signals{})
	})
	return mux
}

// patchElement renders c with ctx and patches the element with its id as p
// says.
func patchElement(ctx context.Context, stream *dsraw.Stream, c templ.Component, p dsraw.Patch) error {
	html, err := dsraw.RenderString(ctx, c)
	if err != nil {
		return err
	}
	return stream.PatchElements(html, p)
}
