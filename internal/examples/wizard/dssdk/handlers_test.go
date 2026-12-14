package dssdk

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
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
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const (
	base = "/x/wizard/ds-sdk"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	// focus is the attribute that focuses the first invalid field.
	focus = `data-init="el.focus()"`
	// notTested is the message that asks for a connection test.
	notTested = `<p id="conn-result" role="status">Test the connection before going on.</p>`
	// emptyResult is the result line with no message.
	emptyResult = `<p id="conn-result" role="status"></p>`
)

// stepFields are the fields of each step that can carry a message.
var stepFields = map[int][]string{1: {"workspace", "email"}, 2: {"timeZone", "theme"}, 3: {"host", "port"}}

// valid is a draft that passes every step.
var valid = map[string]any{
	"workspace": "Acme Ops", "email": "ada@example.com", "timeZone": "Europe/Berlin",
	"theme": "dark", "digest": false, "host": "db.example.com", "port": "5432",
}

// signals returns the JSON signals at step, holding the valid draft with
// edits applied.
func signals(step int, edits map[string]any) string {
	m := map[string]any{"step": step}
	maps.Copy(m, valid)
	maps.Copy(m, edits)
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// testSignals returns the JSON signals Test connection sends, host and port
// alone, from the valid draft with edits applied.
func testSignals(edits map[string]any) string {
	m := maps.Clone(valid)
	maps.Copy(m, edits)
	b, err := json.Marshal(map[string]any{"host": m["host"], "port": m["port"]})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestWizardMarkup(t *testing.T) {
	desk := wizard.NewDesk(clock.System{}, 1)
	defer desk.Close()
	rec := serve(New(base, desk), request(t.Context(), "GET", "/", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, s := range []string{
		`data-signals="{"step":1,"workspace":"","email":"","timeZone":"UTC","theme":"system","digest":true,"host":"","port":"5432"}"`,
		`<div id="wizard" data-on-signal-patch="patch.step && el.querySelector('#step-' + $step + ' h2').focus()">`,
		`<form id="step-1" class="wiz-step" novalidate data-show="$step == 1" data-on:submit="@post('` + base + `/next')"><h2 tabindex="-1">Step 1 of 4: Account</h2>`,
		`<form id="step-2" class="wiz-step" novalidate data-show="$step == 2" style="display: none" data-on:submit="@post('` + base + `/next')"><h2 tabindex="-1">Step 2 of 4: Preferences</h2>`,
		`<form id="step-3" class="wiz-step" novalidate data-show="$step == 3" style="display: none" data-on:submit="@post('` + base + `/next')"><h2 tabindex="-1">Step 3 of 4: Connection</h2>`,
		`<form id="step-4" class="wiz-step" novalidate data-show="$step == 4" style="display: none" data-on:submit="@post('` + base + `/create')"><h2 tabindex="-1">Step 4 of 4: Review</h2>`,
		`<div id="step-1-fields" class="wiz-fields">`,
		`<input id="workspace" required data-bind:workspace>`,
		`<input id="email" type="email" required data-bind:email>`,
		`<select id="timeZone" data-bind:time-zone><option value="UTC">UTC</option>`,
		`<select id="theme" data-bind:theme><option value="system">system</option>`,
		`<input id="digest" type="checkbox" data-bind:digest>`,
		`<input id="host" required data-bind:host>`,
		`<input id="port" inputmode="numeric" required data-bind:port>`,
		`<p id="host-error" class="wiz-error"></p>`,
		`<button type="button" class="button" data-indicator:_testing data-attr:disabled="$_testing" data-on:click="@post('` + base + `/test', {filterSignals: {include: /^(host|port)$/}})" data-text="$_testing ? 'Testing…' : 'Test connection'">Test connection</button>`,
		`<p id="conn-result" role="status"></p>`,
		`<button type="button" class="button" data-on:click="$step = $step - 1">Back</button>`,
		`<dd data-text="$workspace"></dd>`,
		`<dd data-text="$host + ':' + $port"></dd>`,
		`<button class="button">Create</button>`,
	} {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
	// Back is on steps 2 to 4 and Next on steps 1 to 3.
	if n := strings.Count(body, `>Back</button>`); n != 3 {
		t.Errorf("%d Back buttons, want 3", n)
	}
	if n := strings.Count(body, `<button class="button">Next</button>`); n != 3 {
		t.Errorf("%d Next buttons, want 3", n)
	}
	for _, s := range []string{"aria-invalid", "data-init"} {
		if strings.Contains(body, s) {
			t.Errorf("page has %s", s)
		}
	}
}

func TestNextValidates(t *testing.T) {
	tests := []struct {
		name    string
		signals string
		step    int               // the step the answer shows
		msgs    map[string]string // the message of each invalid field, if any
		focused string            // the field that takes focus, if any
		fields  int               // the step whose fields a passing Next clears, if any
	}{
		{
			name:    "step 1, no workspace",
			signals: signals(1, map[string]any{"workspace": ""}),
			step:    1,
			msgs:    map[string]string{"workspace": "Enter a workspace name."},
			focused: "workspace",
		},
		{
			name:    "step 1, both fields",
			signals: signals(1, map[string]any{"workspace": "A!", "email": "nope"}),
			step:    1,
			msgs: map[string]string{
				"workspace": "Use 3 to 40 letters, digits, spaces or hyphens.",
				"email":     "Enter an email address like name@example.com.",
			},
			focused: "workspace",
		},
		{
			name:    "step 2, a theme not offered",
			signals: signals(2, map[string]any{"theme": "neon"}),
			step:    2,
			msgs:    map[string]string{"theme": "Choose a theme."},
			focused: "theme",
		},
		{
			name:    "step 3, port not a number",
			signals: signals(3, map[string]any{"port": "abc"}),
			step:    3,
			msgs:    map[string]string{"port": "Enter a port from 1 to 65535."},
			focused: "port",
		},
		{
			name:    "step 3 with step 1 invalid",
			signals: signals(3, map[string]any{"email": ""}),
			step:    1,
			msgs:    map[string]string{"email": "Enter an email address like name@example.com."},
			focused: "email",
		},
		// Step 1 left behind is cleared, so Back shows no stale message.
		{name: "step 1, valid", signals: signals(1, nil), step: 2, fields: 1},
		// Step 2's controls offer only valid values, so the page cannot show
		// a message there to clear.
		{name: "step 2, valid", signals: signals(2, nil), step: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				fields := tt.fields
				if tt.msgs != nil {
					fields = tt.step
				}
				h := New(base, desk)
				if fields == 0 {
					// The step alone patches signals only: one
					// application/json body.
					if body, want := plain(t, h, "/next", tt.signals, "application/json"), `{"step":`+strconv.Itoa(tt.step)+`}`; body != want {
						t.Errorf("got %q, want %s", body, want)
					}
					return
				}
				events := post(t, h, "/next", tt.signals)
				// A failure on step 3 also empties the result line of an
				// earlier test, as the answer of htmx's whole step does.
				wantEvents := 2
				if tt.msgs != nil && tt.step == 3 {
					wantEvents = 3
					if len(events) == 3 && (events[2].Name != "datastar-patch-elements" || events[2].Data != "elements "+emptyResult) {
						t.Errorf("event 2: %q %q, want the emptied result line %s", events[2].Name, events[2].Data, emptyResult)
					}
				}
				if len(events) != wantEvents {
					t.Fatalf("got %d events, want %d: the step, then the fields of step %d, then the emptied result line on step 3: %+v", len(events), wantEvents, fields, events)
				}
				if e, want := events[0], `signals {"step":`+strconv.Itoa(tt.step)+`}`; e.Name != "datastar-patch-signals" || e.Data != want {
					t.Errorf("event 0: %q %q, want %q", e.Name, e.Data, want)
				}
				checkFields(t, events[1], fields, tt.msgs, tt.focused)
			})
		})
	}
}

func TestNextRequiresTestedConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		// The page already shows step 3, so the answer patches no step: it
		// is HTML, step 3's fields without messages, then the request for a
		// test, both morphed.
		body := html.UnescapeString(plain(t, h, "/next", signals(3, nil), "text/html"))
		fields, ok := strings.CutSuffix(body, notTested)
		if !ok {
			t.Fatalf("untested: answer %q does not end with %s", body, notTested)
		}
		checkFieldsHTML(t, fields, 3, nil, "")

		plain(t, h, "/test", signals(3, nil), "text/html")
		events := post(t, h, "/next", signals(3, map[string]any{"host": " db.example.com ", "port": "5432 "}))
		if len(events) != 2 || events[0].Data != `signals {"step":4}` {
			t.Fatalf("tested: got %+v, want step 4", events)
		}
		checkFields(t, events[1], 3, nil, "")
	})
}

func TestTestConnection(t *testing.T) {
	tests := []struct {
		name     string
		edits    map[string]any
		result   string            // the text of #conn-result
		msgs     map[string]string // the message of each invalid field, if any
		focused  string            // the field that takes focus, if any
		waits    bool              // whether the answer waits for the test
		remember string            // the host:port remembered as tested, if any
	}{
		{name: "reached", result: "Connected to db.example.com:5432.", waits: true, remember: "db.example.com:5432"},
		{name: "reached, trimmed", edits: map[string]any{"host": " db.example.com "}, result: "Connected to db.example.com:5432.", waits: true, remember: "db.example.com:5432"},
		{name: "no such host", edits: map[string]any{"host": "db.invalid"}, result: "Could not reach db.invalid:5432: no such host.", waits: true},
		{name: "refused", edits: map[string]any{"port": "9"}, result: "Could not reach db.example.com:9: connection refused.", waits: true},
		{
			name:    "no host",
			edits:   map[string]any{"host": ""},
			msgs:    map[string]string{"host": "Enter a host name."},
			focused: "host",
		},
		{
			name:    "host with a space, port out of range",
			edits:   map[string]any{"host": "db example", "port": "70000"},
			msgs:    map[string]string{"host": "Host names have no spaces.", "port": "Enter a port from 1 to 65535."},
			focused: "host",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				start := time.Now()
				// The result line is morphed, so it stays the element that
				// announces its changes.
				result := `<p id="conn-result" role="status">` + tt.result + `</p>`
				if tt.msgs == nil {
					// A test that ran answers HTML: the fields without
					// messages, then the result, both morphed.
					body := html.UnescapeString(plain(t, h, "/test", testSignals(tt.edits), "text/html"))
					fields, ok := strings.CutSuffix(body, result)
					if !ok {
						t.Fatalf("answer %q does not end with %s", body, result)
					}
					checkFieldsHTML(t, fields, 3, nil, "")
				} else {
					events := post(t, h, "/test", testSignals(tt.edits))
					if len(events) != 2 {
						t.Fatalf("got %d events, want the fields, then the result: %+v", len(events), events)
					}
					checkFields(t, events[0], 3, tt.msgs, tt.focused)
					if e := events[1]; e.Name != "datastar-patch-elements" || html.UnescapeString(e.Data) != "elements "+result {
						t.Errorf("event 1: %q %q, want %q", e.Name, e.Data, result)
					}
				}
				if took := time.Since(start); tt.waits != (took >= time.Second) {
					t.Errorf("answered after %v, want a wait of 1 s or more: %t", took, tt.waits)
				}
				var tested []string
				if tt.remember != "" {
					tested = []string{tt.remember}
				}
				if got := desk.Snapshot(sess).(map[string]any)["tested"].([]string); strings.Join(got, ",") != strings.Join(tested, ",") {
					t.Errorf("tested %q, want %q", got, tested)
				}
			})
		})
	}
}

func TestTestCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan *httptest.ResponseRecorder)
		go func() { done <- serve(New(base, desk), request(ctx, "POST", "/test", signals(3, nil))) }()
		time.Sleep(500 * time.Millisecond) // within the shortest test
		cancel()
		rec := <-done
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Content-Type") == "text/event-stream" {
			t.Errorf("canceled test = %d %q, want 503 and no stream", rec.Code, rec.Body.String())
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

func TestTestClientGoneAfterResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		rec := serve(New(base, desk), request(newGoneAfterWait(t.Context()), "POST", "/test", signals(3, nil)))
		// The test passed, but the request has ended, so it is answered
		// as one that could not finish: 503, with no result.
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "conn-result") {
			t.Errorf("POST /test = %d %q, want 503 and no result", rec.Code, rec.Body.String())
		}
		if !desk.Tested(sess, "db.example.com", "5432") {
			t.Error("passed test not remembered")
		}
	})
}

func TestCreateClientGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		plain(t, h, "/test", signals(3, nil), "text/html")
		rec := serve(h, request(goneCtx{t.Context()}, "POST", "/create", signals(4, nil)))
		// The workspace is created, but the request has ended, so it is
		// answered as a creation that could not finish: 503, with no done
		// view.
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "wiz-done") {
			t.Errorf("POST /create = %d %q, want 503 and no done view", rec.Code, rec.Body.String())
		}
		if ws := desk.Snapshot(sess).(map[string]any)["workspaces"].([]wizard.Workspace); len(ws) != 1 {
			t.Errorf("created %+v, want the one workspace", ws)
		}
	})
}

func TestCreateOutOfOrder(t *testing.T) {
	tests := []struct {
		name    string
		test    bool // whether the connection is tested first
		signals string
		step    int               // the step the answer shows
		msgs    map[string]string // the message of each invalid field, if any
		focused string            // the field that takes focus, if any
	}{
		{
			name:    "step 1 invalid",
			test:    true,
			signals: signals(4, map[string]any{"workspace": ""}),
			step:    1,
			msgs:    map[string]string{"workspace": "Enter a workspace name."},
			focused: "workspace",
		},
		{
			name:    "step 3 invalid",
			test:    true,
			signals: signals(4, map[string]any{"port": "0"}),
			step:    3,
			msgs:    map[string]string{"port": "Enter a port from 1 to 65535."},
			focused: "port",
		},
		{name: "never tested", signals: signals(4, nil), step: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				if tt.test {
					plain(t, h, "/test", signals(3, nil), "text/html")
				}
				events := post(t, h, "/create", tt.signals)
				if len(events) < 2 || events[0].Data != `signals {"step":`+strconv.Itoa(tt.step)+`}` {
					t.Fatalf("got %+v, want step %d first", events, tt.step)
				}
				checkFields(t, events[1], tt.step, tt.msgs, tt.focused)
				switch {
				case tt.msgs != nil && tt.step == 3 && (len(events) != 3 || events[2].Data != "elements "+emptyResult):
					t.Errorf("got %+v, want %s last", events, emptyResult)
				case tt.msgs != nil && tt.step != 3 && len(events) != 2:
					t.Errorf("got %d events, want 2", len(events))
				case tt.msgs == nil && (len(events) != 3 || events[2].Data != "elements "+notTested):
					t.Errorf("got %+v, want %s last", events, notTested)
				}
				if ws := desk.Snapshot(sess).(map[string]any)["workspaces"].([]wizard.Workspace); len(ws) != 0 {
					t.Errorf("created %+v", ws)
				}
			})
		})
	}
}

func TestCreate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		plain(t, h, "/test", signals(3, nil), "text/html")
		body := plain(t, h, "/create", signals(4, map[string]any{"workspace": " Acme Ops "}), "text/html")
		want := `<div id="wizard" class="wiz-done"><h2>Workspace Acme Ops is ready.</h2><a class="button" href="` + base + `/">Start over</a></div>`
		if body != want {
			t.Fatalf("got %q, want #wizard morphed into %q", body, want)
		}
		if ws := desk.Snapshot(sess).(map[string]any)["workspaces"].([]wizard.Workspace); len(ws) != 1 || ws[0].Workspace != "Acme Ops" {
			t.Errorf("created %+v, want Acme Ops", ws)
		}
	})
}

func TestReloadStartsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		defer desk.Close()
		h := New(base, desk)
		post(t, h, "/next", signals(1, nil))
		if body := plain(t, h, "/next", signals(2, nil), "application/json"); body != `{"step":3}` {
			t.Fatalf("did not reach step 3: %q", body)
		}
		body := html.UnescapeString(serve(h, request(t.Context(), "GET", "/", "")).Body.String())
		if want := `data-signals="{"step":1,"workspace":"","email":""`; !strings.Contains(body, want) {
			t.Errorf("page after reaching step 3 lacks %s", want)
		}
	})
}

func TestBadRequests(t *testing.T) {
	tests := []struct {
		path, signals, want string
	}{
		{"/next", `{step:`, "bad signals"},
		{"/test", `{step:`, "bad signals"},
		{"/create", `{step:`, "bad signals"},
		{"/next", signals(0, nil), "bad step"},
		{"/next", signals(4, nil), "bad step"},
	}
	desk := wizard.NewDesk(clock.System{}, 1)
	defer desk.Close()
	for _, tt := range tests {
		rec := serve(New(base, desk), request(t.Context(), "POST", tt.path, tt.signals))
		if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), tt.want) {
			t.Errorf("POST %s %s = %d %q, want 400 %s", tt.path, tt.signals, rec.Code, rec.Body.String(), tt.want)
		}
	}
}

// TestStreamSetupFailure pins the SDK's answer to a response that cannot
// stream: datastar.NewSSE panics, which chi's Recoverer in cmd/app turns
// into a 500 and a logged stack trace.
func TestStreamSetupFailure(t *testing.T) {
	desk := wizard.NewDesk(clock.System{}, 1)
	defer desk.Close()
	defer func() {
		if recover() == nil {
			t.Error("POST /next on a writer that cannot flush did not panic")
		}
	}()
	New(base, desk).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, request(t.Context(), "POST", "/next", signals(1, nil)))
}

// checkFields fails t unless e morphs the cleared fields of step, when msgs
// is nil, or replaces them with each field's message from msgs, marking
// those fields invalid and focusing focused.
func checkFields(t *testing.T, e sse.Event, step int, msgs map[string]string, focused string) {
	t.Helper()
	if e.Name != "datastar-patch-elements" {
		t.Fatalf("%q, want datastar-patch-elements", e.Name)
	}
	// A failed step is replaced, so its data-init runs again on a second
	// failure; cleared fields are morphed, in the default mode.
	if replaced := strings.HasPrefix(e.Data, "mode replace\n"); replaced != (msgs != nil) {
		t.Errorf("fields of step %d replaced: %t, want %t", step, replaced, msgs != nil)
	}
	checkFieldsHTML(t, elements(t, e.Data), step, msgs, focused)
}

// checkFieldsHTML fails t unless fields is the fields of step, cleared
// when msgs is nil, or else holding each field's message from msgs,
// marking those fields invalid and focusing focused.
func checkFieldsHTML(t *testing.T, fields string, step int, msgs map[string]string, focused string) {
	t.Helper()
	if id := `<div id="step-` + strconv.Itoa(step) + `-fields" class="wiz-fields">`; !strings.HasPrefix(fields, id) {
		t.Fatalf("%.80q, want %s", fields, id)
	}
	for _, f := range stepFields[step] {
		tag, msg := fieldTag(fields, f), msgs[f]
		invalid := strings.Contains(tag, `aria-invalid="true"`) && strings.Contains(tag, `aria-describedby="`+f+`-error"`)
		if invalid != (msg != "") {
			t.Errorf("%s: tag %s, want it marked invalid: %t", f, tag, msg != "")
		}
		if want := `<p id="` + f + `-error" class="wiz-error">` + msg + `</p>`; !strings.Contains(fields, want) {
			t.Errorf("%s: fields lack %s", f, want)
		}
		if has := strings.Contains(tag, focus); has != (f == focused) {
			t.Errorf("%s: tag %s, want %s: %t", f, tag, focus, f == focused)
		}
	}
	if want := min(len(msgs), 1); strings.Count(fields, focus) != want {
		t.Errorf("%s appears %d times, want %d", focus, strings.Count(fields, focus), want)
	}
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

// post posts signals to path on h and returns the events of the stream it
// answered.
func post(t *testing.T, h http.Handler, path, signals string) []sse.Event {
	t.Helper()
	rec := serve(h, request(t.Context(), "POST", path, signals))
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("POST %s = %d %q %.80q, want 200 and a stream", path, rec.Code, ct, rec.Body.String())
	}
	return ssetest.Parse(t, rec.Body.Bytes())
}

// plain posts signals to path on h and returns the body of its answer,
// failing t unless the answer is 200 with contentType and no datastar-mode
// header: Datastar patches text/html as elements, each by its id in the
// default mode, and application/json as signals.
func plain(t *testing.T, h http.Handler, path, signals, contentType string) string {
	t.Helper()
	rec := serve(h, request(t.Context(), "POST", path, signals))
	ct, mode := rec.Header().Get("Content-Type"), rec.Header().Get("datastar-mode")
	if rec.Code != http.StatusOK || !strings.HasPrefix(ct, contentType) || mode != "" {
		t.Fatalf("POST %s = %d %q, mode %q, %.80q, want 200 %s in the default mode", path, rec.Code, ct, mode, rec.Body.String(), contentType)
	}
	return rec.Body.String()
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

// TestStepChangeFocusesHeading checks the two halves of focus after a step
// change. The page's #wizard, on a signal patch that changes step, focuses
// the heading of the step now shown, and each heading takes focus with
// tabindex="-1"; Back changes step in the browser. Every answer that moves
// the wizard to another step patches step, and an answer that keeps the
// step patches none, so focus stays on the control pressed.
func TestStepChangeFocusesHeading(t *testing.T) {
	desk := wizard.NewDesk(clock.System{}, 1)
	defer desk.Close()
	page := html.UnescapeString(serve(New(base, desk), request(t.Context(), "GET", "/", "")).Body.String())
	for _, s := range []string{
		`<div id="wizard" data-on-signal-patch="patch.step && el.querySelector('#step-' + $step + ' h2').focus()">`,
		`<button type="button" class="button" data-on:click="$step = $step - 1">Back</button>`,
	} {
		if !strings.Contains(page, s) {
			t.Errorf("page lacks %s", s)
		}
	}
	for n := 1; n <= wizard.Steps; n++ {
		if h2 := regexp.MustCompile(`<form id="step-` + strconv.Itoa(n) + `"[^>]*><h2 tabindex="-1">`); !h2.MatchString(page) {
			t.Errorf("step %d's heading takes no focus", n)
		}
	}

	tests := []struct {
		name    string
		tested  bool // whether the connection is tested first
		path    string
		signals string
		step    int // the step the answer patches, 0 for none
	}{
		{"Next on step 1", false, "/next", signals(1, nil), 2},
		{"Next on step 2", false, "/next", signals(2, nil), 3},
		{"Next on step 3, tested", true, "/next", signals(3, nil), 4},
		{"Create, untested", false, "/create", signals(4, nil), 3},
		{"Next on step 3, untested", false, "/next", signals(3, nil), 0},
		{"Test", false, "/test", signals(3, nil), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				h := New(base, desk)
				if tt.tested {
					plain(t, h, "/test", signals(3, nil), "text/html")
				}
				rec := serve(h, request(t.Context(), "POST", tt.path, tt.signals))
				if got := stepPatched(t, rec); got != tt.step {
					t.Errorf("POST %s patches step %d, want %d", tt.path, got, tt.step)
				}
			})
		})
	}
}

// stepPatched returns the step that rec's answer patches: from its JSON
// body, or from a signals event of its stream, or 0 when it patches none.
func stepPatched(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %q, want 200", rec.Code, rec.Body.String())
	}
	var data []string
	switch ct := rec.Header().Get("Content-Type"); {
	case strings.HasPrefix(ct, "application/json"):
		data = []string{rec.Body.String()}
	case strings.HasPrefix(ct, "text/event-stream"):
		for _, e := range ssetest.Parse(t, rec.Body.Bytes()) {
			if s, ok := strings.CutPrefix(e.Data, "signals "); ok && e.Name == "datastar-patch-signals" {
				data = append(data, s)
			}
		}
	}
	step := 0
	for _, d := range data {
		var sig struct{ Step int }
		if err := json.Unmarshal([]byte(d), &sig); err != nil {
			t.Fatalf("signals %q: %v", d, err)
		}
		if sig.Step != 0 {
			step = sig.Step
		}
	}
	return step
}
