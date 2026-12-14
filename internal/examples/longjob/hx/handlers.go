// Package hx serves the long job in htmx 4, with handlers written on the
// standard library and a small shared server-sent events writer.
package hx

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// New returns the long job served at base, running jobs on runner, one for
// each session. Every route but /watch takes a mode in its query, "stream"
// (the default) or "poll", which decides how the panel of a running job
// keeps itself current; any other mode is answered 400.
//
//   - GET / renders the page.
//   - POST /start starts a job that fails at the step in the form's fail_at,
//     0 for none, and answers with the panel of the running job. If a job
//     is already running, it answers with that job's panel and a message
//     saying so.
//   - GET /progress answers with the panel.
//   - POST /cancel cancels the running job and answers with the panel.
//   - GET /watch sends the stream-mode panel, then sends it again on every
//     change of a running job, and ends once the job has finished or
//     runner is closed.
func New(base string, runner *jobs.Runner) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		mode, ok := modeOf(w, r)
		if !ok {
			return
		}
		job, has := runner.Current(session.From(r.Context()))
		templ.Handler(Page(base, mode, job, has)).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		mode, ok := modeOf(w, r)
		if !ok {
			return
		}
		failAt, err := strconv.Atoi(r.PostFormValue("fail_at"))
		if err != nil {
			http.Error(w, "bad fail_at: "+err.Error(), http.StatusBadRequest)
			return
		}
		job, err := runner.Start(session.From(r.Context()), jobs.Spec{Steps: jobs.DefaultSteps, FailAt: failAt})
		msg := ""
		switch {
		case errors.Is(err, jobs.ErrBusy):
			msg = "A job is already running."
		case errors.Is(err, jobs.ErrClosed):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		case err != nil:
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		templ.Handler(Panel(base, mode, job, true, msg)).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /progress", func(w http.ResponseWriter, r *http.Request) {
		mode, ok := modeOf(w, r)
		if !ok {
			return
		}
		job, has := runner.Current(session.From(r.Context()))
		templ.Handler(Panel(base, mode, job, has, "")).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /cancel", func(w http.ResponseWriter, r *http.Request) {
		mode, ok := modeOf(w, r)
		if !ok {
			return
		}
		// Without a job there is nothing to cancel: the panel says so.
		job, err := runner.Cancel(session.From(r.Context()))
		if errors.Is(err, jobs.ErrClosed) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		templ.Handler(Panel(base, mode, job, err == nil, "")).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		// Subscribe before reading the job, so no change falls between.
		updates, stop := runner.Updates(sess)
		defer stop()
		job, has := runner.Current(sess)
		stream, err := sse.NewWriter(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		send := func(job jobs.Job, has bool) error {
			var html strings.Builder
			if err := Panel(base, "stream", job, has, "").Render(r.Context(), &html); err != nil {
				return err
			}
			// An unnamed message is swapped into the connecting element's
			// hx-target, #job, with its hx-swap, outerMorph.
			return stream.Send(sse.Event{Data: html.String()})
		}
		if err := send(job, has); err != nil {
			logStream(r, err)
			return
		}
		for has && !job.Finished() {
			select {
			case <-r.Context().Done():
				return
			case j, ok := <-updates:
				if !ok {
					return
				}
				job = j
				if err := send(job, true); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	return mux
}

// modeOf returns the mode in r's query, "stream" when it has none. It
// answers 400 and reports false when the mode is neither "stream" nor
// "poll".
func modeOf(w http.ResponseWriter, r *http.Request) (string, bool) {
	switch mode := r.URL.Query().Get("mode"); mode {
	case "", "stream":
		return "stream", true
	case "poll":
		return "poll", true
	default:
		http.Error(w, "bad mode: "+strconv.Quote(mode)+", want stream or poll", http.StatusBadRequest)
		return "", false
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("longjob htmx %s: stream: %v", r.URL.Path, err)
	}
}
