package dsraw

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestStreamFailureLogged breaks the stream after its headers: one log line
// names the example, column and path, and none when the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	b := newBook(t)
	ssetest.CheckStreamFailure(t, New(base, b), func(ctx context.Context) *http.Request {
		return httptest.NewRequestWithContext(ctx, "GET", "/series?datastar="+url.QueryEscape(`{"from":"`+day(b, 10)+`","to":"`+day(b, 39)+`"}`), nil)
	}, "chart", "ds-raw", "/series")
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
