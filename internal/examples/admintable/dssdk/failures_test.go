package dssdk

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestStreamFailureLogged breaks the stream of each route that patches after
// its headers: one log line names the example, column and path, and none when
// the client has gone.
func TestStreamFailureLogged(t *testing.T) {
	tests := []struct {
		method, path, body string
	}{
		{"GET", "/rows", ""},
		{"GET", "/rows?back=1", ""},
		{"GET", "/users/5/edit", ""},
		{"GET", "/users/5", ""},
		{"GET", "/users/99999/edit", ""}, // gone: the table with a message
		{"PUT", "/users/5", `{"edit":{"u5":{"name":"A","email":"a@example.com","role":"admin"}}}`},
		{"DELETE", "/users/5", ""},
		{"POST", "/bulk/activate", `{"selected":{"u3":true}}`},
		{"POST", "/bulk/activate", `{}`}, // none selected: the table with a message
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				ssetest.CheckStreamFailure(t, New(base, store), func(ctx context.Context) *http.Request {
					return request(ctx, tt.method, tt.path, tt.body)
				}, "admintable", "ds-sdk", strings.SplitN(tt.path, "?", 2)[0])
			})
		})
	}
}
