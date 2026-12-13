package dssdk

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const (
	base = "/x/busyform/ds-sdk"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	// valid is a draft that saves.
	valid = `{"name":"Mara Quill","email":"mara@example.com","plan":"team","seats":"12"}`
	// focus is the attribute that focuses the first invalid field.
	focus = `data-init="el.focus()"`
)

// fields are the form's fields, in order.
var fields = []string{"name", "email", "plan", "seats"}

func TestBusyMarkup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		serve(h, request(t.Context(), "POST", "/save", valid))
		rec := serve(h, request(t.Context(), "GET", "/", ""))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		body := html.UnescapeString(rec.Body.String())
		for _, s := range []string{
			`data-signals="{name: '', email: '', plan: '', seats: ''}"`,
			`<form id="customer-form" class="busy-form" novalidate data-indicator:_saving data-on:submit="@post('` + base + `/save')">`,
			`<input id="name" required data-bind:name>`,
			`<input id="email" type="email" required data-bind:email>`,
			`<select id="plan" required data-bind:plan><option value="">Choose a plan</option> <option value="starter">starter</option>`,
			`<input id="seats" inputmode="numeric" required data-bind:seats>`,
			`<button class="button" data-attr:disabled="$_saving" data-text="$_saving ? 'Saving…' : 'Save'">Save</button>`,
			`<p id="name-error" class="busy-error"></p>`,
			`</button></form><p id="form-msg" role="status"></p><h2>`,
			`<ul id="saved" class="busy-saved"><li>Mara Quill (mara@example.com), team, 12 seats</li></ul>`,
		} {
			if !strings.Contains(body, s) {
				t.Errorf("page lacks %s", s)
			}
		}
		for _, s := range []string{"aria-invalid", "data-init"} {
			if strings.Contains(body, s) {
				t.Errorf("page has %s", s)
			}
		}
	})
}

func TestSaveInvalid(t *testing.T) {
	tests := []struct {
		name    string
		first   string            // signals saved before, or ""
		signals string            // signals of the failing save
		msgs    map[string]string // the message of each invalid field
		focused string            // the field that takes focus
	}{
		{
			name:    "every field",
			signals: `{"name":"","email":"x","plan":"","seats":"0"}`,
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
			signals: `{"name":"Mara Quill","email":"mara@example.com","plan":"team","seats":"abc"}`,
			msgs:    map[string]string{"seats": "Enter a number of seats from 1 to 500."},
			focused: "seats",
		},
		{
			name:    "email already saved",
			first:   valid,
			signals: `{"name":"Ada Brook","email":"MARA@example.com","plan":"starter","seats":"3"}`,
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
				if tt.first != "" {
					serve(h, request(t.Context(), "POST", "/save", tt.first))
				}
				saved := len(desk.List(sess))
				start := time.Now()
				events := stream(t, h, tt.signals)
				if took := time.Since(start); took < time.Second {
					t.Errorf("answered after %v, want the save's delay of 1 s or more", took)
				}
				if len(events) != 2 || events[0].Name != "datastar-patch-elements" {
					t.Fatalf("got %+v, want a patch of the form, then of the status line", events)
				}
				form := elements(t, events[0].Data)
				if !strings.HasPrefix(events[0].Data, "mode replace\n") || !strings.HasPrefix(form, `<form id="customer-form"`) {
					t.Fatalf("patch %.60q, want #customer-form replaced", events[0].Data)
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
					if has := strings.Contains(tag, focus); has != (f == tt.focused) {
						t.Errorf("%s: tag %s, want %s: %t", f, tag, focus, f == tt.focused)
					}
				}
				if n := strings.Count(form, focus); n != 1 {
					t.Errorf("%s appears %d times, want once", focus, n)
				}
				if strings.Contains(form, "form-msg") {
					t.Error("form holds #form-msg")
				}
				// The status line is morphed, so it stays the same element,
				// and emptied, so no earlier message sits above the errors.
				if e := events[1]; e.Name != "datastar-patch-elements" || e.Data != `elements <p id="form-msg" role="status"></p>` {
					t.Errorf("event 1: %q %q, want #form-msg emptied in the default mode", e.Name, e.Data)
				}
				if n := len(desk.List(sess)); n != saved {
					t.Errorf("%d customers saved, want %d", n, saved)
				}
			})
		})
	}
}

func TestSaveValid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		events := stream(t, New(base, desk), valid)
		if len(events) != 4 {
			t.Fatalf("got %d events, want 4: %+v", len(events), events)
		}
		// Every patch of a good save morphs, in the default mode: the data
		// starts with the elements, with no mode line.
		form := elements(t, events[0].Data)
		if e := events[0]; e.Name != "datastar-patch-elements" || !strings.HasPrefix(e.Data, "elements ") || !strings.HasPrefix(form, `<form id="customer-form"`) {
			t.Errorf("event 0: %q %.60q, want the form morphed", e.Name, e.Data)
		}
		for _, s := range []string{"aria-invalid", "data-init", "form-msg"} {
			if strings.Contains(form, s) {
				t.Errorf("cleared form has %s", s)
			}
		}
		if e, want := events[1], `elements <p id="form-msg" role="status">Saved Mara Quill (customer 1).</p>`; e.Name != "datastar-patch-elements" || e.Data != want {
			t.Errorf("event 1: %q %q, want %q", e.Name, e.Data, want)
		}
		if e, want := events[2], `elements <ul id="saved" class="busy-saved"><li>Mara Quill (mara@example.com), team, 12 seats</li></ul>`; e.Name != "datastar-patch-elements" || e.Data != want {
			t.Errorf("event 2: %q %q, want %q", e.Name, e.Data, want)
		}
		if e := events[3]; e.Name != "datastar-patch-signals" || e.Data != `signals {"name":"","email":"","plan":"","seats":""}` {
			t.Errorf("event 3: %q %q, want the four signals emptied", e.Name, e.Data)
		}
		if got := desk.List(sess); len(got) != 1 || got[0].ID != 1 || got[0].Name != "Mara Quill" {
			t.Errorf("saved %+v, want Mara Quill as customer 1", got)
		}
	})
}

func TestSaveCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan *httptest.ResponseRecorder)
		go func() { done <- serve(New(base, desk), request(ctx, "POST", "/save", valid)) }()
		time.Sleep(500 * time.Millisecond) // within the shortest delay
		cancel()
		rec := <-done
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Content-Type") == "text/event-stream" {
			t.Errorf("canceled save = %d %q, want 503 and no stream", rec.Code, rec.Body.String())
		}
		time.Sleep(5 * time.Second)
		if got := desk.List(sess); len(got) != 0 {
			t.Errorf("canceled save stored %+v", got)
		}
	})
}

func TestSaveBadSignals(t *testing.T) {
	desk := customers.NewDesk(clock.System{}, 1)
	defer desk.Close()
	rec := serve(New(base, desk), request(t.Context(), "POST", "/save", `{name:`))
	if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), "bad signals") {
		t.Errorf("POST /save with bad signals = %d %q, want 400 bad signals", rec.Code, rec.Body.String())
	}
}

// TestStreamSetupFailure pins the SDK's answer to a response that cannot
// stream: datastar.NewSSE panics, which chi's Recoverer in cmd/app turns
// into a 500 and a logged stack trace.
func TestStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		defer desk.Close()
		defer func() {
			if recover() == nil {
				t.Error("POST /save on a writer that cannot flush did not panic")
			}
		}()
		New(base, desk).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, request(t.Context(), "POST", "/save", `{}`))
	})
}

// fieldTag returns the opening tag of the form control whose id is id in
// body, or "" when there is none.
func fieldTag(body, id string) string {
	return regexp.MustCompile(`<(?:input|select) id="` + id + `"[^>]*>`).FindString(body)
}

// elements returns the HTML of a datastar-patch-elements event's data,
// unescaped, and fails t when it holds no elements line.
func elements(t *testing.T, data string) string {
	t.Helper()
	var lines []string
	for l := range strings.SplitSeq(data, "\n") {
		if el, ok := strings.CutPrefix(l, "elements "); ok {
			lines = append(lines, el)
		}
	}
	if len(lines) == 0 {
		t.Fatalf("no elements in %q", data)
	}
	return html.UnescapeString(strings.Join(lines, "\n"))
}

// stream posts signals to /save on h and returns the events it sent.
func stream(t *testing.T, h http.Handler, signals string) []sse.Event {
	t.Helper()
	rec := serve(h, request(t.Context(), "POST", "/save", signals))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /save = %d %q, want 200", rec.Code, rec.Body.String())
	}
	return ssetest.Parse(t, rec.Body.Bytes())
}

// request returns a request of the test session, made with ctx, with body
// as its body when not empty.
func request(ctx context.Context, method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	return httptest.NewRequest(method, path, r).WithContext(session.With(ctx, sess))
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
