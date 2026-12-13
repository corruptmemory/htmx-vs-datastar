package upload

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/uploadtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const sess = session.ID("0123456789abcdef0123456789abcdef")

// answer is one request of the sequence both Datastar columns answer, and
// what came back.
type answer struct {
	name           string
	status         int
	contentType    string
	selector, mode string
	body           []byte
}

// serve runs the sequence in a bubble against a handler newHandler builds
// over a fresh runner made with seed: the empty page, each bad upload, a
// good upload of 2,000 rows, a second upload while it runs, the page while
// it runs, the watch to its end, a sample, and a cancel after the end.
func serve(t *testing.T, seed uint64, newHandler func(*jobs.Runner) http.Handler) []answer {
	t.Helper()
	var out []answer
	synctest.Test(t, func(t *testing.T) {
		runner := jobs.NewRunner(clock.System{}, seed)
		defer runner.Close()
		h := newHandler(runner)
		do := func(name string, r *http.Request) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			out = append(out, answer{name, rec.Code, rec.Header().Get("Content-Type"),
				rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"), rec.Body.Bytes()})
		}
		get := func(path string) *http.Request {
			return httptest.NewRequestWithContext(session.With(t.Context(), sess), "GET", path, nil)
		}
		do("page, no job", get("/"))
		for _, p := range uploadtest.Problems() {
			do("upload, "+p.Name, uploadtest.Request(t.Context(), sess, p.Parts...))
		}
		good := uploadtest.File("customers-2000.csv", uploads.Generate(seed, 2000))
		do("upload", uploadtest.Request(t.Context(), sess, good))
		do("upload while busy", uploadtest.Request(t.Context(), sess, good))
		do("page, running", get("/"))
		do("watch", get("/watch"))
		do("sample", get("/sample.csv?rows=200"))
		do("cancel", httptest.NewRequestWithContext(session.With(t.Context(), sess), "POST", "/cancel", nil))
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the same sequence against both Datastar
// columns: every answer must have the same status, Content-Type and
// datastar-selector and datastar-mode headers, every answer but the watch
// the same body, and the watch the same events, once the column's name is
// set aside. Each refusal goes inside #upload-msg.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(r *jobs.Runner) http.Handler { return dssdk.New("/x/upload/ds-sdk", r, seed) })
	raw := serve(t, seed, func(r *jobs.Runner) http.Handler { return dsraw.New("/x/upload/ds-raw", r, seed) })

	if len(sdk) != len(raw) {
		t.Fatalf("ds-sdk answered %d requests, ds-raw %d", len(sdk), len(raw))
	}
	for i, s := range sdk {
		r := raw[i]
		if s.status != r.status || s.contentType != r.contentType || s.selector != r.selector || s.mode != r.mode {
			t.Errorf("%s: ds-sdk %d %q %q %q, ds-raw %d %q %q %q", s.name,
				s.status, s.contentType, s.selector, s.mode, r.status, r.contentType, r.selector, r.mode)
			continue
		}
		refused := strings.HasPrefix(s.name, "upload, ") || s.name == "upload while busy"
		if aimed := s.selector == "#upload-msg" && s.mode == "inner"; aimed != refused {
			t.Errorf("%s: selector %q, mode %q, want #upload-msg and inner: %t", s.name, s.selector, s.mode, refused)
		}
		if s.name != "watch" {
			if got := strings.ReplaceAll(string(r.body), "ds-raw", "ds-sdk"); got != string(s.body) {
				t.Errorf("%s: bodies differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, s.body, r.body)
			}
			continue
		}
		se := ssetest.Parse(t, s.body)
		re := ssetest.Parse(t, r.body)
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", s.name)
		}
		if se, re := strings.ReplaceAll(eventsText(se), "ds-sdk", "ds-raw"), eventsText(re); se != re {
			t.Errorf("%s: events differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, se, re)
		}
	}
	// The watch: the panel at step 0, then each of the 20 steps.
	if n := len(ssetest.Parse(t, sdk[len(sdk)-3].body)); n != 21 {
		t.Errorf("the watch sent %d events, want 21", n)
	}
}

// eventsText returns events as text, one name and data per line, for
// comparing.
func eventsText(events []sse.Event) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString(e.Name + " " + e.Data + "\n")
	}
	return b.String()
}
