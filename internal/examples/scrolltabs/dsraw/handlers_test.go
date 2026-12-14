package dsraw

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/scrolltest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// base is where the tests serve the handler.
const base = "/x/scrolltabs/ds-raw"

func TestPage(t *testing.T) {
	scrolltest.CheckDatastarPage(t, New(base, scrolltest.Catalog()), base)
}

func TestLoads(t *testing.T) {
	scrolltest.CheckDatastarLoads(t, New(base, scrolltest.Catalog()), base)
}

func TestHandMade(t *testing.T) {
	scrolltest.CheckHandMade(t, New(base, scrolltest.Catalog()))
}

// TestStreamFailureLogged breaks a load's stream at its first event and
// after it, for a load with rows and one at the end: one log line names the
// example, column and path, and none when the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	for _, l := range scrolltest.Loads() {
		for _, after := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s, after %d events", l.Name, after), func(t *testing.T) {
				ssetest.CheckStreamFailureAfter(t, New(base, scrolltest.Catalog()), after, func(ctx context.Context) *http.Request {
					return httptest.NewRequestWithContext(ctx, "GET", l.Path(), nil)
				}, "scrolltabs", "ds-raw", "/rows/"+l.Category)
			})
		}
	}
}

// TestPageWriteFailureLogged breaks the page's write: one log line names the
// example, column and path, and none when the client has gone.
func TestPageWriteFailureLogged(t *testing.T) {
	buf := ssetest.CaptureLog(t)
	h := New(base, scrolltest.Catalog())
	h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
	if got := buf.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "scrolltabs ds-raw /:") {
		t.Errorf("live context: log %q, want one line naming scrolltabs ds-raw /", got)
	}
	buf.Reset()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(ctx, "GET", "/", nil))
	if buf.Len() != 0 {
		t.Errorf("canceled context: log %q, want none", buf.String())
	}
}
