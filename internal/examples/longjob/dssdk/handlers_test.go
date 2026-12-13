package dssdk

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const (
	base = "/x/longjob/ds-sdk"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	// watchInit is the attribute of a running panel that opens its stream.
	watchInit = `data-init="@get('` + base + `/watch')"`
)

func TestPageRenders(t *testing.T) {
	tests := []struct {
		name    string
		start   string        // the signals of a job started first, or "" for none
		wait    time.Duration // how long the job runs before the page is got
		present []string
		absent  []string
	}{
		{
			name:    "no job",
			present: []string{`data-signals="{failAt: 0}"`, "No job yet", `data-bind:fail-at`, `data-on:click="@post('` + base + `/start')"`},
			absent:  []string{"/watch"},
		},
		{
			name:    "running",
			start:   `{"failAt":0}`,
			present: []string{`data-signals="{failAt: 0}"`, watchInit, `<progress max="20" value="0">`, `data-on:click="@post('` + base + `/cancel')"`},
			absent:  []string{"No job yet", "/start"},
		},
		{
			name:    "running, set to fail",
			start:   `{"failAt":12}`,
			present: []string{`data-signals="{failAt: 12}"`, watchInit},
			absent:  []string{"No job yet", "/start"},
		},
		{
			name:    "failed",
			start:   `{"failAt":5}`,
			wait:    time.Minute,
			present: []string{`data-signals="{failAt: 5}"`, "failed", "Start again", `data-bind:fail-at`},
			absent:  []string{"/watch"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				h := New(base, runner)
				if tt.start != "" {
					serve(h, request(t.Context(), "POST", "/start", tt.start))
					time.Sleep(tt.wait)
				}
				rec := serve(h, request(t.Context(), "GET", "/", ""))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET / = %d, want 200", rec.Code)
				}
				body := html.UnescapeString(rec.Body.String())
				for _, s := range tt.present {
					if !strings.Contains(body, s) {
						t.Errorf("page lacks %q", s)
					}
				}
				for _, s := range tt.absent {
					if strings.Contains(body, s) {
						t.Errorf("page has %q", s)
					}
				}
			})
		})
	}
}

func TestStartGivesRunningPanel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		rec := serve(New(base, runner), request(t.Context(), "POST", "/start", `{"failAt":0}`))
		body := htmlAnswer(t, rec)
		if !strings.HasPrefix(body, `<section id="job"`) {
			t.Errorf("body %q, want the panel", body)
		}
		if !strings.Contains(html.UnescapeString(body), watchInit) {
			t.Errorf("body %q lacks %s", body, watchInit)
		}
		if job, ok := runner.Current(sess); !ok || job.Finished() {
			t.Errorf("after start: job %+v, %v; want a running job", job, ok)
		}
	})
}

func TestWatchStreamsUntilDone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", `{"failAt":0}`))
		// The watch ends by itself once the job has finished.
		events := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		// The current panel, then one for each of the 20 steps.
		if len(events) != 21 {
			t.Fatalf("got %d events, want 21", len(events))
		}
		for i, e := range events {
			if e.Name != "datastar-patch-elements" || !strings.HasPrefix(e.Data, `elements <section id="job"`) {
				t.Errorf("event %d: %q %q, want a patch of the panel", i, e.Name, e.Data)
			}
		}
		last := events[len(events)-1].Data
		if !strings.Contains(last, "succeeded") {
			t.Errorf("last event %q lacks succeeded", last)
		}
		if strings.Contains(last, "/watch") {
			t.Errorf("last event %q still opens the stream", last)
		}
	})
}

func TestStartBadSignals(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		prefix string
	}{
		{"malformed", `{failAt:`, "bad signals"},
		{"out of range", `{"failAt":99}`, "failAt must be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				rec := serve(New(base, runner), request(t.Context(), "POST", "/start", tt.body))
				if rec.Code != http.StatusBadRequest {
					t.Errorf("POST /start %s = %d, want 400", tt.body, rec.Code)
				}
				if !strings.HasPrefix(rec.Body.String(), tt.prefix) {
					t.Errorf("body %q, want it to start %q", rec.Body.String(), tt.prefix)
				}
				if _, ok := runner.Current(sess); ok {
					t.Error("a job started")
				}
			})
		})
	}
}

func TestStartWhileRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", `{"failAt":0}`))
		body := htmlAnswer(t, serve(h, request(t.Context(), "POST", "/start", `{"failAt":0}`)))
		if !strings.HasPrefix(body, `<section id="job"`) || !strings.Contains(body, "A job is already running.") {
			t.Errorf("body %q, want the panel with the busy message", body)
		}
		if job, _ := runner.Current(sess); job.ID != "job-1" {
			t.Errorf("current job %q, want job-1", job.ID)
		}
	})
}

func TestCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", `{"failAt":0}`))
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, request(t.Context(), "GET", "/watch", ""))
		}()
		time.Sleep(time.Second)
		if code := serve(h, request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("POST /cancel = %d, want 204", code)
		}
		<-done
		events := ssetest.Parse(t, rec.Body.Bytes())
		if len(events) == 0 {
			t.Fatal("the watch sent no events")
		}
		if last := events[len(events)-1].Data; !strings.Contains(last, "canceled") || strings.Contains(last, "/watch") {
			t.Errorf("last event %q, want a canceled panel that does not open the stream", last)
		}

		before, _ := runner.Current(sess)
		if code := serve(h, request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("second POST /cancel = %d, want 204", code)
		}
		if after, _ := runner.Current(sess); !reflect.DeepEqual(after, before) {
			t.Errorf("second cancel changed the job:\nbefore %+v\nafter  %+v", before, after)
		}
	})
}

func TestCancelWithoutJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		if code := serve(New(base, runner), request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("POST /cancel = %d, want 204", code)
		}
	})
}

func TestWatchWithoutJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		events := ssetest.Parse(t, serve(New(base, runner), request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		if len(events) != 1 || !strings.Contains(events[0].Data, "No job yet") {
			t.Errorf("got %+v, want one event with No job yet", events)
		}
	})
}

func TestStreamReleasesOnDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", `{"failAt":0}`))
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(httptest.NewRecorder(), request(ctx, "GET", "/watch", ""))
		}()
		synctest.Wait()
		if n := runner.Subscribers(sess); n != 1 {
			t.Fatalf("while watching: %d subscribers, want 1", n)
		}
		cancel()
		<-done
		if n := runner.Subscribers(sess); n != 0 {
			t.Errorf("after the request ended: %d subscribers, want 0", n)
		}
		if job, _ := runner.Current(sess); job.Finished() {
			t.Errorf("job %s: a dropped watch must not end it", job.Status)
		}
	})
}

// TestStreamSetupFailure pins the SDK's answer to a watch that cannot
// stream: datastar.NewSSE panics. In this app chi's Recoverer, which
// cmd/app installs on every route, recovers the panic and answers 500;
// without such a middleware net/http recovers it and resets the HTTP/2
// stream or closes the HTTP/1 connection.
func TestStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		func() {
			defer func() {
				if recover() == nil {
					t.Error("GET /watch on a writer that cannot flush did not panic")
				}
			}()
			New(base, runner).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, request(t.Context(), "GET", "/watch", ""))
		}()
		if n := runner.Subscribers(sess); n != 0 {
			t.Errorf("after the failed setup: %d subscribers, want 0", n)
		}
	})
}

// htmlAnswer returns the body of rec, failing t unless it is a 200
// text/html answer with no datastar-mode header, which Datastar patches as
// elements, each by its id in the default mode.
func htmlAnswer(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type %q, want text/html", ct)
	}
	if mode := rec.Header().Get("datastar-mode"); mode != "" {
		t.Errorf("datastar-mode %q, want none: the default mode", mode)
	}
	return rec.Body.String()
}

// request returns a request for path in the test's session, carrying body
// when it is not empty, with ctx as its context.
func request(ctx context.Context, method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	return httptest.NewRequest(method, path, r).WithContext(session.With(ctx, sess))
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
