package dssdk

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/uploadtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestWatchFailureLogged breaks the stream at its first event, the panel
// with no job, and at a later update of a running job, after the panel and
// one update: each time one log line names the example, column and path, and
// none when the client has gone.
func TestWatchFailureLogged(t *testing.T) {
	tests := []struct {
		name  string
		start bool // whether a job runs before the stream opens
		sent  int  // the events sent before the stream breaks
	}{
		{"panel", false, 0},
		{"later update", true, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				if tt.start {
					if _, err := runner.Start(sess, jobs.Spec{Steps: jobs.DefaultSteps}); err != nil {
						t.Fatal(err)
					}
				}
				ssetest.CheckStreamFailureAfter(t, New(base, runner, 1), tt.sent, func(ctx context.Context) *http.Request {
					return request(ctx, "GET", "/watch", "")
				}, "upload", "ds-sdk", "/watch")
			})
		})
	}
}

// TestClosedRunner sends each action to a closed runner, with a live
// request: every answer is 503, which comes from the runner's ErrClosed.
func TestClosedRunner(t *testing.T) {
	tests := []struct {
		name string
		req  func() *http.Request
	}{
		{"upload", func() *http.Request {
			return uploadtest.Request(t.Context(), sess, uploadtest.File("customers-200.csv", uploads.Generate(1, 200)))
		}},
		{"cancel", func() *http.Request { return request(t.Context(), "POST", "/cancel", "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := jobs.NewRunner(clock.System{}, 1)
			runner.Close()
			if rec := serve(New(base, runner, 1), tt.req()); rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s on a closed runner = %d %.80q, want 503", tt.name, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestWatchClosedRunner opens the stream of a closed runner: it sends the
// panel and ends by itself, without waiting for the request to end.
func TestWatchClosedRunner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		runner.Close()
		rec, ended := ssetest.EndsUnaided(t, New(base, runner, 1), request(t.Context(), "GET", "/watch", ""))
		if !ended {
			t.Fatal("the stream of a closed runner stays open")
		}
		if rec.Code != http.StatusOK {
			t.Errorf("GET /watch = %d, want 200", rec.Code)
		}
	})
}
