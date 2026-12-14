package dsraw

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestStreamFailureLogged breaks the stream of each route that patches after
// its headers: one log line names the example, column and path, and none when
// the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	tests := []struct {
		name, path, body string
	}{
		{"next, invalid", "/next", signals(1, map[string]any{"workspace": ""})},
		{"next, valid", "/next", signals(1, nil)},
		{"test, invalid", "/test", signals(3, map[string]any{"host": ""})},
		{"create, invalid", "/create", signals(3, map[string]any{"workspace": ""})},
		{"create, untested", "/create", signals(3, nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				defer desk.Close()
				ssetest.CheckStreamFailure(t, New(base, desk), func(ctx context.Context) *http.Request {
					return request(ctx, "POST", tt.path, tt.body)
				}, "wizard", "ds-raw", tt.path)
			})
		})
	}
}

// TestClosedDesk sends each action that calls the desk to a closed desk with
// a draft that passes, with a live request: every answer is 503, which comes
// from the desk's ErrClosed, never the next step or a request for a test.
func TestClosedDesk(t *testing.T) {
	tests := []struct {
		name, path string
		step       int
	}{
		{"next from step 3", "/next", 3},
		{"test", "/test", 3},
		{"create", "/create", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := wizard.NewDesk(clock.System{}, 1)
				desk.Close()
				rec := serve(New(base, desk), request(t.Context(), "POST", tt.path, signals(tt.step, nil)))
				if rec.Code != http.StatusServiceUnavailable {
					t.Errorf("POST %s on a closed desk = %d %.80q, want 503", tt.path, rec.Code, rec.Body.String())
				}
			})
		})
	}
}
