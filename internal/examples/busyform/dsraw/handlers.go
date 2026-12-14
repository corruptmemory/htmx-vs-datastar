// Package dsraw serves the slow-save form in Datastar, with handlers written
// on the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"context"
	"errors"
	"log"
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
//     form, a message in #form-msg and #saved, in one event that morphs
//     each by its id, then signals that empty the fields. A save that cannot
//     finish, because the request ended first or the desk is closed, stores
//     nothing and is answered 503.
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
			err := patchElement(ctx, stream, ds.Form(base, ve), dsraw.Patch{Mode: "replace"})
			if err == nil {
				err = patchElement(ctx, stream, ds.Status(""), dsraw.Patch{})
			}
			logStream(r, err)
			return
		}
		saved := templ.Join(ds.Form(base, nil), ds.Status(ds.SavedMessage(c)), ds.Saved(desk.List(sess)))
		err = patchElement(ctx, stream, saved, dsraw.Patch{})
		if err == nil {
			err = stream.PatchSignals(ds.Signals{})
		}
		logStream(r, err)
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

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("busyform ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
