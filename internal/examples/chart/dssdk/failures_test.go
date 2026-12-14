package dssdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestWriteFailureLogged breaks the answer's write, for a good range and a
// range error: one log line names the example, column and path, and none
// when the client has gone.
func TestWriteFailureLogged(t *testing.T) {
	b := newBook(t)
	buf := ssetest.CaptureLog(t)
	for _, signals := range []string{
		`{"from":"` + day(b, 10) + `","to":"` + day(b, 39) + `"}`,
		`{"from":"` + day(b, 39) + `","to":"` + day(b, 10) + `"}`,
	} {
		path := "/series?datastar=" + url.QueryEscape(signals)
		buf.Reset()
		New(base, b).ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if n := strings.Count(buf.String(), "\n"); n != 1 || !strings.Contains(buf.String(), "chart ds-sdk /series") {
			t.Errorf("%s, live context: log %q, want one line naming chart ds-sdk /series", signals, buf.String())
		}
		buf.Reset()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		New(base, b).ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(ctx, "GET", path, nil))
		if buf.Len() != 0 {
			t.Errorf("%s, canceled context: log %q, want none", signals, buf.String())
		}
	}
}

// TestClosedBook asks a closed book for figures with a live request: the book
// holds the same figures after Close, so both routes answer as before.
func TestClosedBook(t *testing.T) {
	b := newBook(t)
	b.Close()
	h := New(base, b)
	for _, path := range []string{"/", "/series?datastar=" + url.QueryEscape(`{"from":"`+day(b, 10)+`","to":"`+day(b, 39)+`"}`)} {
		if rec := serve(h, httptest.NewRequestWithContext(t.Context(), "GET", path, nil)); rec.Code != http.StatusOK {
			t.Errorf("GET %s on a closed book = %d %.80q, want 200", path, rec.Code, rec.Body.String())
		}
	}
}
