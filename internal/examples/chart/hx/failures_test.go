package hx

import (
	"net/http"
	"net/url"
	"testing"
)

// TestClosedBook asks a closed book for figures: the book holds the same
// figures after Close, so both routes answer as before.
func TestClosedBook(t *testing.T) {
	b := newBook(t)
	b.Close()
	h := New(base, b)
	for _, path := range []string{"/", "/series?" + url.Values{"from": {day(b, 10)}, "to": {day(b, 39)}}.Encode()} {
		if rec := serve(h, path); rec.Code != http.StatusOK {
			t.Errorf("GET %s on a closed book = %d %.80q, want 200", path, rec.Code, rec.Body.String())
		}
	}
}
