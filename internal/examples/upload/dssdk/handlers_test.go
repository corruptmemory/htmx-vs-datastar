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
	// emptyMessage is the patch that empties the problem line.
	emptyMessage = `elements <p id="upload-msg" role="alert"></p>`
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
				events := ssetest.Parse(t, rec.Body.Bytes())
				if len(events) != 2 {
					t.Fatalf("upload sent %d events, want 2: %+v", len(events), events)
				}
				panel := html.UnescapeString(events[0].Data)
				if events[0].Name != "datastar-patch-elements" || !strings.HasPrefix(panel, `elements <section id="job"`) {
					t.Errorf("first event %q %q, want a patch of the panel", events[0].Name, events[0].Data)
				}
				for _, s := range []string{"<strong>" + name + "</strong> running", watchInit} {
					if !strings.Contains(panel, s) {
						t.Errorf("panel patch lacks %q", s)
					}
				}
				if events[1].Name != "datastar-patch-elements" || events[1].Data != emptyMessage {
					t.Errorf("second event %q %q, want %s", events[1].Name, events[1].Data, emptyMessage)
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
				events := ssetest.Parse(t, rec.Body.Bytes())
				want := `elements <p id="upload-msg" role="alert">` + html.EscapeString(p.Message) + `</p>`
				if len(events) != 1 || events[0].Name != "datastar-patch-elements" || events[0].Data != want {
					t.Errorf("events %+v, want one patch: %s", events, want)
				}
				if job, ok := runner.Current(sess); ok {
					t.Errorf("a job started: %+v", job)
				}
			})
		})
	}
}

func TestUploadWhileBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, 1)
		defer runner.Close()
		h := New(base, runner, seed)
		serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(seed, 200))))
		rec := serve(h, uploadtest.Request(t.Context(), sess, uploadtest.File("b.csv", uploads.Generate(seed, 200))))
		events := ssetest.Parse(t, rec.Body.Bytes())
		want := `elements <p id="upload-msg" role="alert">A job is already running.</p>`
		if len(events) != 1 || events[0].Data != want {
			t.Errorf("events %+v, want one patch: %s", events, want)
		}
		if job, _ := runner.Current(sess); job.ID != "job-1" || job.Name != "a.csv" {
			t.Errorf("current job %s on %q, want job-1 on a.csv", job.ID, job.Name)
		}
	})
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

// TestStreamSetupFailure pins the SDK's answer to a response that cannot
// stream: datastar.NewSSE panics. In this app chi's Recoverer, which
// cmd/app installs on every route, recovers the panic and answers 500.
func TestStreamSetupFailure(t *testing.T) {
	tests := []struct {
		name string
		req  func(context.Context) *http.Request
	}{
		{"upload", func(ctx context.Context) *http.Request {
			return uploadtest.Request(ctx, sess, uploadtest.File("a.csv", uploads.Generate(seed, 200)))
		}},
		{"watch", func(ctx context.Context) *http.Request { return request(ctx, "GET", "/watch", "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runner := jobs.NewRunner(clock.System{}, 1)
				defer runner.Close()
				func() {
					defer func() {
						if recover() == nil {
							t.Errorf("%s on a writer that cannot flush did not panic", tt.name)
						}
					}()
					New(base, runner, seed).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, tt.req(t.Context()))
				}()
				if n := runner.Subscribers(sess); n != 0 {
					t.Errorf("after the failed setup: %d subscribers, want 0", n)
				}
			})
		})
	}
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
