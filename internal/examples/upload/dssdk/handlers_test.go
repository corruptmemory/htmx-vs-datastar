package dssdk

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
	base = "/x/upload/ds-sdk"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	seed = 7
	// watchInit is the attribute of a running panel that opens its stream.
	watchInit = `data-init="@get('` + base + `/watch')"`
	// emptyMessage is the problem line, empty.
	emptyMessage = `<p id="upload-msg" role="alert"></p>`
	// htmlType is the Content-Type of an answer Datastar patches as elements.
	htmlType = "text/html; charset=utf-8"
)

func TestPageRenders(t *testing.T) {
	tests := []struct {
		name    string
		upload  bool // whether a file is uploaded first
		present []string
		absent  []string
	}{
		{
			name: "no job",
			present: []string{
				`data-signals="{_file: {name: '', size: 0}}"`,
				`<a href="` + base + `/sample.csv?rows=200">200 rows</a>`,
				`<a href="` + base + `/sample.csv?rows=2000">2,000 rows</a>`,
				`<a href="` + base + `/sample.csv?rows=20000">20,000 rows</a>`,
				`<form id="upload-form" class="upload-form" enctype="multipart/form-data" data-indicator:_uploading data-on:submit="@post('` + base + `/upload', {contentType: 'form'})">`,
				`<label for="file">CSV file</label>`,
				`<input id="file" type="file" name="file" accept=".csv,text/csv" data-on:change=`,
				`data-attr:disabled="$_uploading"`,
				`data-show="$_uploading"`,
				`<label for="upload-progress" data-text=`,
				`<progress id="upload-progress"></progress>`,
				`<p id="upload-msg" role="alert"></p>`,
				`<section id="job" class="job-panel">`,
				"No file processed yet.",
			},
			absent: []string{"/watch", "/cancel"},
		},
		{
			name:    "running",
			upload:  true,
			present: []string{watchInit, `<strong>customers-200.csv</strong> running`, `<progress max="20" value="0">`, `data-on:click="@post('` + base + `/cancel')"`},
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

func TestSample(t *testing.T) {
	tests := []struct {
		query  string
		status int
		rows   int // the sample's data rows, for a 200
	}{
		{"?rows=200", http.StatusOK, 200},
		{"?rows=20000", http.StatusOK, 20000},
		{"?rows=7", http.StatusBadRequest, 0},
		{"?rows=abc", http.StatusBadRequest, 0},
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
				if n := bytes.Count(rec.Body.Bytes(), []byte("\n")); n != tt.rows+1 {
					t.Errorf("%d lines, want %d", n, tt.rows+1)
				}
			})
		})
	}
}

func TestUploadRunsJob(t *testing.T) {
	for _, rows := range []int{200, 2000} {
		t.Run(fmt.Sprint(rows), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				h := New(base, runner, seed)
				name := fmt.Sprintf("customers-%d.csv", rows)
				file := uploads.Generate(seed, rows)
				parsed, err := uploads.Parse(bytes.NewReader(file))
				if err != nil {
					t.Fatal(err)
				}

				rec := serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File(name, file)))
				if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != htmlType {
					t.Fatalf("POST /upload = %d %q, want 200 %s", rec.Code, rec.Header().Get("Content-Type"), htmlType)
				}
				// The panel, then the problem line emptied, each patched by its id.
				answer := html.UnescapeString(rec.Body.String())
				if !strings.HasPrefix(answer, `<section id="job" class="job-panel">`) || !strings.HasSuffix(answer, "</section>"+emptyMessage) {
					t.Errorf("answer %q, want the panel and the empty problem line", answer)
				}
				for _, s := range []string{"<strong>" + name + "</strong> running", watchInit} {
					if !strings.Contains(answer, s) {
						t.Errorf("answer lacks %q", s)
					}
				}

				// The watch ends by itself once the job has finished.
				watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
				last := html.UnescapeString(watch[len(watch)-1].Data)
				n := len(parsed.Errors)
				for _, s := range []string{"<strong>" + name + "</strong> succeeded", fmt.Sprintf(">%d row errors<", n), parsed.Errors[0].Message} {
					if !strings.Contains(last, s) {
						t.Errorf("last watch event lacks %q", s)
					}
				}
				if strings.Contains(last, "/watch") {
					t.Error("last watch event still opens the stream")
				}
				// A refusal shown while the job ran ends with it.
				if !strings.HasSuffix(last, "</section>"+emptyMessage) {
					t.Errorf("last watch event %q does not empty the problem line", last)
				}
				if got, want := strings.Count(last, "<li>"), min(n, 20); got != want {
					t.Errorf("%d errors listed, want %d", got, want)
				}
				if more := fmt.Sprintf("and %d more", n-20); strings.Contains(last, more) != (n > 20) {
					t.Errorf("with %d errors, %q shown: %v, want %v", n, more, !(n > 20), n > 20)
				}
				job, _ := runner.Current(sess)
				if job.Name != name || len(job.Errors) != n || job.Status != jobs.StatusSucceeded {
					t.Errorf("job %q %s with %d errors, want %q succeeded with %d", job.Name, job.Status, len(job.Errors), name, n)
				}
			})
		})
	}
}

func TestUploadProblems(t *testing.T) {
	for _, p := range uploadtest.Problems() {
		t.Run(p.Name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				rec := serve(New(base, runner, seed), uploadtest.Request(t.Context(), sess, p.Parts...))
				if rec.Code != http.StatusOK {
					t.Fatalf("POST /upload = %d %q, want 200", rec.Code, rec.Body.String())
				}
				if ct := rec.Header().Get("Content-Type"); ct != htmlType {
					t.Errorf("Content-Type %q, want %s", ct, htmlType)
				}
				checkInner(t, rec)
				if want := html.EscapeString(p.Message); rec.Body.String() != want {
					t.Errorf("answer %q, want %q", rec.Body.String(), want)
				}
				if job, ok := runner.Current(sess); ok {
					t.Errorf("a job started: %+v", job)
				}
			})
		})
	}
}

// TestUploadWhileBusy refuses a second file while a job runs, and the
// job's last patch empties the refusal.
func TestUploadWhileBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(seed, 200))))
		rec := serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("b.csv", uploads.Generate(seed, 200))))
		if want := "A job is already running."; rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("POST /upload while busy = %d %q, want 200 %q", rec.Code, rec.Body.String(), want)
		}
		checkInner(t, rec)
		if job, _ := runner.Current(sess); job.ID != "job-1" || job.Name != "a.csv" {
			t.Errorf("current job %s on %q, want job-1 on a.csv", job.ID, job.Name)
		}

		watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		for i, e := range watch {
			last := i == len(watch)-1
			if got := strings.HasSuffix(e.Data, "</section>"+emptyMessage); got != last {
				t.Errorf("watch event %d of %d empties the problem line: %v, want %v", i+1, len(watch), got, last)
			}
		}
		if last := watch[len(watch)-1].Data; !strings.Contains(last, "<strong>a.csv</strong> succeeded") {
			t.Errorf("last watch event %q, want the finished job", last)
		}
	})
}

// checkInner fails t unless rec's datastar-selector and datastar-mode
// headers have Datastar put its body inside #upload-msg, the refusal's
// message alone.
func checkInner(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if sel, mode := rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"); sel != "#upload-msg" || mode != "inner" {
		t.Errorf("datastar-selector %q, datastar-mode %q, want #upload-msg and inner", sel, mode)
	}
}

// TestUploadBadRequest sends bodies no browser form sends: they are
// answered 400, never 500, and start nothing.
func TestUploadBadRequest(t *testing.T) {
	tests := []struct {
		name, contentType, body string
	}{
		{"JSON", "application/json", `{"file":"x"}`},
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

func TestCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		if code := serve(h, request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("POST /cancel without a job = %d, want 204", code)
		}
		serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(seed, 2000))))
		if code := serve(h, request(t.Context(), "POST", "/cancel", "")).Code; code != http.StatusNoContent {
			t.Errorf("POST /cancel = %d, want 204", code)
		}
		watch := ssetest.Parse(t, serve(h, request(t.Context(), "GET", "/watch", "")).Body.Bytes())
		if len(watch) != 1 || !strings.Contains(watch[0].Data, "<strong>a.csv</strong> canceled") {
			t.Errorf("watch after cancel: %+v, want one canceled panel", watch)
		}
	})
}

// TestStreamSetupFailure pins the SDK's answer to a watch that cannot
// stream: datastar.NewSSE panics. In this app chi's Recoverer, which
// cmd/app installs on every route, recovers the panic and answers 500.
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
			New(base, runner, seed).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, request(t.Context(), "GET", "/watch", ""))
		}()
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
