// Package hx serves the fire hose in htmx 4, with handlers written on the
// standard library and a small shared server-sent events writer.
package hx

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// New returns the fire hose served at base, over hose, which keeps each
// session's table:
//
//   - GET / renders the page, with the session's status and current table.
//   - GET /updates sends nothing when it opens; it then sends a message of
//     the whole table for each update the session's hose makes, the newest
//     one when updates come faster than the stream sends them, until the
//     request ends or the hose is closed.
//   - POST /start and POST /stop start and stop the session's updates.
//   - POST /rate sets the session's rate to the form field rate.
//
// An action carried out is answered 200 text/html, the status line's text
// alone, which the page swaps into the status line. A rate that is not one
// of the choices, or a form without exactly one, is answered 400, and
// anything asked of a closed hose 503.
func New(base string, hose *firehose.Hose) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		s, t, err := hose.Status(session.From(r.Context()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		render(w, r, Page(base, s, t))
	})
	mux.HandleFunc("GET /updates", func(w http.ResponseWriter, r *http.Request) {
		sub, err := hose.Subscribe(session.From(r.Context()))
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer sub.Close()
		stream, err := sse.NewWriter(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for {
			t, err := sub.Next(r.Context())
			if err != nil {
				return // the request has ended, or the hose has closed
			}
			var b strings.Builder
			if err := Table(t).Render(r.Context(), &b); err != nil {
				logStream(r, err)
				return
			}
			// An unnamed message is morphed into the table, the section
			// that opened the stream naming it as the target.
			if err := stream.Send(sse.Event{Data: b.String()}); err != nil {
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
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
			return
		}
		values := r.PostForm["rate"]
		if len(values) != 1 {
			http.Error(w, "bad form: want one rate", http.StatusBadRequest)
			return
		}
		rate, err := strconv.Atoi(values[0])
		if err != nil {
			http.Error(w, "bad rate: "+err.Error(), http.StatusBadRequest)
			return
		}
		sess := session.From(r.Context())
		status(w, r, hose, sess, hose.SetRate(sess, rate))
	})
	return mux
}

// status answers an action whose outcome is err. When the hose carried it
// out, the answer is the session's status line, which the page swaps into
// it. A rate not among the choices is answered 400, a closed hose 503 and
// anything else 500.
func status(w http.ResponseWriter, r *http.Request, hose *firehose.Hose, sess session.ID, err error) {
	if err == nil {
		var s firehose.Status
		if s, _, err = hose.Status(sess); err == nil {
			render(w, r, Status(s))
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
		log.Printf("firehose htmx %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("firehose htmx %s: stream: %v", r.URL.Path, err)
	}
}
