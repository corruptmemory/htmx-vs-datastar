package dsraw

import (
	"html"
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
		{"PUT", "/users/abc", `{"edit":{"uabc":{"name":"Ada Quill","email":"ada.quill@example.com","role":"admin"}}}`},
		{"DELETE", "/users/abc", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				events := stream(t, New(base, store), tt.method, tt.path, tt.body)
				if len(events) != 2 {
					t.Fatalf("got %d events, want 2: %+v", len(events), events)
				}
				if d := html.UnescapeString(events[1].Data); !strings.Contains(d, gone) {
					t.Errorf("got %.80q, want the table with %q", d, gone)
				}
			})
		})
	}
}
