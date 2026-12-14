package hx

import (
	"html"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
)

// TestUserIDNotANumber sends each request about a user to an ID that is no
// number: each is answered as for a user that no longer exists, with the
// table and a message, never an error.
func TestUserIDNotANumber(t *testing.T) {
	tests := []struct {
		method, path, body string
	}{
		{"GET", "/users/abc/edit", ""},
		{"GET", "/users/abc", ""},
		{"PUT", "/users/abc", "name=Ada+Quill&email=ada.quill%40example.com&role=admin"},
		{"DELETE", "/users/abc", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				rec := serve(New(base, store), request(t.Context(), tt.method, tt.path, tt.body))
				got := html.UnescapeString(rec.Body.String())
				if rec.Code != http.StatusOK || !strings.Contains(got, gone) {
					t.Errorf("got %d %.80q, want 200 with the table and %q", rec.Code, got, gone)
				}
			})
		})
	}
}
