package hx

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/uploadtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const (
	base = "/x/upload/htmx"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	seed = 7
	// connect is the attribute of a running panel that opens its stream.
	connect = `hx-sse:connect="` + base + `/watch"`
	// clearMessage empties the problem line out of band.
	clearMessage = `<p id="upload-msg" role="alert" hx-swap-oob="innerHTML"></p>`
)

func TestHXPageRenders(t *testing.T) {
	tests := []struct {
		name    string
		upload  bool // whether a file is uploaded first
		present []string
		absent  []string
	}{
		{
			name: "no job",
			present: []string{
				`/static/vendor/htmx/ext/hx-sse.min.js`,
				`<a href="` + base + `/sample.csv?rows=200">200 rows</a>`,
				`<a href="` + base + `/sample.csv?rows=2000">2,000 rows</a>`,
				`<a href="` + base + `/sample.csv?rows=20000">20,000 rows</a>`,
				`<form id="upload-form" class="upload-form" enctype="multipart/form-data" hx-post="` + base + `/upload" hx-encoding="multipart/form-data" hx-target="#job" hx-swap="outerMorph" hx-status:422="target:#upload-msg swap:innerHTML" hx-indicator="#upload-sending" hx-disable="find button">`,
				`<label for="file">CSV file</label>`,
				`<input id="file" type="file" name="file" accept=".csv,text/csv" hx-on:change=`,
				`<div id="upload-sending" class="upload-sending htmx-indicator">`,
				`<label id="upload-label" for="upload-progress">Uploading…</label>`,
				`<progress id="upload-progress"></progress>`,
				`<p id="upload-msg" role="alert"></p>`,
				`<section id="job" class="job-panel">`,
				"No file processed yet.",
			},
			absent: []string{"/watch", "/cancel", "hx-swap-oob"},
		},
		{
			name:    "running",
			upload:  true,
			present: []string{connect, `<strong>customers-200.csv</strong> running`, `<progress max="20" value="0">`, `hx-post="` + base + `/cancel"`},
			absent:  []string{"No file processed yet."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				h := New(base, runner, seed)
				if tt.upload {
					serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("customers-200.csv", uploads.Generate(seed, 200))))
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

func TestHXSample(t *testing.T) {
	tests := []struct {
		query  string
		status int
		rows   int // the sample's data rows, for a 200
	}{
		{"?rows=2000", http.StatusOK, 2000},
		{"?rows=7", http.StatusBadRequest, 0},
		{"?rows=abc", http.StatusBadRequest, 0},
		{"?rows=", http.StatusBadRequest, 0},
		{"", http.StatusBadRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				rec := serve(New(base, runner, seed), request(t.Context(), "GET", "/sample.csv"+tt.query, ""))
				if rec.Code != tt.status {
					t.Fatalf("GET /sample.csv%s = %d, want %d", tt.query, rec.Code, tt.status)
				}
				if tt.status != http.StatusOK {
					return
				}
				if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
					t.Errorf("Content-Type %q, want text/csv; charset=utf-8", ct)
				}
				want := fmt.Sprintf(`attachment; filename="customers-%d.csv"`, tt.rows)
				if cd := rec.Header().Get("Content-Disposition"); cd != want {
					t.Errorf("Content-Disposition %q, want %q", cd, want)
				}
				if !bytes.Equal(rec.Body.Bytes(), uploads.Generate(seed, tt.rows)) {
					t.Error("body is not the generated sample")
				}
			})
		})
	}
}

func TestHXUpload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		file := uploads.Generate(seed, 2000)
		parsed, err := uploads.Parse(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}

		rec := serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("customers-2000.csv", file)))
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /upload = %d %q, want 200", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.HasPrefix(body, `<section id="job" class="job-panel">`) {
			t.Errorf("answer %q, want the panel first", body)
		}
		for _, s := range []string{
			"<strong>customers-2000.csv</strong> running",
			`<div id="job-progress" class="job-progress" ` + connect + ` hx-target="#job" hx-swap="outerMorph">`,
			clearMessage,
		} {
			if !strings.Contains(body, s) {
				t.Errorf("answer lacks %q", s)
			}
		}

		// The watch ends by itself once the job has finished.
		watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		last := watch[len(watch)-1]
		n := len(parsed.Errors)
		for _, s := range []string{"<strong>customers-2000.csv</strong> succeeded", fmt.Sprintf(">%d row errors<", n), fmt.Sprintf("and %d more", n-20)} {
			if !strings.Contains(last.Data, s) {
				t.Errorf("last watch event lacks %q", s)
			}
		}
		if last.Name != "" || strings.Contains(last.Data, "/watch") {
			t.Errorf("last watch event %q %q, want an unnamed message without the stream", last.Name, last.Data)
		}
		if got := strings.Count(last.Data, "<li>"); got != 20 {
			t.Errorf("%d errors listed, want 20", got)
		}
		// A refusal shown while the job ran ends with it.
		if !strings.HasSuffix(last.Data, "</section>"+clearMessage) {
			t.Errorf("last watch event %q does not empty the problem line", last.Data)
		}
	})
}

func TestHXUploadProblems(t *testing.T) {
	for _, p := range uploadtest.Problems() {
		t.Run(p.Name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				rec := serve(New(base, runner, seed), uploadtest.Request(t.Context(), sess, p.Parts...))
				if rec.Code != http.StatusUnprocessableEntity {
					t.Errorf("POST /upload = %d, want 422", rec.Code)
				}
				if got, want := rec.Body.String(), html.EscapeString(p.Message); got != want {
					t.Errorf("body %q, want %q", got, want)
				}
				if job, ok := runner.Current(sess); ok {
					t.Errorf("a job started: %+v", job)
				}
			})
		})
	}
}

// TestHXUploadWhileBusy refuses a second file while a job runs, and the
// job's last message empties the refusal.
func TestHXUploadWhileBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(seed, 200))))
		rec := serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("b.csv", uploads.Generate(seed, 200))))
		if rec.Code != http.StatusUnprocessableEntity || rec.Body.String() != "A job is already running." {
			t.Errorf("POST /upload while busy = %d %q, want 422 with the busy message", rec.Code, rec.Body.String())
		}
		if job, _ := runner.Current(sess); job.ID != "job-1" || job.Name != "a.csv" {
			t.Errorf("current job %s on %q, want job-1 on a.csv", job.ID, job.Name)
		}

		watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		for i, e := range watch {
			last := i == len(watch)-1
			if got := strings.HasSuffix(e.Data, "</section>"+clearMessage); got != last {
				t.Errorf("watch message %d of %d empties the problem line: %v, want %v", i+1, len(watch), got, last)
			}
		}
		if last := watch[len(watch)-1].Data; !strings.Contains(last, "<strong>a.csv</strong> succeeded") {
			t.Errorf("last watch message %q, want the finished job", last)
		}
	})
}

// TestHXUploadBadRequest sends bodies no browser form sends: they are
// answered 400, never 500, and start nothing.
func TestHXUploadBadRequest(t *testing.T) {
	tests := []struct {
		name, contentType, body string
	}{
		{"urlencoded", "application/x-www-form-urlencoded", "file=x"},
		{"no content type", "", "id,name\n"},
		{"broken multipart", "multipart/form-data; boundary=xyz", "--xyz\r\nnot a header\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				r := request(t.Context(), "POST", "/upload", tt.body)
				r.Header.Set("Content-Type", tt.contentType)
				if rec := serve(New(base, runner, seed), r); rec.Code != http.StatusBadRequest {
					t.Errorf("POST /upload = %d %q, want 400", rec.Code, rec.Body.String())
				}
				if _, ok := runner.Current(sess); ok {
					t.Error("a job started")
				}
			})
		})
	}
}

func TestHXCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		if code := serve(h, request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("POST /cancel without a job = %d, want 204", code)
		}
		serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(seed, 2000))))
		if rec := serve(h, request(t.Context(), "POST", "/cancel", "")); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("POST /cancel = %d %q, want 204 and no body", rec.Code, rec.Body.String())
		}
		watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		if len(watch) != 1 || !strings.Contains(watch[0].Data, "<strong>a.csv</strong> canceled") {
			t.Errorf("watch after cancel: %+v, want one canceled panel", watch)
		}
	})
}

func TestHXStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		rec := httptest.NewRecorder()
		New(base, runner, seed).ServeHTTP(ssetest.NoFlush{ResponseWriter: rec}, request(t.Context(), "GET", "/watch", ""))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET /watch on a writer that cannot flush = %d, want 500", rec.Code)
		}
		if n := runner.Subscribers(sess); n != 0 {
			t.Errorf("after the failed setup: %d subscribers, want 0", n)
		}
	})
}

// request returns a request for path in the test's session, carrying body
// when it is not empty, with ctx as its context.
func request(ctx context.Context, method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	return httptest.NewRequestWithContext(session.With(ctx, sess), method, path, r)
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
