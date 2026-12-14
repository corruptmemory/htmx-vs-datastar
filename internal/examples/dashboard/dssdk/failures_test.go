package dssdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestStreamFailureLogged breaks the stream after its headers: one log line
// names the example, column and path, and none when the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		defer feed.Close()
		ssetest.CheckStreamFailure(t, New(base, feed), func(ctx context.Context) *http.Request {
			return httptest.NewRequestWithContext(ctx, "GET", "/stream", nil)
		}, "dashboard", "ds-sdk", "/stream")
	})
}

// TestStreamOnClosedFeed opens the stream of a closed feed: it sends the
// snapshot and ends by itself, without waiting for the request to end.
func TestStreamOnClosedFeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		feed.Close()
		rec, ended := ssetest.EndsUnaided(t, New(base, feed), httptest.NewRequestWithContext(t.Context(), "GET", "/stream", nil))
		if !ended {
			t.Fatal("the stream of a closed feed stays open")
		}
		if rec.Code != http.StatusOK {
			t.Errorf("GET /stream = %d, want 200", rec.Code)
		}
	})
}
