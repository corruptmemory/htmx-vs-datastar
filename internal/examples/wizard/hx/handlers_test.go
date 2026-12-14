package hx

import (
	"context"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	base = "/x/wizard/htmx"
	sess = session.ID("0123456789abcdef0123456789abcdef")
)

// stepFields are the fields of each step that can carry a message.
var stepFields = map[int][]string{1: {"workspace", "email"}, 2: {"timeZone", "theme"}, 3: {"host", "port"}}

// valid holds the form of each step of a draft that passes every step; the
// digest box is left unticked.
var valid = map[int]url.Values{
	1: {"workspace": {"Acme Ops"}, "email": {"ada@example.com"}},
	2: {"timeZone": {"Europe/Berlin"}, "theme": {"dark"}},
	3: {"host": {"db.example.com"}, "port": {"5432"}},
}

// validDraft is the draft the valid forms make.
var validDraft = wizard.Draft{
	Workspace: "Acme Ops", Email: "ada@example.com", TimeZone: "Europe/Berlin",
	Theme: "dark", Host: "db.example.com", Port: "5432",
}

// form returns the valid form of step n with edits applied.
func form(n int, edits url.Values) url.Values {
	f := url.Values{}
	maps.Copy(f, valid[n])
	maps.Copy(f, edits)
	return f
}

// saveDraft keeps draft for sess at step, through the desk's MergeStep and
// SetStep.
func saveDraft(t *testing.T, desk *wizard.Desk, step int, draft wizard.Draft) {
	t.Helper()
	for n := 1; n < wizard.Steps; n++ {
		if _, _, err := desk.MergeStep(sess, n, draft); err != nil {
			t.Fatalf("MergeStep(%d): %v", n, err)
		}
	}
	if err := desk.SetStep(sess, step); err != nil {
		t.Fatalf("SetStep(%d): %v", step, err)
	}
}

func TestHXMarkup(t *testing.T) {
	tests := []struct {
		step int
		want []string
		not  []string
	}{
		{
			step: 1,
			want: []string{
				`.wiz-test .htmx-request .busy { display: inline; }`,
				`<div id="wizard"><form id="step-1" class="wiz-step" novalidate hx-post="` + base + `/step/1" hx-target="#wizard" hx-swap="outerMorph"><h2>Step 1 of 4: Account</h2><div id="step-1-fields" class="wiz-fields">`,
				`<input id="workspace" name="workspace" required value="">`,
				`<input id="email" name="email" type="email" required value="">`,
				`<p id="workspace-error" class="wiz-error"></p>`,
				`<div class="wiz-nav"><button class="button">Next</button></div></form></div>`,
			},
			not: []string{"Back", "aria-invalid", "autofocus", "tabindex"},
		},
		{
			step: 2,
			want: []string{
				`<h2>Step 2 of 4: Preferences</h2>`,
				`<option value="UTC">UTC</option>`,
				`<option value="Europe/Berlin" selected>Europe/Berlin</option>`,
				`<option value="dark" selected>dark</option>`,
				`<input id="digest" name="digest" type="checkbox">`,
				`<button type="button" class="button" hx-post="` + base + `/back" hx-target="#wizard" hx-swap="outerMorph">Back</button> <button class="button">Next</button>`,
			},
		},
		{
			step: 3,
			want: []string{
				`<h2>Step 3 of 4: Connection</h2>`,
				`<input id="host" name="host" required value="db.example.com">`,
				`<input id="port" name="port" inputmode="numeric" required value="5432">`,
				`<button type="button" class="button" hx-post="` + base + `/test" hx-target="#conn-result" hx-swap="innerHTML swapEmpty:true" hx-disable="this"><span class="idle">Test connection</span><span class="busy">Testing…</span></button>`,
				`<p id="conn-result" role="status"></p>`,
			},
		},
		{
			step: 4,
			want: []string{
				`<form id="step-4" class="wiz-step" novalidate hx-post="` + base + `/step/4" hx-target="#wizard" hx-swap="outerMorph"><h2>Step 4 of 4: Review</h2>`,
				`<dt>Workspace name</dt><dd>Acme Ops</dd>`,
				`<dt>Daily digest</dt><dd>Off</dd>`,
				`<dt>Connection</dt><dd>db.example.com:5432</dd>`,
				`>Back</button> <button class="button">Create</button>`,
			},
			not: []string{"step-4-fields"},
		},
	}
	for _, tt := range tests {
		t.Run("step "+strconv.Itoa(tt.step), func(t *testing.T) {
			desk := wizard.NewDesk(clock.System{}, 1)
			defer desk.Close()
			if tt.step > 1 {
				saveDraft(t, desk, tt.step, validDraft)
			}
			rec := serve(New(base, desk), request(t.Context(), "GET", "/", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET / = %d, want 200", rec.Code)
			}
			body := html.UnescapeString(rec.Body.String())
			for _, s := range tt.want {
				if !strings.Contains(body, s) {
					t.Errorf("page lacks %s", s)
				}
			}
			for _, s := range tt.not {
				if strings.Contains(body, s) {
					t.Errorf("page has %s", s)
				}
			}
			if n := strings.Count(body, "<form "); n != 1 {
				t.Errorf("%d forms, want 1", n)
			}
		})
	}
}

func TestHXStepsKeepDraft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		for n := 1; n <= 2; n++ {
			rec := serve(h, request(t.Context(), "POST", "/step/"+strconv.Itoa(n), valid[n]))
			if want := `<div id="wizard"><form id="step-` + strconv.Itoa(n+1) + `"`; rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), want) {
				t.Fatalf("POST /step/%d = %d %.80q, want 200 and step %d", n, rec.Code, rec.Body.String(), n+1)
			}
		}
		body := serve(h, request(t.Context(), "GET", "/", nil)).Body.String()
		if !strings.Contains(body, `<form id="step-3"`) {
			t.Errorf("GET / after steps 1 and 2 does not show step 3")
		}
		want := validDraft
		want.Host, want.Port = "", "5432"
		if d, n := desk.Draft(sess); d != want || n != 3 {
			t.Errorf("draft %+v at step %d, want %+v at step 3", d, n, want)
		}

		// Back walks the draft's steps, each showing what the draft holds.
		for _, tt := range []struct {
			step int
			want string
		}{
			{2, `<option value="Europe/Berlin" selected>`},
			{1, `<input id="workspace" name="workspace" required value="Acme Ops">`},
			{1, `<input id="email" name="email" type="email" required value="ada@example.com">`},
		} {
			rec := serve(h, request(t.Context(), "POST", "/back", nil))
			body := html.UnescapeString(rec.Body.String())
			if rec.Code != http.StatusOK || !strings.Contains(body, `<form id="step-`+strconv.Itoa(tt.step)+`"`) || !strings.Contains(body, tt.want) {
				t.Errorf("POST /back = %d %.120q, want step %d with %s", rec.Code, body, tt.step, tt.want)
			}
			if tt.step == 2 && strings.Contains(body, `id="digest" name="digest" type="checkbox" checked`) {
				t.Error("digest ticked, want it as sent: unticked")
			}
			if _, n := desk.Draft(sess); n != tt.step {
				t.Errorf("draft at step %d after Back, want %d", n, tt.step)
			}
		}
	})
}

func TestHXBackKeepsTyped(t *testing.T) {
	edited := func(edit func(*wizard.Draft)) wizard.Draft {
		d := validDraft
		edit(&d)
		return d
	}
	tests := []struct {
		name string
		from int
		form url.Values
		want wizard.Draft
	}{
		{"step 3 keeps host and port, unchecked", 3,
			url.Values{"host": {"bad host"}, "port": {"0"}},
			edited(func(d *wizard.Draft) { d.Host, d.Port = "bad host", "0" })},
		{"step 2 keeps an unticked digest", 2,
			url.Values{"timeZone": {"Asia/Tokyo"}, "theme": {"light"}},
			edited(func(d *wizard.Draft) { d.TimeZone, d.Theme, d.Digest = "Asia/Tokyo", "light", false })},
		{"step 2 keeps a ticked digest", 2,
			url.Values{"timeZone": {"UTC"}, "theme": {"system"}, "digest": {"on"}},
			edited(func(d *wizard.Draft) { d.TimeZone, d.Theme, d.Digest = "UTC", "system", true })},
		{"a form of an earlier step is merged as that step", 3,
			url.Values{"timeZone": {"Asia/Tokyo"}, "theme": {"light"}, "digest": {"on"}},
			edited(func(d *wizard.Draft) { d.TimeZone, d.Theme, d.Digest = "Asia/Tokyo", "light", true })},
		{"a form of step 1 keeps its fields while another tab is at step 3", 3,
			url.Values{"workspace": {"Other Ops"}, "email": {"other@example.com"}},
			edited(func(d *wizard.Draft) { d.Workspace, d.Email = "Other Ops", "other@example.com" })},
		{"no form changes nothing", 3, nil, validDraft},
		{"step 4 has no fields", 4, nil, validDraft},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desk := wizard.NewDesk(clock.System{}, 1)
			defer desk.Close()
			saveDraft(t, desk, tt.from, validDraft)
			// A form of step 1 or 2 lands one before its own step, not the draft's.
			lands := tt.from - 1
			if strings.HasPrefix(tt.name, "a form of ") {
				lands = 1
			}
			rec := serve(New(base, desk), request(t.Context(), "POST", "/back", tt.form))
			if want := `<div id="wizard"><form id="step-` + strconv.Itoa(lands) + `"`; rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), want) {
				t.Fatalf("POST /back = %d %.80q, want 200 and %s", rec.Code, rec.Body.String(), want)
			}
			if d, n := desk.Draft(sess); d != tt.want || n != lands {
				t.Errorf("draft %+v at step %d, want %+v at step %d", d, n, tt.want, lands)
			}
		})
	}
}

func TestHXStepInvalid422(t *testing.T) {
	tests := []struct {
		name    string
		before  []int      // the steps posted valid first
		step    int        // the step posted
		form    url.Values // its fields
		shows   int        // the step the answer shows
		msgs    map[string]string
		focused string // the field marked autofocus, if any
		conn    string // the result line's text, on step 3
	}{
		{
			name:    "step 1, no workspace",
			step:    1,
			form:    form(1, url.Values{"workspace": {""}}),
			shows:   1,
			msgs:    map[string]string{"workspace": "Enter a workspace name."},
			focused: "workspace",
		},
		{
			name:    "step 2, a theme not offered",
			before:  []int{1},
			step:    2,
			form:    form(2, url.Values{"theme": {"neon"}}),
			shows:   2,
			msgs:    map[string]string{"theme": "Choose a theme."},
			focused: "theme",
		},
		{
			name:    "step 3, port not a number",
			before:  []int{1, 2},
			step:    3,
			form:    form(3, url.Values{"port": {"abc"}}),
			shows:   3,
			msgs:    map[string]string{"port": "Enter a port from 1 to 65535."},
			focused: "port",
		},
		{
			name:  "step 2 with step 1 never posted",
			step:  2,
			form:  form(2, nil),
			shows: 1,
			msgs: map[string]string{
				"workspace": "Enter a workspace name.",
				"email":     "Enter an email address like name@example.com.",
			},
			focused: "workspace",
		},
		{
			name:   "step 3 untested",
			before: []int{1, 2},
			step:   3,
			form:   form(3, nil),
			shows:  3,
			conn:   "Test the connection before going on.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				for _, n := range tt.before {
					serve(h, request(t.Context(), "POST", "/step/"+strconv.Itoa(n), valid[n]))
				}
				rec := serve(h, request(t.Context(), "POST", "/step/"+strconv.Itoa(tt.step), tt.form))
				body := html.UnescapeString(rec.Body.String())
				if want := `<div id="wizard"><form id="step-` + strconv.Itoa(tt.shows) + `"`; rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(body, want) {
					t.Fatalf("POST /step/%d = %d %.80q, want 422 and step %d", tt.step, rec.Code, body, tt.shows)
				}
				checkFields(t, body, tt.shows, tt.msgs, tt.focused)
				// The form keeps what was sent.
				for _, f := range stepFields[tt.step] {
					if sent := tt.form.Get(f); tt.step == tt.shows && f != "timeZone" && f != "theme" && !strings.Contains(fieldTag(body, f), `value="`+sent+`"`) {
						t.Errorf("%s: tag %s, want the value %q", f, fieldTag(body, f), sent)
					}
				}
				if tt.shows == 3 {
					if want := `<p id="conn-result" role="status">` + tt.conn + `</p>`; !strings.Contains(body, want) {
						t.Errorf("answer lacks %s", want)
					}
				}
				if _, n := desk.Draft(sess); n != tt.shows {
					t.Errorf("draft saved at step %d, want %d", n, tt.shows)
				}
			})
		})
	}
}

func TestHXTest(t *testing.T) {
	tests := []struct {
		name     string
		form     url.Values
		status   int
		result   string // the main content, which lands in #conn-result
		msgs     map[string]string
		focused  string // the field marked autofocus, if any
		waits    bool   // whether the answer waits for the test
		remember bool   // whether the connection is remembered as tested
	}{
		{name: "reached", form: form(3, nil), status: http.StatusOK, result: "Connected to db.example.com:5432.", waits: true, remember: true},
		{name: "reached, trimmed", form: form(3, url.Values{"host": {" db.example.com "}}), status: http.StatusOK, result: "Connected to db.example.com:5432.", waits: true, remember: true},
		{name: "no such host", form: form(3, url.Values{"host": {"db.invalid"}}), status: http.StatusOK, result: "Could not reach db.invalid:5432: no such host.", waits: true},
		{name: "refused", form: form(3, url.Values{"port": {"9"}}), status: http.StatusOK, result: "Could not reach db.example.com:9: connection refused.", waits: true},
		{
			name:    "no host",
			form:    form(3, url.Values{"host": {""}}),
			status:  http.StatusUnprocessableEntity,
			msgs:    map[string]string{"host": "Enter a host name."},
			focused: "host",
		},
		{
			name:    "host with a space, port out of range",
			form:    form(3, url.Values{"host": {"db example"}, "port": {"70000"}}),
			status:  http.StatusUnprocessableEntity,
			msgs:    map[string]string{"host": "Host names have no spaces.", "port": "Enter a port from 1 to 65535."},
			focused: "host",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				saved := validDraft
				saved.Host, saved.Port = "saved.example.com", "6543"
				saveDraft(t, desk, 3, saved)
				start := time.Now()
				rec := serve(New(base, desk), request(t.Context(), "POST", "/test", tt.form))
				if took := time.Since(start); tt.waits != (took >= time.Second) {
					t.Errorf("answered after %v, want a wait of 1 s or more: %t", took, tt.waits)
				}
				body := html.UnescapeString(rec.Body.String())
				// The main content is the result line's text, empty when the
				// fields are wrong; the fields go out of band, morphed in.
				result, fields, _ := strings.Cut(body, `<div id="step-3-fields" class="wiz-fields" hx-swap-oob="outerMorph">`)
				if rec.Code != tt.status || result != tt.result || fields == "" {
					t.Fatalf("POST /test = %d %q, want %d, %q, then the fields out of band", rec.Code, body, tt.status, tt.result)
				}
				checkFields(t, body, 3, tt.msgs, tt.focused)
				// The fields hold the draft, as the page's do, whatever was
				// sent, so the morph keeps what is typed in them.
				for f, v := range map[string]string{"host": saved.Host, "port": saved.Port} {
					if !strings.Contains(fieldTag(body, f), `value="`+v+`"`) {
						t.Errorf("%s: tag %s, want the draft's value %q", f, fieldTag(body, f), v)
					}
				}
				if got := desk.Tested(sess, "db.example.com", "5432"); got != tt.remember {
					t.Errorf("tested %t, want %t", got, tt.remember)
				}
			})
		})
	}
}

func TestHXTestCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan *httptest.ResponseRecorder)
		go func() { done <- serve(New(base, desk), request(ctx, "POST", "/test", form(3, nil))) }()
		time.Sleep(500 * time.Millisecond) // within the shortest test
		cancel()
		if rec := <-done; rec.Code != http.StatusServiceUnavailable {
			t.Errorf("canceled test = %d %q, want 503", rec.Code, rec.Body.String())
		}
		if desk.Tested(sess, "db.example.com", "5432") {
			t.Error("canceled test remembered")
		}
	})
}

// goneCtx is the context of a request whose client left once the desk's
// test had finished: the desk, waiting on Done, saw nothing, and Err now
// reports the request canceled.
type goneCtx struct{ context.Context }

func (goneCtx) Done() <-chan struct{} { return nil }
func (goneCtx) Err() error            { return context.Canceled }

// goneAfterWait is a context whose client leaves once the desk has waited on
// it: Err reports nil until Done has been called, and the request canceled
// after. A desk that checks Err before it waits sees a live request.
type goneAfterWait struct {
	context.Context
	waited *atomic.Bool
}

func newGoneAfterWait(ctx context.Context) goneAfterWait {
	return goneAfterWait{ctx, new(atomic.Bool)}
}

func (c goneAfterWait) Done() <-chan struct{} { c.waited.Store(true); return nil }

func (c goneAfterWait) Err() error {
	if c.waited.Load() {
		return context.Canceled
	}
	return nil
}

func TestHXTestClientGoneAfterResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		rec := serve(New(base, desk), request(newGoneAfterWait(t.Context()), "POST", "/test", form(3, nil)))
		// The test passed, but the request has ended, so it is answered as
		// one that could not finish, as the Datastar columns answer it: 503,
		// with no result. A 200 would have templ render for a canceled
		// request, which it answers 500.
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "conn-result") {
			t.Errorf("POST /test = %d %q, want 503 and no result", rec.Code, rec.Body.String())
		}
		if !desk.Tested(sess, "db.example.com", "5432") {
			t.Error("passed test not remembered")
		}
	})
}

func TestHXCreateOutOfOrder(t *testing.T) {
	tests := []struct {
		name    string
		test    bool         // whether the connection is tested first
		draft   wizard.Draft // the draft kept at step 4
		shows   int
		msgs    map[string]string
		focused string
		conn    string
	}{
		{
			name:    "step 1 invalid",
			test:    true,
			draft:   wizard.Draft{TimeZone: "UTC", Theme: "system", Host: "db.example.com", Port: "5432"},
			shows:   1,
			msgs:    map[string]string{"workspace": "Enter a workspace name.", "email": "Enter an email address like name@example.com."},
			focused: "workspace",
		},
		{name: "never tested", draft: validDraft, shows: 3, conn: "Test the connection before going on."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				if tt.test {
					serve(h, request(t.Context(), "POST", "/test", form(3, nil)))
				}
				saveDraft(t, desk, 4, tt.draft)
				rec := serve(h, request(t.Context(), "POST", "/step/4", url.Values{}))
				body := html.UnescapeString(rec.Body.String())
				if want := `<div id="wizard"><form id="step-` + strconv.Itoa(tt.shows) + `"`; rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(body, want) {
					t.Fatalf("POST /step/4 = %d %.80q, want 422 and step %d", rec.Code, body, tt.shows)
				}
				checkFields(t, body, tt.shows, tt.msgs, tt.focused)
				if tt.shows == 3 && !strings.Contains(body, `<p id="conn-result" role="status">`+tt.conn+`</p>`) {
					t.Errorf("answer lacks %q in #conn-result", tt.conn)
				}
				if ws := desk.Snapshot(sess).(map[string]any)["workspaces"].([]wizard.Workspace); len(ws) != 0 {
					t.Errorf("created %+v", ws)
				}
				if d, n := desk.Draft(sess); d != tt.draft || n != tt.shows {
					t.Errorf("draft %+v at step %d, want %+v at step %d", d, n, tt.draft, tt.shows)
				}
			})
		})
	}
}

func TestHXCreate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		serve(h, request(t.Context(), "POST", "/test", form(3, nil)))
		saveDraft(t, desk, 4, validDraft)
		rec := serve(h, request(t.Context(), "POST", "/step/4", url.Values{}))
		want := `<div id="wizard" class="wiz-done"><h2>Workspace Acme Ops is ready.</h2><a class="button" href="` + base + `/">Start over</a></div>`
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Fatalf("POST /step/4 = %d %q, want 200 %q", rec.Code, rec.Body.String(), want)
		}
		if ws := desk.Snapshot(sess).(map[string]any)["workspaces"].([]wizard.Workspace); len(ws) != 1 || ws[0].Workspace != "Acme Ops" {
			t.Errorf("created %+v, want Acme Ops", ws)
		}
		// Start over finds no draft: the page is at step 1 with the defaults.
		body := html.UnescapeString(serve(h, request(t.Context(), "GET", "/", nil)).Body.String())
		if !strings.Contains(body, `<form id="step-1"`) || !strings.Contains(body, `<input id="workspace" name="workspace" required value="">`) {
			t.Errorf("GET / after Create does not start over: %s", body)
		}
	})
}

func TestHXStepNotFound(t *testing.T) {
	desk := wizard.NewDesk(clock.System{}, 1)
	defer desk.Close()
	for _, p := range []string{"/step/0", "/step/5", "/step/x"} {
		if rec := serve(New(base, desk), request(t.Context(), "POST", p, valid[1])); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", p, rec.Code)
		}
	}
}

// checkFields fails t unless body holds the fields of step, each with its
// message from msgs, marked invalid when it has one, and focused marked
// autofocus.
func checkFields(t *testing.T, body string, step int, msgs map[string]string, focused string) {
	t.Helper()
	if !strings.Contains(body, `<div id="step-`+strconv.Itoa(step)+`-fields" class="wiz-fields"`) {
		t.Fatalf("no fields of step %d in %.200q", step, body)
	}
	for _, f := range stepFields[step] {
		tag, msg := fieldTag(body, f), msgs[f]
		invalid := strings.Contains(tag, `aria-invalid="true"`) && strings.Contains(tag, `aria-describedby="`+f+`-error"`)
		if invalid != (msg != "") {
			t.Errorf("%s: tag %s, want it marked invalid: %t", f, tag, msg != "")
		}
		if want := `<p id="` + f + `-error" class="wiz-error">` + msg + `</p>`; !strings.Contains(body, want) {
			t.Errorf("%s: answer lacks %s", f, want)
		}
		if has := strings.Contains(tag, "autofocus"); has != (f == focused) {
			t.Errorf("%s: tag %s, want autofocus: %t", f, tag, f == focused)
		}
	}
	if got, want := len(focusedControl.FindAllString(body, -1)), min(len(msgs), 1); got != want {
		t.Errorf("autofocus is on %d fields, want %d", got, want)
	}
}

// focusedControl matches the opening tag of a form control marked
// autofocus.
var focusedControl = regexp.MustCompile(`<(?:input|select) [^>]*autofocus`)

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

// TestHXBackLandsBeforeTheFormsStep covers a tab whose form shows an earlier
// step than the draft's, because another tab moved the draft on: Back lands
// one step before the form's step. A form that names no step lands one before
// the draft's.
func TestHXBackLandsBeforeTheFormsStep(t *testing.T) {
	tests := []struct {
		name  string
		draft int // the draft's step
		form  url.Values
		lands int
	}{
		{"step 2 form, draft at 3", 3, valid[2], 1},
		{"step 2 form, draft at 4", 4, valid[2], 1},
		{"step 3 form, draft at 3", 3, valid[3], 2},
		{"step 1 form, draft at 3", 3, valid[1], 1},
		{"no form, draft at 3", 3, nil, 2},
		{"no form, draft at 4", 4, nil, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desk := wizard.NewDesk(clock.System{}, 1)
			defer desk.Close()
			saveDraft(t, desk, tt.draft, validDraft)
			rec := serve(New(base, desk), request(t.Context(), "POST", "/back", tt.form))
			if want := `<div id="wizard"><form id="step-` + strconv.Itoa(tt.lands) + `"`; rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), want) {
				t.Fatalf("POST /back = %d %.80q, want 200 and %s", rec.Code, rec.Body.String(), want)
			}
			if _, n := desk.Draft(sess); n != tt.lands {
				t.Errorf("draft at step %d, want %d", n, tt.lands)
			}
		})
	}
}

// TestHXClosedDesk503 posts to a closed desk: every answer is 503, never the
// next step.
func TestHXClosedDesk503(t *testing.T) {
	tests := []struct {
		name, path string
		form       url.Values
	}{
		{"step 1", "/step/1", valid[1]},
		{"step 3", "/step/3", valid[3]},
		{"step 4", "/step/4", nil},
		{"back", "/back", valid[2]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desk := wizard.NewDesk(clock.System{}, 1)
			desk.Close()
			rec := serve(New(base, desk), request(t.Context(), "POST", tt.path, tt.form))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("POST %s = %d %.80q, want 503", tt.path, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestHXFocusAfterAStepChange checks where each answer to a step's form or
// Back sends focus. An answer that shows another step than the form's marks
// that step's heading autofocus, which htmx focuses once the answer is
// swapped in, and tabindex="-1", without which a heading takes no focus. An
// answer that keeps the form's step leaves the heading alone, so focus stays
// on the control pressed, and one where a field failed marks the first
// invalid field instead.
func TestHXFocusAfterAStepChange(t *testing.T) {
	tests := []struct {
		name   string
		draft  int  // the draft's step before the request, 0 for no draft
		tested bool // whether the connection is tested first
		path   string
		form   url.Values
		status int
		shows  int  // the step the answer shows
		focus  bool // whether its heading takes focus
	}{
		{"Next on step 1", 0, false, "/step/1", valid[1], http.StatusOK, 2, true},
		{"Next on step 2", 2, false, "/step/2", valid[2], http.StatusOK, 3, true},
		{"Next on step 3, tested", 3, true, "/step/3", valid[3], http.StatusOK, 4, true},
		{"Back from step 2", 2, false, "/back", valid[2], http.StatusOK, 1, true},
		{"Back from step 3", 3, false, "/back", valid[3], http.StatusOK, 2, true},
		{"Back from step 4", 4, false, "/back", nil, http.StatusOK, 3, true},
		{"Create, untested", 4, false, "/step/4", nil, http.StatusUnprocessableEntity, 3, true},
		{"Next on step 3, untested", 3, false, "/step/3", valid[3], http.StatusUnprocessableEntity, 3, false},
		{"Next on step 1, invalid", 0, false, "/step/1", form(1, url.Values{"email": {""}}), http.StatusUnprocessableEntity, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				if tt.tested {
					serve(h, request(t.Context(), "POST", "/test", form(3, nil)))
				}
				if tt.draft > 0 {
					saveDraft(t, desk, tt.draft, validDraft)
				}
				rec := serve(h, request(t.Context(), "POST", tt.path, tt.form))
				body := html.UnescapeString(rec.Body.String())
				if want := `<div id="wizard"><form id="step-` + strconv.Itoa(tt.shows) + `"`; rec.Code != tt.status || !strings.HasPrefix(body, want) {
					t.Fatalf("POST %s = %d %.80q, want %d and step %d", tt.path, rec.Code, body, tt.status, tt.shows)
				}
				h2 := `<h2>`
				if tt.focus {
					h2 = `<h2 tabindex="-1" autofocus>`
				}
				if want := h2 + heading(tt.shows) + `</h2>`; !strings.Contains(body, want) {
					t.Errorf("answer lacks %s: %.300q", want, body)
				}
				// htmx focuses the first [autofocus] in what it swaps in, so
				// the heading is the only one when it takes focus.
				if n := strings.Count(body, "autofocus"); tt.focus && n != 1 {
					t.Errorf("autofocus appears %d times, want once, on the heading", n)
				}
			})
		})
	}
}
