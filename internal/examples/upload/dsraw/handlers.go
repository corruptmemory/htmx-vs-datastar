// Package dsraw serves the upload example in Datastar, with handlers written
// on the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the upload example served at base, processing files as jobs
// on runner, one for each session, and making sample files from seed:
//
//   - GET / renders the page.
//   - GET /sample.csv?rows=N answers a CSV of N made-up customers, N one of
//     [uploads.SampleSizes], as a download; any other N is answered 400.
//   - POST /upload reads the multipart form's file, at most
//     [uploads.MaxBytes] of body, and checks it. It answers text/html. A
//     file that cannot be processed, no file, or a job already running is
//     answered with a message saying so, alone, with datastar-selector and
//     datastar-mode headers that have Datastar put it inside #upload-msg,
//     and starts nothing. Otherwise it starts a job that reports the file's
//     bad rows, and answers with the panel of the running job, whose
//     progress element opens GET /watch, and #upload-msg emptied, which
//     Datastar patches as elements, each by its id. A body that is not a
//     multipart form is answered 400.
//   - POST /cancel cancels the running job and answers 204; GET /watch
//     shows the result.
//   - GET /watch patches the panel, then patches it again on every change
//     of a running job, and ends once the job has finished or runner is
//     closed. The patch of the finished job also empties #upload-msg.
func New(base string, runner *jobs.Runner, seed uint64) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		job, has := runner.Current(session.From(r.Context()))
		templ.Handler(ds.Page(base, job, has)).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /sample.csv", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.URL.Query().Get("rows"))
		if err != nil || !slices.Contains(uploads.SampleSizes, n) {
			http.Error(w, fmt.Sprintf("rows must be one of %v", uploads.SampleSizes), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="customers-%d.csv"`, n))
		w.Write(uploads.Generate(seed, n))
	})
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, uploads.MaxBytes)
		name, res, err := read(r)
		var job jobs.Job
		if err == nil {
			job, err = runner.Start(session.From(r.Context()), res.Spec(name))
		}
		// The answer is one text/html body, not a stream. A refusal is its
		// message alone, which the headers have Datastar put inside
		// #upload-msg; Datastar morphs each element of any other answer
		// into the element with the same id.
		switch msg := problem(err); {
		case msg != "":
			w.Header().Set("datastar-selector", "#upload-msg")
			w.Header().Set("datastar-mode", "inner")
			templ.Handler(ds.Problem(msg)).ServeHTTP(w, r)
		case errors.Is(err, jobs.ErrClosed):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case err != nil:
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			templ.Handler(ds.Accepted(base, job)).ServeHTTP(w, r)
		}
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
		if err := patch(r, stream, ds.Update(base, job, has)); err != nil {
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
				if err := patch(r, stream, ds.Update(base, job, true)); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	return mux
}

// patch renders c for r and sends it on stream as an elements patch in the
// default mode, which morphs each of c's elements into the element with the
// same id.
func patch(r *http.Request, stream *dsraw.Stream, c templ.Component) error {
	html, err := dsraw.RenderString(r.Context(), c)
	if err != nil {
		return err
	}
	return stream.PatchElements(html, dsraw.Patch{})
}

// read reads the file in r's multipart form and checks it, returning the
// file's name and what [uploads.Parse] found.
func read(r *http.Request) (string, uploads.Result, error) {
	f, fh, err := r.FormFile("file")
	if err != nil {
		return "", uploads.Result{}, err
	}
	defer f.Close()
	res, err := uploads.Parse(f)
	return fh.Filename, res, err
}

// problem returns the message for err when it is a problem the person
// uploading can fix, and "" otherwise, nil included.
func problem(err error) string {
	var tooBig *http.MaxBytesError
	var bad *uploads.FileError
	switch {
	case errors.Is(err, http.ErrMissingFile):
		return "Choose a file to upload."
	case errors.As(err, &tooBig):
		return "The file is over 5 MiB."
	case errors.As(err, &bad):
		return bad.Message
	case errors.Is(err, jobs.ErrBusy):
		return "A job is already running."
	}
	return ""
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("upload ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
