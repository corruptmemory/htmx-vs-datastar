package hx

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
)

// TestHXClosedDeskTest posts a connection test to a closed desk, with a live
// request: the answer is 503, which comes from the desk's ErrClosed.
func TestHXClosedDeskTest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := wizard.NewDesk(clock.System{}, 1)
		desk.Close()
		rec := serve(New(base, desk), request(t.Context(), "POST", "/test", valid[3]))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("POST /test on a closed desk = %d %.80q, want 503", rec.Code, rec.Body.String())
		}
	})
}
