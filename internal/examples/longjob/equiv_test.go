package longjob

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// served is what one column's handler sent for one job: the answer to its
// start, the page while the job ran, and the body of its watch.
type served struct {
	start answer
	page  string
	watch []byte
}

// answer is the status, Content-Type and body of a response that is not a
// stream.
type answer struct {
	status      int
	contentType string
	body        string
}

// serve runs a column in a bubble of its own, so each column sees the same
// fake times: it builds the handler with newHandler over a fresh runner
// seeded with seed, starts a job with signals in one session, gets the page,
// then watches the job until it ends.
func serve(t *testing.T, seed uint64, signals string, newHandler func(*jobs.Runner) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, seed)
		defer runner.Close()
		h := newHandler(runner)
		ctx := session.With(t.Context(), "0123456789abcdef0123456789abcdef")
		do := func(method, path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body)))
			return rec
		}
		rec := do("POST", "/start", signals)
		out.start = answer{rec.Code, rec.Header().Get("Content-Type"), rec.Body.String()}
		out.page = do("GET", "/", "").Body.String()
		out.watch = do("GET", "/watch", "").Body.Bytes()
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs one job in both Datastar columns: the
// start must answer with the same status, Content-Type and body, the watch
// with the same events, and the page must be the same, once the column's
// name is set aside.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	const signals = `{"failAt":12}`
	sdk := serve(t, seed, signals, func(r *jobs.Runner) http.Handler { return dssdk.New("/x/longjob/ds-sdk", r) })
	raw := serve(t, seed, signals, func(r *jobs.Runner) http.Handler { return dsraw.New("/x/longjob/ds-raw", r) })

	rawStart := raw.start
	rawStart.body = strings.ReplaceAll(rawStart.body, "ds-raw", "ds-sdk")
	if rawStart != sdk.start {
		t.Errorf("starts differ beyond the column name:\nds-sdk %+v\nds-raw %+v", sdk.start, raw.start)
	}
	if !strings.HasPrefix(sdk.start.contentType, "text/html") {
		t.Errorf("start answered %q, want text/html", sdk.start.contentType)
	}

	s := ssetest.Parse(t, sdk.watch)
	r := ssetest.Parse(t, raw.watch)
	// The watch: the current panel, steps 1 to 11, then the failure at 12.
	if n := len(s); n != 13 {
		t.Fatalf("ds-sdk watch sent %d events, want 13", n)
	}
	if last := s[12].Data; !strings.Contains(last, "failed") {
		t.Errorf("ds-sdk watch ended with %q, want a failed panel", last)
	}
	for i := range r {
		r[i].Data = strings.ReplaceAll(r[i].Data, "ds-raw", "ds-sdk")
	}
	if !reflect.DeepEqual(s, r) {
		t.Errorf("watch events differ beyond the column name:\nds-sdk %+v\nds-raw %+v", s, r)
	}
	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
}
