// Package dsraw serves the fire hose in Datastar, with handlers written on
// the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the fire hose served at base, over hose, which keeps each
// session's table:
//
//   - GET / renders the page, with the session's status and current table.
//   - GET /updates sends nothing when it opens; it then sends a patch of
//     the whole table for each update the session's hose makes, the newest
//     one when updates come faster than the stream sends them, until the
//     request ends or the hose is closed.
//   - POST /start and POST /stop start and stop the session's updates.
//   - POST /rate reads the signal rate and sets the session's rate to it.
//
// An action carried out is answered 200 text/html, the status line's text
// alone, with the headers datastar-selector and datastar-mode, which have
// Datastar put it inside #status. A rate that is not one of the choices,
// or malformed signals, is answered 400, and anything asked of a closed
// hose 503.
func New(base string, hose *firehose.Hose) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		s, t, err := hose.Status(session.From(r.Context()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		render(w, r, ds.Page(base, s, t))
	})
	mux.HandleFunc("GET /updates", func(w http.ResponseWriter, r *http.Request) {
		sub, err := hose.Subscribe(session.From(r.Context()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer sub.Close()
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for {
			t, err := sub.Next(r.Context())
			if err != nil {
				return // the request has ended, or the hose has closed
			}
			html, err := dsraw.RenderString(r.Context(), ds.Table(t))
			if err != nil {
				logStream(r, err)
				return
			}
			// Patches the element with the id hose, morphing it.
			if err := stream.PatchElements(html, dsraw.Patch{}); err != nil {
				logStream(r, err)
				return
			}
		}
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		status(w, r, hose, sess, hose.Start(sess))
	})
	mux.HandleFunc("POST /stop", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		status(w, r, hose, sess, hose.Stop(sess))
	})
	mux.HandleFunc("POST /rate", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Rate
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		if sig.Rate == nil {
			http.Error(w, "bad signals: no rate", http.StatusBadRequest)
			return
		}
		sess := session.From(r.Context())
		status(w, r, hose, sess, hose.SetRate(sess, *sig.Rate))
	})
	return mux
}

// status answers an action whose outcome is err. When the hose carried it
// out, the answer is the session's status line, which Datastar puts inside
// #status, as the headers say. A rate not among the choices is answered
// 400, a closed hose 503 and anything else 500.
func status(w http.ResponseWriter, r *http.Request, hose *firehose.Hose, sess session.ID, err error) {
	if err == nil {
		var s firehose.Status
		if s, _, err = hose.Status(sess); err == nil {
			w.Header().Set("datastar-selector", "#status")
			w.Header().Set("datastar-mode", "inner")
			render(w, r, ds.Status(s))
			return
		}
	}
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, firehose.ErrRate):
		code = http.StatusBadRequest
	case errors.Is(err, firehose.ErrClosed):
		code = http.StatusServiceUnavailable
	}
	http.Error(w, err.Error(), code)
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("firehose ds-raw %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("firehose ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
