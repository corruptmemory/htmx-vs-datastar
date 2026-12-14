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
// status and Content-Type its answer must have.
type step struct {
	name, path, signals string
	status              int
	contentType         string
}

// The Content-Types of the steps' answers.
const (
	stream   = "text/event-stream"
	htmlBody = "text/html"
	jsonBody = "application/json"
	textBody = "text/plain"
)

// steps covers every kind of answer of /next, /test and /create, and
// malformed requests.
var steps = []step{
	{"next, step 1 invalid", "/next", signals(1, map[string]any{"workspace": ""}), http.StatusOK, stream},
	{"next, step 1", "/next", signals(1, nil), http.StatusOK, stream},
	{"next, step 2", "/next", signals(2, nil), http.StatusOK, jsonBody},
	{"next, step 3 untested", "/next", signals(3, nil), http.StatusOK, htmlBody},
	{"test, host with a space", "/test", signals(3, map[string]any{"host": "db example"}), http.StatusOK, stream},
	{"test, no such host", "/test", signals(3, map[string]any{"host": "db.invalid"}), http.StatusOK, htmlBody},
	{"test, reached", "/test", signals(3, nil), http.StatusOK, htmlBody},
	{"next, step 3", "/next", signals(3, nil), http.StatusOK, stream},
	{"create, step 1 invalid", "/create", signals(4, map[string]any{"email": ""}), http.StatusOK, stream},
	{"create", "/create", signals(4, nil), http.StatusOK, htmlBody},
	{"create, untested", "/create", signals(4, map[string]any{"host": "db2.example.com"}), http.StatusOK, stream},
	{"next, bad step", "/next", signals(4, nil), http.StatusBadRequest, textBody},
	{"next, bad signals", "/next", `{step:`, http.StatusBadRequest, textBody},
}

// served is what one column's handler sent: the page, then the answer to
// each step.
type served struct {
	page  string
	steps []answer
}

// answer is the Content-Type and body of one step's answer.
type answer struct {
	contentType string
	body        []byte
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
			ct := rec.Header().Get("Content-Type")
			if rec.Code != s.status || !strings.HasPrefix(ct, s.contentType) {
				t.Errorf("%s: POST %s = %d %q %q, want %d %s", s.name, s.path, rec.Code, ct, rec.Body.String(), s.status, s.contentType)
			}
			out.steps = append(out.steps, answer{ct, rec.Body.Bytes()})
		}
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the page and the steps in both Datastar
// columns: each answer must have the same status and Content-Type, a
// stream the same events and any other answer to a good request the same
// body, beyond the column's name.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(d *domain.Desk) http.Handler { return dssdk.New("/x/wizard/ds-sdk", d) })
	raw := serve(t, seed, func(d *domain.Desk) http.Handler { return dsraw.New("/x/wizard/ds-raw", d) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	for i, s := range steps {
		sa, ra := sdk.steps[i], raw.steps[i]
		if sa.contentType != ra.contentType {
			t.Errorf("%s: Content-Type ds-sdk %q, ds-raw %q", s.name, sa.contentType, ra.contentType)
		}
		switch s.contentType {
		case textBody:
			// Each column's answer quotes its own JSON reader's error.
			for _, b := range [][]byte{sa.body, ra.body} {
				if !strings.HasPrefix(string(b), "bad s") {
					t.Errorf("%s: answer %q, want bad signals or bad step", s.name, b)
				}
			}
		case stream:
			se := ssetest.Parse(t, sa.body)
			re := ssetest.Parse(t, ra.body)
			if len(se) == 0 {
				t.Errorf("%s: ds-sdk sent no events", s.name)
			}
			if se, re := strings.ReplaceAll(eventsText(se), "ds-sdk", "ds-raw"), eventsText(re); se != re {
				t.Errorf("%s: events differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, se, re)
			}
		default:
			if sb := strings.ReplaceAll(string(sa.body), "ds-sdk", "ds-raw"); sb != string(ra.body) {
				t.Errorf("%s: bodies differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, sa.body, ra.body)
			}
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
