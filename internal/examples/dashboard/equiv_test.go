package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// served is what one column's handler sent: its page, and the body of its
// stream.
type served struct {
	page   string
	stream []byte
}

// serve runs a column in a bubble of its own, so each column sees the same
// fake times: it builds the handler with newHandler over a fresh feed seeded
// with seed, gets its page, then serves its stream for d.
func serve(t *testing.T, seed uint64, d time.Duration, newHandler func(*metrics.Feed) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, seed, metrics.DefaultSpecs)
		defer feed.Close()
		h := newHandler(feed)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		out.page = rec.Body.String()

		ctx, cancel := context.WithCancel(t.Context())
		rec = httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/stream", nil).WithContext(ctx))
		}()
		time.Sleep(d)
		cancel()
		<-done
		out.stream = rec.Body.Bytes()
	})
	return out
}

func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	d := 3100 * time.Millisecond
	sdk := serve(t, seed, d, func(f *metrics.Feed) http.Handler { return dssdk.New("/x/dashboard/ds-sdk", f) })
	raw := serve(t, seed, d, func(f *metrics.Feed) http.Handler { return dsraw.New("/x/dashboard/ds-raw", f) })

	sdkEvents, err := sse.ParseAll(sdk.stream)
	if err != nil {
		t.Fatalf("ds-sdk stream: %v", err)
	}
	rawEvents, err := sse.ParseAll(raw.stream)
	if err != nil {
		t.Fatalf("ds-raw stream: %v", err)
	}
	// The snapshot, then in 3.1s: queue ×6, orders ×3, p95 ×3, throughput ×3,
	// errors and users.
	if len(sdkEvents) != 18 {
		t.Fatalf("ds-sdk sent %d events, want 18", len(sdkEvents))
	}
	if !reflect.DeepEqual(sdkEvents, rawEvents) {
		t.Errorf("events differ:\nds-sdk %+v\nds-raw %+v", sdkEvents, rawEvents)
	}
	if got := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); got != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
}
