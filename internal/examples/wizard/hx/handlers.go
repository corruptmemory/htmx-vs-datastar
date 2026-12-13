// Package hx serves the setup wizard in htmx 4, with handlers written on
// the standard library.
package hx

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// New returns the wizard served at base, keeping each session's draft, its
// tested connections and its workspaces on desk.
//
//   - GET / renders the page at the draft's step, its fields holding the
//     draft, so a reload keeps both.
//   - POST /step/{n}, n from 1 to 4, merges the form's fields of step n into
//     the draft and saves it at the step the answer shows. When a step up to
//     n fails, the answer is 422 with that step and its messages; when step
//     3 passes untested, 422 with step 3 asking for a test. Otherwise steps
//     1 to 3 answer 200 with the next step, and step 4 creates the
//     workspace and answers 200 with its name and a link that starts over.
//   - POST /back keeps in the draft, unchecked, the fields of the step being
//     left, when the form holds that step, then answers with the step
//     before, from the draft, and saves the draft there.
//   - POST /test tests the form's host and port: after one to three seconds
//     the answer says whether they were reached, with step 3's fields,
//     holding the draft, out of band. A host or port that is not well formed
//     is answered at once, 422, with no result and step 3's fields and their
//     messages out of band.
//
// A step whose number is not from 1 to 4 is answered 404. A test or
// creation that cannot finish, because the request ended first or the desk
// is closed, is answered 503.
func New(base string, desk *wizard.Desk) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		d, n := desk.Draft(session.From(r.Context()))
		templ.Handler(Page(base, n, d)).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /step/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || n < 1 || n > wizard.Steps {
			http.NotFound(w, r)
			return
		}
		sess := session.From(r.Context())
		d, _ := desk.Draft(sess)
		merge(&d, n, r)
		var ws wizard.Workspace
		if n == wizard.Steps {
			ws, err = desk.Create(sess, d)
		} else if ve := wizard.Check(n+1, d); ve != nil {
			err = ve
		} else if n == 3 && !desk.Tested(sess, d.Host, d.Port) {
			err = wizard.ErrNotTested
		}
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			desk.SaveDraft(sess, ve.Step, d)
			render(w, r, http.StatusUnprocessableEntity, Wizard(base, ve.Step, d, ve, ""))
		case errors.Is(err, wizard.ErrNotTested):
			desk.SaveDraft(sess, 3, d)
			render(w, r, http.StatusUnprocessableEntity, Wizard(base, 3, d, nil, notTested))
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case n == wizard.Steps:
			render(w, r, http.StatusOK, Done(base, ws))
		default:
			desk.SaveDraft(sess, n+1, d)
			render(w, r, http.StatusOK, Wizard(base, n+1, d, nil, ""))
		}
	})
	mux.HandleFunc("POST /back", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		d, n := desk.Draft(sess)
		if n < wizard.Steps && r.ParseForm() == nil && r.PostForm.Has(firstFields[n]) {
			merge(&d, n, r) // what was typed on the step left, checked at its Next
		}
		n = max(n-1, 1)
		desk.SaveDraft(sess, n, d)
		render(w, r, http.StatusOK, Wizard(base, n, d, nil, ""))
	})
	mux.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		sess := session.From(r.Context())
		host, port := r.FormValue("host"), r.FormValue("port")
		err := desk.Test(r.Context(), sess, host, port)
		// The fields go back holding the draft, as the page's fields do, so
		// the morph leaves alone what was typed while the test ran: it keeps
		// a field's value while its value attribute is unchanged.
		d, _ := desk.Draft(sess)
		var ve *wizard.ValidationError
		switch {
		case errors.As(err, &ve):
			render(w, r, http.StatusUnprocessableEntity, TestAnswer("", d, ve))
		case err != nil && (errors.Is(err, wizard.ErrClosed) || r.Context().Err() != nil):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case err != nil:
			render(w, r, http.StatusOK, TestAnswer(err.Error(), d, nil)) // the desk's "Could not reach …"
		default:
			msg := fmt.Sprintf("Connected to %s:%s.", strings.TrimSpace(host), strings.TrimSpace(port))
			render(w, r, http.StatusOK, TestAnswer(msg, d, nil))
		}
	})
	return mux
}

// firstFields names the first field of steps 1 to 3, by which a form shows
// which step it holds.
var firstFields = [wizard.Steps]string{1: "workspace", 2: "timeZone", 3: "host"}

// merge sets the fields of step n in d from r's form. An unticked box is
// not sent, so the digest is on only when its box is.
func merge(d *wizard.Draft, n int, r *http.Request) {
	switch n {
	case 1:
		d.Workspace, d.Email = r.FormValue("workspace"), r.FormValue("email")
	case 2:
		d.TimeZone, d.Theme, d.Digest = r.FormValue("timeZone"), r.FormValue("theme"), r.FormValue("digest") == "on"
	case 3:
		d.Host, d.Port = r.FormValue("host"), r.FormValue("port")
	}
}

// render writes c with status.
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	templ.Handler(c, templ.WithStatus(status)).ServeHTTP(w, r)
}
