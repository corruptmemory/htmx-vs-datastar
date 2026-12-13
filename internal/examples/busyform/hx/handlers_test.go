package hx

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	base = "/x/busyform/htmx"
	sess = session.ID("0123456789abcdef0123456789abcdef")
)

// fields are the form's fields, in order.
var fields = []string{"name", "email", "plan", "seats"}

// valid is a draft that saves.
var valid = url.Values{"name": {"Mara Quill"}, "email": {"mara@example.com"}, "plan": {"team"}, "seats": {"12"}}

func TestHXBusyMarkup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		serve(h, request(t.Context(), "POST", "/save", valid))
		rec := serve(h, request(t.Context(), "GET", "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		body := html.UnescapeString(rec.Body.String())
		for _, s := range []string{
			`<form id="customer-form" class="busy-form" novalidate hx-post="` + base + `/save" hx-target="this" hx-swap="outerHTML" hx-indicator="find button" hx-disable="find button">`,
			`<input id="name" name="name" required value="">`,
			`<input id="email" name="email" type="email" required value="">`,
			`<select id="plan" name="plan" required><option value="">Choose a plan</option> <option value="starter">starter</option>`,
			`<input id="seats" name="seats" inputmode="numeric" required value="">`,
			`<button class="button"><span class="idle">Save</span><span class="busy">Saving…</span></button>`,
			`.busy-form .htmx-request .busy`,
			`<p id="name-error" class="busy-error"></p>`,
			`</button></form><p id="form-msg" role="status"></p><h2>`,
			`<ul id="saved" class="busy-saved"><li>Mara Quill (mara@example.com), team, 12 seats</li></ul>`,
		} {
			if !strings.Contains(body, s) {
				t.Errorf("page lacks %s", s)
			}
		}
		for _, s := range []string{"aria-invalid", "autofocus"} {
			if strings.Contains(body, s) {
				t.Errorf("page has %s", s)
			}
		}
	})
}

func TestHXSaveInvalid422(t *testing.T) {
	tests := []struct {
		name    string
		first   url.Values        // fields saved before, or nil
		form    url.Values        // fields of the failing save
		msgs    map[string]string // the message of each invalid field
		focused string            // the field marked autofocus
	}{
		{
			name: "every field",
			form: url.Values{"name": {""}, "email": {"x"}, "plan": {""}, "seats": {"0"}},
			msgs: map[string]string{
				"name":  "Enter a name.",
				"email": "Enter an email address like name@example.com.",
				"plan":  "Choose a plan.",
				"seats": "Enter a number of seats from 1 to 500.",
			},
			focused: "name",
		},
		{
			name:    "seats not a number",
			form:    url.Values{"name": {"Mara Quill"}, "email": {"mara@example.com"}, "plan": {"team"}, "seats": {"abc"}},
			msgs:    map[string]string{"seats": "Enter a number of seats from 1 to 500."},
			focused: "seats",
		},
		{
			name:    "email already saved",
			first:   valid,
			form:    url.Values{"name": {"Ada Brook"}, "email": {"MARA@example.com"}, "plan": {"starter"}, "seats": {"3"}},
			msgs:    map[string]string{"email": "That email address is already saved."},
			focused: "email",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := customers.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				if tt.first != nil {
					serve(h, request(t.Context(), "POST", "/save", tt.first))
				}
				saved := len(desk.List(sess))
				start := time.Now()
				rec := serve(h, request(t.Context(), "POST", "/save", tt.form))
				if took := time.Since(start); took < time.Second {
					t.Errorf("answered after %v, want the save's delay of 1 s or more", took)
				}
				form, rest, _ := strings.Cut(html.UnescapeString(rec.Body.String()), "</form>")
				if rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(form, `<form id="customer-form"`) {
					t.Fatalf("POST /save = %d %.60q, want 422 and the form", rec.Code, form)
				}
				// The status line's text is swapped out of band, so the
				// element stays, and emptied, so no earlier message sits
				// above the errors.
				if want := `<p id="form-msg" role="status" hx-swap-oob="innerHTML"></p>`; rest != want {
					t.Errorf("after the form %q, want %q", rest, want)
				}
				if strings.Contains(form, "form-msg") {
					t.Error("form holds #form-msg")
				}
				for _, f := range fields {
					tag, msg := fieldTag(form, f), tt.msgs[f]
					invalid := strings.Contains(tag, `aria-invalid="true"`) && strings.Contains(tag, `aria-describedby="`+f+`-error"`)
					if invalid != (msg != "") {
						t.Errorf("%s: tag %s, want it marked invalid: %t", f, tag, msg != "")
					}
					if want := `<p id="` + f + `-error" class="busy-error">` + msg + `</p>`; !strings.Contains(form, want) {
						t.Errorf("%s: form lacks %s", f, want)
					}
					if has := strings.Contains(tag, "autofocus"); has != (f == tt.focused) {
						t.Errorf("%s: tag %s, want autofocus: %t", f, tag, f == tt.focused)
					}
					// The form keeps what was sent.
					sent := tt.form.Get(f)
					switch {
					case f != "plan" && !strings.Contains(tag, `value="`+sent+`"`):
						t.Errorf("%s: tag %s, want the value %q", f, tag, sent)
					case f == "plan" && sent != "" && !strings.Contains(form, `<option value="`+sent+`" selected>`):
						t.Errorf("plan: %q is not selected", sent)
					}
				}
				if n := strings.Count(form, "autofocus"); n != 1 {
					t.Errorf("autofocus appears %d times, want once", n)
				}
				if n := len(desk.List(sess)); n != saved {
					t.Errorf("%d customers saved, want %d", n, saved)
				}
			})
		})
	}
}

func TestHXSaveValid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		rec := serve(New(base, desk), request(t.Context(), "POST", "/save", valid))
		body := html.UnescapeString(rec.Body.String())
		if rec.Code != http.StatusOK || !strings.HasPrefix(body, `<form id="customer-form"`) {
			t.Fatalf("POST /save = %d %.60q, want 200 and the form", rec.Code, body)
		}
		for _, s := range []string{
			`</button></form><p id="form-msg" role="status" hx-swap-oob="innerHTML">Saved Mara Quill (customer 1).</p>`,
			`<input id="name" name="name" required value="">`,
			`<input id="email" name="email" type="email" required value="">`,
			`<option value="">Choose a plan</option> <option value="starter">starter</option><option value="team">team</option>`,
			`<input id="seats" name="seats" inputmode="numeric" required value="">`,
			`<ul id="saved" class="busy-saved" hx-swap-oob="true"><li>Mara Quill (mara@example.com), team, 12 seats</li></ul>`,
		} {
			if !strings.Contains(body, s) {
				t.Errorf("answer lacks %s", s)
			}
		}
		for _, s := range []string{"aria-invalid", "autofocus", "selected"} {
			if strings.Contains(body, s) {
				t.Errorf("cleared form has %s", s)
			}
		}
		if got := desk.List(sess); len(got) != 1 || got[0].ID != 1 || got[0].Name != "Mara Quill" {
			t.Errorf("saved %+v, want Mara Quill as customer 1", got)
		}
	})
}

func TestHXSaveCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan *httptest.ResponseRecorder)
		go func() { done <- serve(New(base, desk), request(ctx, "POST", "/save", valid)) }()
		time.Sleep(500 * time.Millisecond) // within the shortest delay
		cancel()
		if rec := <-done; rec.Code != http.StatusServiceUnavailable {
			t.Errorf("canceled save = %d %q, want 503", rec.Code, rec.Body.String())
		}
		time.Sleep(5 * time.Second)
		if got := desk.List(sess); len(got) != 0 {
			t.Errorf("canceled save stored %+v", got)
		}
	})
}

// fieldTag returns the opening tag of the form control whose id is id in
// body, or "" when there is none.
func fieldTag(body, id string) string {
	return regexp.MustCompile(`<(?:input|select) id="` + id + `"[^>]*>`).FindString(body)
}

// request returns a request of the test session, made with ctx, with form
// as its form-encoded body when not nil.
func request(ctx context.Context, method, path string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r.WithContext(session.With(ctx, sess))
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
