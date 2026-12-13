package wizard

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const sess = session.ID("0123456789abcdef0123456789abcdef")

// signals returns the JSON signals at step of a draft that passes every
// step, with edits applied.
func signals(step int, edits map[string]any) string {
	m := map[string]any{
		"step": step, "workspace": "Acme Ops", "email": "ada@example.com", "timeZone": "UTC",
		"theme": "system", "digest": true, "host": "db.example.com", "port": "5432",
	}
	maps.Copy(m, edits)
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// step is one POST of the sequence both Datastar columns answer, with the
// status it must get.
type step struct {
	name, path, signals string
	status              int
}

// steps covers every kind of answer of /next, /test and /create, and
// malformed requests.
var steps = []step{
	{"next, step 1 invalid", "/next", signals(1, map[string]any{"workspace": ""}), http.StatusOK},
	{"next, step 1", "/next", signals(1, nil), http.StatusOK},
	{"next, step 2", "/next", signals(2, nil), http.StatusOK},
	{"next, step 3 untested", "/next", signals(3, nil), http.StatusOK},
	{"test, host with a space", "/test", signals(3, map[string]any{"host": "db example"}), http.StatusOK},
	{"test, no such host", "/test", signals(3, map[string]any{"host": "db.invalid"}), http.StatusOK},
	{"test, reached", "/test", signals(3, nil), http.StatusOK},
	{"next, step 3", "/next", signals(3, nil), http.StatusOK},
	{"create, step 1 invalid", "/create", signals(4, map[string]any{"email": ""}), http.StatusOK},
	{"create", "/create", signals(4, nil), http.StatusOK},
	{"create, untested", "/create", signals(4, map[string]any{"host": "db2.example.com"}), http.StatusOK},
	{"next, bad step", "/next", signals(4, nil), http.StatusBadRequest},
	{"next, bad signals", "/next", `{step:`, http.StatusBadRequest},
}

// served is what one column's handler sent: the page, then the body of
// each step.
type served struct {
	page  string
	steps [][]byte
}

// serve runs the page and the steps in a bubble against a handler
// newHandler builds over a fresh desk made with seed.
func serve(t *testing.T, seed uint64, newHandler func(*domain.Desk) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		desk := domain.NewDesk(clock.System{}, seed)
		defer desk.Close()
		h := newHandler(desk)
		do := func(method, path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			h.ServeHTTP(rec, r.WithContext(session.With(t.Context(), sess)))
			return rec
		}
		out.page = do("GET", "/", "").Body.String()
		for _, s := range steps {
			rec := do("POST", s.path, s.signals)
			if rec.Code != s.status {
				t.Errorf("%s: POST %s = %d %q, want %d", s.name, s.path, rec.Code, rec.Body.String(), s.status)
			}
			out.steps = append(out.steps, rec.Body.Bytes())
		}
	})
	return out
}

func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(d *domain.Desk) http.Handler { return dssdk.New("/x/wizard/ds-sdk", d) })
	raw := serve(t, seed, func(d *domain.Desk) http.Handler { return dsraw.New("/x/wizard/ds-raw", d) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	for i, s := range steps {
		if s.status != http.StatusOK {
			// Each column's answer quotes its own JSON reader's error.
			for _, b := range [][]byte{sdk.steps[i], raw.steps[i]} {
				if !strings.HasPrefix(string(b), "bad s") {
					t.Errorf("%s: answer %q, want bad signals or bad step", s.name, b)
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
