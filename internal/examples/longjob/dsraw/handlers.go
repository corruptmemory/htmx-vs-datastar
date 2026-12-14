// Package dsraw serves the long job in Datastar, with handlers written on
// the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the long job served at base, running jobs on runner, one for
// each session:
//
//   - GET / renders the page.
//   - POST /start starts a job that fails at the step in the failAt signal,
//     0 for none, and answers text/html, which Datastar patches by its id:
//     the panel of the running job, whose progress element opens GET
//     /watch. If a job is already running, it answers that job's panel with
//     a message saying so.
//   - POST /cancel cancels the running job and answers 204; GET /watch
//     shows the result.
//   - GET /watch patches the panel, then patches it again on every change
//     of a running job, and ends once the job has finished or runner is
//     closed.
func New(base string, runner *jobs.Runner) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		job, has := runner.Current(session.From(r.Context()))
		templ.Handler(ds.Page(base, job, has)).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		var signals struct {
			FailAt int `json:"failAt"`
		}
		if err := dsraw.ReadSignals(r, &signals); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		job, err := runner.Start(session.From(r.Context()), jobs.Spec{Steps: jobs.DefaultSteps, FailAt: signals.FailAt})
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
		// The answer is one text/html body, not a stream: Datastar morphs it
		// into the element with the panel's id.
		templ.Handler(ds.Panel(base, job, true, msg)).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /cancel", func(w http.ResponseWriter, r *http.Request) {
		// Without a job there is nothing to cancel, and the answer is the same.
		if _, err := runner.Cancel(session.From(r.Context())); errors.Is(err, jobs.ErrClosed) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		// Subscribe before reading the job, so no change falls between.
		updates, stop := runner.Updates(sess)
		defer stop()
		job, has := runner.Current(sess)
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(job jobs.Job, has bool) error {
			html, err := dsraw.RenderString(r.Context(), ds.Panel(base, job, has, ""))
			if err != nil {
				return err
			}
			return stream.PatchElements(html, dsraw.Patch{})
		}
		if err := patch(job, has); err != nil {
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
				if err := patch(job, true); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	return mux
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("longjob ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
