package hx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

const (
	base = "/x/longjob/htmx"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	// connect is the attribute of a running stream-mode panel that opens
	// its stream.
	connect = `hx-sse:connect="` + base + `/watch"`
	// poll is the attribute of a running poll-mode panel that polls it.
	poll = `hx-trigger="every 1s"`
)

func TestPageRenders(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		start   string // the start request's target, or "" for no job
		present []string
		absent  []string
	}{
		{
			name:    "no job, stream mode by default",
			target:  "/",
			present: []string{"No job yet", `hx-post="` + base + `/start?mode=stream"`, `name="fail_at"`, `href="?mode=poll"`, `/static/vendor/htmx/ext/hx-sse.min.js`},
			absent:  []string{connect, poll},
		},
		{
			name:    "no job, poll mode",
			target:  "/?mode=poll",
			present: []string{"No job yet", `hx-post="` + base + `/start?mode=poll"`},
			absent:  []string{connect, poll},
		},
		{
			name:    "running, stream mode",
			target:  "/",
			start:   "/start?mode=stream",
			present: []string{connect, `<progress max="20" value="0">`, `hx-post="` + base + `/cancel?mode=stream"`},
			absent:  []string{"No job yet", poll, "/start"},
		},
		{
			name:    "running, poll mode",
			target:  "/?mode=poll",
			start:   "/start?mode=poll",
			present: []string{poll, `hx-get="` + base + `/progress?mode=poll"`, `hx-post="` + base + `/cancel?mode=poll"`},
			absent:  []string{"No job yet", connect, "/start"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				h := New(base, runner)
				if tt.start != "" {
					serve(h, request(t.Context(), "POST", tt.start, "fail_at=0"))
				}
				rec := serve(h, request(t.Context(), "GET", tt.target, ""))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s = %d, want 200", tt.target, rec.Code)
				}
				body := rec.Body.String()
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

func TestStartStreamMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		rec := serve(h, request(t.Context(), "POST", "/start?mode=stream", "fail_at=0"))
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /start = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("Content-Type %q, want text/html", ct)
		}
		if body := rec.Body.String(); !strings.HasPrefix(body, `<section id="job"`) || !strings.Contains(body, connect) {
			t.Errorf("body %q, want the panel with %s", body, connect)
		}

		// The watch ends by itself once the job has finished.
		rec = serve(h, request(t.Context(), "GET", "/watch", ""))
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
			t.Errorf("watch Content-Type %q, want text/event-stream", ct)
		}
		events := parse(t, rec)
		// The current panel, then one for each of the 20 steps.
		if len(events) != 21 {
			t.Fatalf("got %d events, want 21", len(events))
		}
		for i, e := range events {
			if e.Name != "" || !strings.HasPrefix(e.Data, `<section id="job"`) {
				t.Errorf("event %d: %q %q, want an unnamed message with the panel", i, e.Name, e.Data)
			}
		}
		last := events[len(events)-1].Data
		if !strings.Contains(last, "succeeded") {
			t.Errorf("last event %q lacks succeeded", last)
		}
		if strings.Contains(last, connect) {
			t.Errorf("last event %q still opens the stream", last)
		}
	})
}

func TestStartPollMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		rec := serve(h, request(t.Context(), "POST", "/start?mode=poll", "fail_at=0"))
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("Content-Type %q, want text/html", ct)
		}
		if body := rec.Body.String(); !strings.Contains(body, poll) || strings.Contains(body, connect) {
			t.Errorf("body %q, want the panel with %s and without %s", body, poll, connect)
		}

		// 20 steps take at most 12s.
		time.Sleep(15 * time.Second)
		body := serve(h, request(t.Context(), "GET", "/progress?mode=poll", "")).Body.String()
		if !strings.Contains(body, "succeeded") {
			t.Errorf("progress after the job ended %q lacks succeeded", body)
		}
		if strings.Contains(body, "hx-trigger") {
			t.Errorf("progress after the job ended %q still polls", body)
		}
	})
}

func TestStartBadForm(t *testing.T) {
	tests := []struct {
		name   string
		target string
		form   string
		prefix string
	}{
		{"fail_at not a number", "/start", "fail_at=abc", "bad fail_at"},
		{"fail_at out of range", "/start", "fail_at=99", "failAt must be"},
		{"unknown mode", "/start?mode=fast", "fail_at=0", "bad mode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				rec := serve(New(base, runner), request(t.Context(), "POST", tt.target, tt.form))
				if rec.Code != http.StatusBadRequest {
					t.Errorf("POST %s %s = %d, want 400", tt.target, tt.form, rec.Code)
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

func TestUnknownModeOnEveryRoute(t *testing.T) {
	tests := []struct{ method, path string }{
		{"GET", "/?mode=fast"},
		{"GET", "/progress?mode=fast"},
		{"POST", "/cancel?mode=fast"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				if code := serve(New(base, runner), request(t.Context(), tt.method, tt.path, "")).Code; code != http.StatusBadRequest {
					t.Errorf("%s %s = %d, want 400", tt.method, tt.path, code)
				}
			})
		})
	}
}

func TestBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", "fail_at=0"))
		rec := serve(h, request(t.Context(), "POST", "/start", "fail_at=5"))
		if rec.Code != http.StatusOK {
			t.Errorf("second POST /start = %d, want 200", rec.Code)
		}
		if body := rec.Body.String(); !strings.Contains(body, "A job is already running.") || !strings.Contains(body, connect) {
			t.Errorf("body %q, want the running panel with the busy message", body)
		}
		if job, _ := runner.Current(sess); job.ID != "job-1" || job.FailAt != 0 {
			t.Errorf("current job %s failing at %d, want job-1 failing at 0", job.ID, job.FailAt)
		}
	})
}

func TestCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner)
		serve(h, request(t.Context(), "POST", "/start", "fail_at=0"))
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, request(t.Context(), "GET", "/watch", ""))
		}()
		time.Sleep(time.Second)
		cancel := serve(h, request(t.Context(), "POST", "/cancel", ""))
		if cancel.Code != http.StatusOK {
			t.Errorf("POST /cancel = %d, want 200", cancel.Code)
		}
		if body := cancel.Body.String(); !strings.Contains(body, "canceled") || strings.Contains(body, connect) {
			t.Errorf("cancel answered %q, want a canceled panel that does not open the stream", body)
		}
		<-done
		events := parse(t, rec)
		if len(events) == 0 {
			t.Fatal("the watch sent no events")
		}
		if last := events[len(events)-1].Data; !strings.Contains(last, "canceled") || strings.Contains(last, connect) {
			t.Errorf("last event %q, want a canceled panel that does not open the stream", last)
		}
	})
}

func TestCancelWithoutJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		rec := serve(New(base, runner), request(t.Context(), "POST", "/cancel", ""))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No job yet") {
			t.Errorf("POST /cancel = %d %q, want 200 with No job yet", rec.Code, rec.Body.String())
		}
	})
}

func TestWatchWithoutJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		events := parse(t, serve(New(base, runner), request(t.Context(), "GET", "/watch", "")))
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
		serve(h, request(t.Context(), "POST", "/start", "fail_at=0"))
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

func TestStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		rec := httptest.NewRecorder()
		New(base, runner).ServeHTTP(noFlush{rec}, request(t.Context(), "GET", "/watch", ""))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET /watch on a writer that cannot flush = %d, want 500", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/event-stream") {
			t.Errorf("Content-Type %q: the failure answers as a stream", ct)
		}
		if n := runner.Subscribers(sess); n != 0 {
			t.Errorf("after the failed setup: %d subscribers, want 0", n)
		}
	})
}

// noFlush is a ResponseWriter that cannot flush, so no event stream can start
// on it.
type noFlush struct{ http.ResponseWriter }

// request returns a request for target in the test's session, with ctx as
// its context. A POST carries form as a urlencoded body.
func request(ctx context.Context, method, target, form string) *http.Request {
	var body io.Reader
	if method == "POST" {
		body = strings.NewReader(form)
	}
	r := httptest.NewRequest(method, target, body).WithContext(session.With(ctx, sess))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// parse returns the events in rec's body.
func parse(t *testing.T, rec *httptest.ResponseRecorder) []sse.Event {
	t.Helper()
	events, err := sse.ParseAll(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("parse stream: %v", err)
	}
	return events
}
