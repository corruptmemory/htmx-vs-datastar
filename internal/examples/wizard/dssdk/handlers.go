// Package dssdk serves the setup wizard in Datastar, with handlers written
// on the Datastar Go SDK.
package dssdk

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the wizard served at base, testing connections and creating
// workspaces on desk. The draft lives in the page's signals, which every
// request carries; desk keeps no draft for this column, only each
// session's tested connections and workspaces. Malformed signals are
// answered 400.
//
//   - GET / renders the page at step 1, its signals holding the defaults of
//     a new draft, so a reload starts over.
//   - POST /next leaves the signals' step, from 1 to 3. When a step up to it
//     fails, it shows that step and replaces its fields with their
//     messages, and, on step 3, empties #conn-result. When step 3 passes
//     untested, it answers text/html, step 3's fields cleared and
//     #conn-result asking for a test, which Datastar patches by their ids.
//     Otherwise it shows the next step and, leaving step 1 or 3, clears the
//     step's messages. Leaving step 2, whose controls offer only valid
//     values, it answers application/json, the next step alone, which
//     Datastar patches into the signals.
//   - POST /test tests the signals' host and port: after one to three
//     seconds it answers text/html, step 3's fields cleared and
//     #conn-result saying whether they were reached, which Datastar
//     patches by their ids. A host or port that is not well formed is
//     answered at once with step 3's fields and their messages, and
//     #conn-result emptied.
//   - POST /create creates the workspace. A step that fails is answered as
//     /next answers it; an untested connection shows step 3, clears its
//     fields and asks for a test. On success it answers text/html, #wizard
//     with the workspace's name and a link that starts over.
//
// A test or creation that cannot finish, because the request ended first or
// the desk is closed, is answered 503, as is a Next from step 3 on a closed
// desk.
func New(base string, desk *wizard.Desk) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		d, _ := desk.Draft(session.From(r.Context())) // the defaults: no draft is kept
		templ.Handler(ds.Page(base, ds.PageSignals(d))).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /next", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := datastar.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		if sig.Step < 1 || sig.Step >= wizard.Steps {
			http.Error(w, "bad step", http.StatusBadRequest)
			return
		}
		ve := wizard.Check(sig.Step+1, sig.Draft)
		if ve == nil && sig.Step == 2 {
			// Step 2 offers only valid values, so it has no messages to
			// clear for Back: the answer is the next step alone, one
			// application/json body that Datastar patches into the signals.
			b, err := json.Marshal(ds.StepSignals(3))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(b)
			return
		}
		if ve == nil && sig.Step == 3 {
			tested, err := desk.HasTested(session.From(r.Context()), sig.Host, sig.Port)
			if err != nil { // the desk is closed
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			if !tested {
				// The page shows step 3 already, so the answer patches no
				// step: one text/html body, step 3's fields cleared and the
				// request for a test, which Datastar morphs by their ids.
				templ.Handler(templ.Join(ds.Fields(3, nil), ds.ConnResult(ds.NotTested))).ServeHTTP(w, r)
				return
			}
		}
		sse := datastar.NewSSE(w, r)
		if ve != nil {
			logStream(r, showInvalid(sse, ve))
			return
		}
		// Clear stale messages for Back.
		err := sse.MarshalAndPatchSignals(ds.StepSignals(sig.Step + 1))
		if err == nil {
			err = sse.PatchElementTempl(ds.Fields(sig.Step, nil))
		}
		logStream(r, err)
	})
	mux.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := datastar.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		err := desk.Test(r.Context(), session.From(r.Context()), sig.Host, sig.Port)
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			sse := datastar.NewSSE(w, r)
			err := sse.PatchElementTempl(ds.Fields(3, ve), datastar.WithModeReplace())
			if err == nil {
				err = sse.PatchElementTempl(ds.ConnResult(""))
			}
			logStream(r, err)
		case errors.Is(err, wizard.ErrClosed) || r.Context().Err() != nil:
			if err == nil {
				err = r.Context().Err() // the test passed, but the request has ended
			}
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			msg := ds.Connected(sig.Host, sig.Port)
			if err != nil {
				msg = err.Error() // the desk's "Could not reach …"
			}
			// One text/html body, not a stream: Datastar morphs each
			// element into the one with its id.
			templ.Handler(templ.Join(ds.Fields(3, nil), ds.ConnResult(msg))).ServeHTTP(w, r)
		}
	})
	mux.HandleFunc("POST /create", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := datastar.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		ws, err := desk.Create(session.From(r.Context()), sig.Draft)
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			logStream(r, showInvalid(datastar.NewSSE(w, r), ve))
		case errors.Is(err, wizard.ErrNotTested):
			logStream(r, askForTest(datastar.NewSSE(w, r)))
		case err != nil || r.Context().Err() != nil:
			if err == nil {
				err = r.Context().Err() // created, but the request has ended
			}
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			templ.Handler(ds.Done(base, ws)).ServeHTTP(w, r)
		}
	})
	return mux
}

// showInvalid shows the step ve names, then replaces its fields with their
// messages, and, on step 3, empties #conn-result, which an earlier test
// may have filled. The fields are replaced, not morphed: a morph leaves an
// unchanged data-init alone, so a second failure on the same field would
// not focus it. It returns the first error of the stream.
func showInvalid(sse *datastar.ServerSentEventGenerator, ve *wizard.ValidationError) error {
	if err := sse.MarshalAndPatchSignals(ds.StepSignals(ve.Step)); err != nil {
		return err
	}
	if err := sse.PatchElementTempl(ds.Fields(ve.Step, ve), datastar.WithModeReplace()); err != nil || ve.Step != 3 {
		return err
	}
	return sse.PatchElementTempl(ds.ConnResult(""))
}

// askForTest shows step 3, clears its fields and asks for a connection test
// in #conn-result. It returns the first error of the stream.
func askForTest(sse *datastar.ServerSentEventGenerator) error {
	if err := sse.MarshalAndPatchSignals(ds.StepSignals(3)); err != nil {
		return err
	}
	if err := sse.PatchElementTempl(ds.Fields(3, nil)); err != nil {
		return err
	}
	return sse.PatchElementTempl(ds.ConnResult(ds.NotTested))
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("wizard ds-sdk %s: stream: %v", r.URL.Path, err)
	}
}
