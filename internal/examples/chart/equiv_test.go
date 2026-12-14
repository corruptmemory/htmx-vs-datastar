package chart

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// step is one request of the sequence both Datastar columns answer: a GET
// of /series carrying signals, or none when signals is empty.
type step struct {
	name, signals string
}

// steps covers every answer of /series, given a book whose first day is
// first: a good range, then each kind of range error.
func steps(first time.Time) []step {
	d := func(n int) string { return first.AddDate(0, 0, n).Format(time.DateOnly) }
	return []step{
		{"good", `{"from":"` + d(10) + `","to":"` + d(39) + `"}`},
		{"reversed", `{"from":"` + d(40) + `","to":"` + d(10) + `"}`},
		{"not a date", `{"from":"2026-13-01","to":"` + d(10) + `"}`},
		{"outside", `{"from":"` + d(-1) + `","to":"` + d(10) + `"}`},
		{"no signals", ""},
	}
}

// served is what one column's handler sent: the page, then the answer to
// each step, by the step's name.
type served struct {
	page  string
	names []string
	steps []answer
}

// answer is the status, Content-Type and body of one response.
type answer struct {
	status         int
	contentType    string
	selector, mode string
	body           []byte
}

// serve runs the steps against a handler newHandler builds over a fresh
// book made with seed.
func serve(t *testing.T, seed uint64, newHandler func(*sales.Book) http.Handler) served {
	t.Helper()
	book := sales.NewBook(fixedClock{}, seed)
	defer book.Close()
	h := newHandler(book)
	do := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	out := served{page: do("/").Body.String()}
	for _, s := range steps(book.First()) {
		path := "/series"
		if s.signals != "" {
			path += "?datastar=" + url.QueryEscape(s.signals)
		}
		rec := do(path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: GET %s = %d %q", s.name, path, rec.Code, rec.Body.String())
		}
		out.names = append(out.names, s.name)
		out.steps = append(out.steps, answer{rec.Code, rec.Header().Get("Content-Type"),
			rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"), rec.Body.Bytes()})
	}
	return out
}

// TestSDKAndRawEmitSameEvents runs the steps against both Datastar
// columns: every answer must have the same status, Content-Type and
// datastar-selector and datastar-mode headers, a stream the same events
// and any other answer the same body.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(b *sales.Book) http.Handler { return dssdk.New("/x/chart/ds-sdk", b) })
	raw := serve(t, seed, func(b *sales.Book) http.Handler { return dsraw.New("/x/chart/ds-raw", b) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	for i, name := range sdk.names {
		sa, ra := sdk.steps[i], raw.steps[i]
		if sa.status != ra.status || sa.contentType != ra.contentType || sa.selector != ra.selector || sa.mode != ra.mode {
			t.Errorf("%s: ds-sdk %d %q %q %q, ds-raw %d %q %q %q", name,
				sa.status, sa.contentType, sa.selector, sa.mode, ra.status, ra.contentType, ra.selector, ra.mode)
			continue
		}
		if !strings.HasPrefix(sa.contentType, "text/event-stream") {
			if string(sa.body) != string(ra.body) {
				t.Errorf("%s: bodies differ:\nds-sdk %s\nds-raw %s", name, sa.body, ra.body)
			}
			continue
		}
		se := ssetest.Parse(t, sa.body)
		re := ssetest.Parse(t, ra.body)
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", name)
		}
		if !reflect.DeepEqual(se, re) {
			t.Errorf("%s: events differ:\nds-sdk %+v\nds-raw %+v", name, se, re)
		}
	}
	// Every answer is signals as JSON: the good range the figures and an
	// empty error, a range error the reason alone.
	for i, name := range sdk.names {
		if a := sdk.steps[i]; a.contentType != "application/json" || a.selector != "" || a.mode != "" {
			t.Errorf("%s answered %q, selector %q, mode %q, want application/json and no headers", name, a.contentType, a.selector, a.mode)
		}
	}
	if good := string(sdk.steps[0].body); !strings.HasPrefix(good, `{"_error":"","_series":{"days":[`) {
		t.Errorf("good range sent %.120q, want an empty error and the figures", good)
	}
	for i, name := range sdk.names[1:] {
		if body := string(sdk.steps[i+1].body); !strings.HasPrefix(body, `{"_error":"`) || strings.Contains(body, "_series") {
			t.Errorf("%s sent %.120q, want the reason in _error alone", name, body)
		}
	}
}
