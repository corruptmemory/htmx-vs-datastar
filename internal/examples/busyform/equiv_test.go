package busyform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const sess = session.ID("0123456789abcdef0123456789abcdef")

// step is one POST /save of the sequence both Datastar columns answer, with
// the status it must get.
type step struct {
	name, signals string
	status        int
}

// steps covers every answer of /save: each kind of validation error, a
// save, a second save, and malformed signals.
var steps = []step{
	{"every field invalid", `{"name":"","email":"x","plan":"","seats":"0"}`, http.StatusOK},
	{"seats invalid", `{"name":"Mara Quill","email":"mara@example.com","plan":"team","seats":"abc"}`, http.StatusOK},
	{"saved", `{"name":"Mara Quill","email":"mara@example.com","plan":"team","seats":"12"}`, http.StatusOK},
	{"email taken", `{"name":"Ada Brook","email":"mara@example.com","plan":"starter","seats":"3"}`, http.StatusOK},
	{"saved again", `{"name":"Ada Brook","email":"ada@example.com","plan":"business","seats":"40"}`, http.StatusOK},
	{"bad signals", `{name:`, http.StatusBadRequest},
}

// served is what one column's handler sent: the page, then the body of
// each step.
type served struct {
	page  string
	steps [][]byte
}

// serve runs the page and the steps in a bubble against a handler
// newHandler builds over a fresh desk made with seed.
func serve(t *testing.T, seed uint64, newHandler func(*customers.Desk) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, seed)
		defer desk.Close()
		h := newHandler(desk)
		do := func(method, path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			h.ServeHTTP(rec, r.WithContext(session.With(t.Context(), sess)))
			return rec
		}
		for _, s := range steps {
			rec := do("POST", "/save", s.signals)
			if rec.Code != s.status {
				t.Errorf("%s: POST /save = %d %q, want %d", s.name, rec.Code, rec.Body.String(), s.status)
			}
			out.steps = append(out.steps, rec.Body.Bytes())
		}
		out.page = do("GET", "/", "").Body.String()
	})
	return out
}

func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(d *customers.Desk) http.Handler { return dssdk.New("/x/busyform/ds-sdk", d) })
	raw := serve(t, seed, func(d *customers.Desk) http.Handler { return dsraw.New("/x/busyform/ds-raw", d) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	if !strings.Contains(sdk.page, "Ada Brook (ada@example.com)") || !strings.Contains(sdk.page, "Mara Quill (mara@example.com)") {
		t.Errorf("page after the steps does not list both customers: %s", sdk.page)
	}
	for i, s := range steps {
		if s.status != http.StatusOK {
			// Each column's answer quotes its own JSON reader's error.
			for _, b := range [][]byte{sdk.steps[i], raw.steps[i]} {
				if !strings.HasPrefix(string(b), "bad signals: ") {
					t.Errorf("%s: answer %q, want bad signals", s.name, b)
				}
			}
			continue
		}
		se := ssetest.Parse(t, sdk.steps[i])
		re := ssetest.Parse(t, raw.steps[i])
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", s.name)
		}
		if se, re := strings.ReplaceAll(eventsText(se), "ds-sdk", "ds-raw"), eventsText(re); se != re {
			t.Errorf("%s: events differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, se, re)
		}
	}
}

// eventsText returns events as text, one name and data per line, for
// comparing.
func eventsText(events []sse.Event) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString(e.Name + " " + e.Data + "\n")
	}
	return b.String()
}
