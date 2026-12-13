package lab

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// kill posts /lab/kill/demo for sess and returns the number killed.
func (tl *testLab) kill(t *testing.T, sess session.ID) int {
	t.Helper()
	rec := tl.serve(newRequest(t.Context(), http.MethodPost, "/lab/kill/demo", nil, sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /lab/kill/demo = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("POST /lab/kill/demo Content-Type = %q, want application/json", ct)
	}
	var body struct {
		Killed *int `json:"killed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Killed == nil {
		t.Fatalf("POST /lab/kill/demo body %q, want {\"killed\": n} (%v)", rec.Body, err)
	}
	return *body.Killed
}

func TestKill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		causes := make(chan error, 1)
		tl := newTestLab(t, Config{}, func(Column) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
				causes <- context.Cause(r.Context())
			})
		})

		panicked := make(chan any, 1)
		go func() {
			defer func() { panicked <- recover() }()
			tl.serve(newRequest(t.Context(), http.MethodGet, "/x/demo/ds-sdk/stream", nil, sess1))
		}()
		stream := openStream(t, tl, sess1, 1024)
		synctest.Wait()

		if n := tl.kill(t, sess2); n != 0 {
			t.Errorf("kill for another session = %d, want 0", n)
		}
		synctest.Wait()
		if len(panicked) != 0 {
			t.Fatalf("the pane request ended on another session's kill")
		}

		if n := tl.kill(t, sess1); n != 1 {
			t.Errorf("kill = %d, want 1: the pane request, not the lab stream", n)
		}
		if cause := <-causes; !errors.Is(cause, ErrKilled) {
			t.Errorf("handler's context cause = %v, want ErrKilled", cause)
		}
		if p := <-panicked; p != http.ErrAbortHandler {
			t.Errorf("chain panicked with %v, want http.ErrAbortHandler", p)
		}
		if n := tl.kill(t, sess1); n != 0 {
			t.Errorf("second kill = %d, want 0", n)
		}

		synctest.Wait()
		select {
		case <-stream.done:
			t.Errorf("the lab stream ended on a kill")
		default:
		}
		stream.end()
		<-stream.done
	})
}

func TestKillAfterHandlerReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tl := newTestLab(t, Config{}, nil)
		rec := httptest.NewRecorder()
		tl.router.ServeHTTP(rec, newRequest(t.Context(), http.MethodGet, "/x/demo/htmx/", nil, sess1))
		if rec.Code != http.StatusOK {
			t.Fatalf("pane request = %d, want 200", rec.Code)
		}
		if n := tl.kill(t, sess1); n != 0 {
			t.Errorf("kill after the request ended = %d, want 0", n)
		}
	})
}
