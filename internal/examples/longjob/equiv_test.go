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
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// served is what one column's handler sent for one job: the body of its
// start, the page while the job ran, and the body of its watch.
type served struct {
	start []byte
	page  string
	watch []byte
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
		out.start = do("POST", "/start", signals).Body.Bytes()
		out.page = do("GET", "/", "").Body.String()
		out.watch = do("GET", "/watch", "").Body.Bytes()
	})
	return out
}

// events returns the events of each named body.
func events(t *testing.T, bodies map[string][]byte) map[string][]sse.Event {
	t.Helper()
	out := map[string][]sse.Event{}
	for name, b := range bodies {
		evs, err := sse.ParseAll(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[name] = evs
	}
	return out
}

func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	const signals = `{"failAt":12}`
	sdk := serve(t, seed, signals, func(r *jobs.Runner) http.Handler { return dssdk.New("/x/longjob/ds-sdk", r) })
	raw := serve(t, seed, signals, func(r *jobs.Runner) http.Handler { return dsraw.New("/x/longjob/ds-raw", r) })

	got := events(t, map[string][]byte{
		"ds-sdk start": sdk.start, "ds-sdk watch": sdk.watch,
		"ds-raw start": raw.start, "ds-raw watch": raw.watch,
	})
	// The watch: the current panel, steps 1 to 11, then the failure at 12.
	if n := len(got["ds-sdk watch"]); n != 13 {
		t.Fatalf("ds-sdk watch sent %d events, want 13", n)
	}
	if last := got["ds-sdk watch"][12].Data; !strings.Contains(last, "failed") {
		t.Errorf("ds-sdk watch ended with %q, want a failed panel", last)
	}
	for _, part := range []string{"start", "watch"} {
		s := got["ds-sdk "+part]
		r := got["ds-raw "+part]
		for i := range r {
			r[i].Data = strings.ReplaceAll(r[i].Data, "ds-raw", "ds-sdk")
		}
		if !reflect.DeepEqual(s, r) {
			t.Errorf("%s events differ beyond the column name:\nds-sdk %+v\nds-raw %+v", part, s, r)
		}
	}
	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
}
