// Package dsraw serves the setup wizard in Datastar, with handlers written
// on the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"context"
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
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
//     messages. When step 3 passes untested, it asks for a test. Otherwise
//     it shows the next step and, leaving step 1 or 3, clears the step's
//     messages; step 2's controls offer only valid values.
//   - POST /test tests the signals' host and port: after one to three
//     seconds #conn-result says whether they were reached, and step 3's
//     fields are cleared. A host or port that is not well formed is
//     answered at once with step 3's fields and their messages, and
//     #conn-result emptied.
//   - POST /create creates the workspace, answering a step that fails or an
//     untested connection as /next does, and on success patches #wizard
//     with the workspace's name and a link that starts over.
//
// A test or creation that cannot finish, because the request ended first or
// the desk is closed, is answered 503.
func New(base string, desk *wizard.Desk) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		d, _ := desk.Draft(session.From(r.Context())) // the defaults: no draft is kept
		templ.Handler(ds.Page(base, ds.PageSignals(d))).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /next", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		if sig.Step < 1 || sig.Step >= wizard.Steps {
			http.Error(w, "bad step", http.StatusBadRequest)
			return
		}
		s := stream(w, r)
		if s == nil {
			return
		}
		ctx := r.Context()
		if ve := wizard.Check(sig.Step+1, sig.Draft); ve != nil {
			showInvalid(ctx, s, ve)
			return
		}
		if sig.Step == 3 && !desk.Tested(session.From(ctx), sig.Host, sig.Port) {
			askForTest(ctx, s)
			return
		}
		// Clear stale messages for Back; step 2 offers only valid values, so has none.
		if s.PatchSignals(ds.StepSignals(sig.Step+1)) == nil && sig.Step != 2 {
			patchElement(ctx, s, ds.Fields(sig.Step, nil), dsraw.Patch{})
		}
	})
	mux.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		err := desk.Test(ctx, session.From(ctx), sig.Host, sig.Port)
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			if s := stream(w, r); s != nil && patchElement(ctx, s, ds.Fields(3, ve), dsraw.Patch{Mode: "replace"}) == nil {
				patchElement(ctx, s, ds.ConnResult(""), dsraw.Patch{})
			}
		case err != nil && (errors.Is(err, wizard.ErrClosed) || ctx.Err() != nil):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			msg := ds.Connected(sig.Host, sig.Port)
			if err != nil {
				msg = err.Error() // the desk's "Could not reach …"
			}
			if s := stream(w, r); s != nil && patchElement(ctx, s, ds.Fields(3, nil), dsraw.Patch{}) == nil {
				patchElement(ctx, s, ds.ConnResult(msg), dsraw.Patch{})
			}
		}
	})
	mux.HandleFunc("POST /create", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		ws, err := desk.Create(session.From(ctx), sig.Draft)
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			if s := stream(w, r); s != nil {
				showInvalid(ctx, s, ve)
			}
		case errors.Is(err, wizard.ErrNotTested):
			if s := stream(w, r); s != nil {
				askForTest(ctx, s)
			}
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			if s := stream(w, r); s != nil {
				patchElement(ctx, s, ds.Done(base, ws), dsraw.Patch{})
			}
		}
	})
	return mux
}

// showInvalid shows the step ve names, then replaces its fields with their
// messages. They are replaced, not morphed: a morph leaves an unchanged
// data-init alone, so a second failure on the same field would not focus
// it.
func showInvalid(ctx context.Context, s *dsraw.Stream, ve *wizard.ValidationError) {
	if s.PatchSignals(ds.StepSignals(ve.Step)) == nil {
		patchElement(ctx, s, ds.Fields(ve.Step, ve), dsraw.Patch{Mode: "replace"})
	}
}

// askForTest shows step 3, clears its fields and asks for a connection test
// in #conn-result.
func askForTest(ctx context.Context, s *dsraw.Stream) {
	if s.PatchSignals(ds.StepSignals(3)) == nil &&
		patchElement(ctx, s, ds.Fields(3, nil), dsraw.Patch{}) == nil {
		patchElement(ctx, s, ds.ConnResult(ds.NotTested), dsraw.Patch{})
	}
}

// stream starts an event stream on w, or answers 500 and returns nil when
// none can start.
func stream(w http.ResponseWriter, r *http.Request) *dsraw.Stream {
	s, err := dsraw.NewStream(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil
	}
	return s
}

// patchElement renders c with ctx and patches the element with its id as p
// says.
func patchElement(ctx context.Context, s *dsraw.Stream, c templ.Component, p dsraw.Patch) error {
	html, err := dsraw.RenderString(ctx, c)
	if err != nil {
		return err
	}
	return s.PatchElements(html, p)
}
