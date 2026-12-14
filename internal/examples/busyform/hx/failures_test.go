package hx

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
)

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
