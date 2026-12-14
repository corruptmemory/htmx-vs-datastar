package dsraw

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestStreamFailureLogged breaks the stream after its headers, for a draft
// that fails and one that saves: one log line names the example, column and
// path, and none when the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	tests := []struct {
		name, body string
	}{
		{"invalid", `{}`},
		{"saved", valid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := customers.NewDesk(clock.System{}, 1)
				defer desk.Close()
				ssetest.CheckStreamFailure(t, New(base, desk), func(ctx context.Context) *http.Request {
					return request(ctx, "POST", "/save", tt.body)
				}, "busyform", "ds-raw", "/save")
			})
		})
	}
}

// TestClosedDesk saves a draft that would save on a closed desk, with a live
// request: the answer is 503, which comes from the desk's ErrClosed, and no
// stream starts.
func TestClosedDesk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := customers.NewDesk(clock.System{}, 1)
		desk.Close()
		rec := serve(New(base, desk), request(t.Context(), "POST", "/save", valid))
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Content-Type") == "text/event-stream" {
			t.Errorf("POST /save on a closed desk = %d %.80q, want 503 and no stream", rec.Code, rec.Body.String())
		}
	})
}
