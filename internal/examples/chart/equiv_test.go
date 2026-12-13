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
		{"good", `{"from":"` + d(10) + `","to":"` + d(39) + `","measure":"dollars","show":{"phone":false}}`},
		{"reversed", `{"from":"` + d(40) + `","to":"` + d(10) + `"}`},
		{"not a date", `{"from":"2026-13-01","to":"` + d(10) + `"}`},
		{"outside", `{"from":"` + d(-1) + `","to":"` + d(10) + `"}`},
		{"no signals", ""},
	}
}

// served is what one column's handler sent: the page, then the body of
// each step, by the step's name.
type served struct {
	page  string
	names []string
	steps [][]byte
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
		out.steps = append(out.steps, rec.Body.Bytes())
	}
	return out
}

func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(b *sales.Book) http.Handler { return dssdk.New("/x/chart/ds-sdk", b) })
	raw := serve(t, seed, func(b *sales.Book) http.Handler { return dsraw.New("/x/chart/ds-raw", b) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	for i, name := range sdk.names {
		se := ssetest.Parse(t, sdk.steps[i])
		re := ssetest.Parse(t, raw.steps[i])
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", name)
		}
		if !reflect.DeepEqual(se, re) {
			t.Errorf("%s: events differ:\nds-sdk %+v\nds-raw %+v", name, se, re)
		}
	}
	// The good range patches the figures, then clears the error.
	if good := ssetest.Parse(t, sdk.steps[0]); len(good) != 2 || !strings.HasPrefix(good[0].Data, `signals {"_series":{"days":[`) {
		t.Errorf("good range sent %.120q, want the figures, then the empty error", good)
	}
}
