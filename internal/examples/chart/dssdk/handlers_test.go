package dssdk

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const base = "/x/chart/ds-sdk"

// emptyError is the patch of an empty #range-error.
const emptyError = `elements <p id="range-error" role="alert"></p>`

// fixedClock is a clock.Clock whose Now is a fixed time.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC) }

// pageSignals are the signals the page declares.
type pageSignals struct {
	Measure string          `json:"_measure"`
	Show    map[string]bool `json:"_show"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Series  sales.Series    `json:"_series"`
}

// signalsAttr matches the page's data-signals attribute.
var signalsAttr = regexp.MustCompile(`data-signals="([^"]*)"`)

func TestPageCarriesDefaultSeries(t *testing.T) {
	book := newBook(t)
	rec := serve(New(base, book), httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	raw := rec.Body.String()
	m := signalsAttr.FindStringSubmatch(raw)
	if m == nil {
		t.Fatal("page has no data-signals")
	}
	var got pageSignals
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &got); err != nil {
		t.Fatalf("data-signals: %v", err)
	}
	from, to := book.DefaultRange()
	want, err := book.Range(from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Series.Days) != sales.DefaultSpan || !reflect.DeepEqual(got.Series, want) {
		t.Errorf("_series holds %d days, want the default range's %d", len(got.Series.Days), sales.DefaultSpan)
	}
	wantShow := map[string]bool{"web": true, "store": true, "phone": true, "partner": true}
	if got.Measure != "units" || !reflect.DeepEqual(got.Show, wantShow) ||
		got.From != from.Format(time.DateOnly) || got.To != to.Format(time.DateOnly) {
		t.Errorf("signals _measure %q, _show %v, from %q, to %q", got.Measure, got.Show, got.From, got.To)
	}

	body := html.UnescapeString(raw)
	last := -1
	for _, src := range []string{"/static/vendor/chartjs/chart.umd.min.js", "/static/examples/chart/sales-chart.js", "/static/vendor/datastar/datastar.js"} {
		i := strings.Index(body, `src="`+src+`"`)
		if i < 0 || i < last {
			t.Errorf("script %s missing or out of order", src)
		}
		last = i
	}
	for _, s := range []string{
		`data-effect="SalesChart.draw(el, $_series, $_measure, $_show)"`,
		`data-on:submit="@get('` + base + `/series')"`,
		`<input type="radio" value="units" data-bind:_measure>`,
		`<input type="radio" value="dollars" data-bind:_measure>`,
		`<input type="checkbox" data-bind="_show.phone">`,
		`<input type="date" data-bind:from>`,
		`<input type="date" data-bind:to>`,
		`<p id="range-error" role="alert"></p>`,
	} {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
}

func TestSeries(t *testing.T) {
	book := newBook(t)
	from, to := day(book, 10), day(book, 39)
	events := stream(t, New(base, book), "/series?datastar="+url.QueryEscape(`{"from":"`+from+`","to":"`+to+`"}`))
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(events), events)
	}
	e := events[0]
	data, ok := strings.CutPrefix(e.Data, "signals ")
	if e.Name != "datastar-patch-signals" || !ok {
		t.Fatalf("event 0: %q %.60q, want a signals patch", e.Name, e.Data)
	}
	var got map[string]sales.Series
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatalf("signals: %v", err)
	}
	f, l, _ := book.ParseRange(from, to)
	want, err := book.Range(f, l)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := got["_series"]; len(got) != 1 || !ok || len(s.Days) != 30 || !reflect.DeepEqual(s, want) {
		t.Errorf("signals %.80q, want _series alone with the 30 days from %s to %s", data, from, to)
	}
	if e := events[1]; e.Name != "datastar-patch-elements" || e.Data != emptyError {
		t.Errorf("event 1: %q %q, want an empty #range-error", e.Name, e.Data)
	}
}

func TestSeriesRangeError(t *testing.T) {
	book := newBook(t)
	tests := []struct {
		name, signals, msg string
	}{
		{"from after to", `{"from":"` + day(book, 40) + `","to":"` + day(book, 10) + `"}`, "The start date is after the end date."},
		{"not a date", `{"from":"bogus","to":"` + day(book, 10) + `"}`, "Enter dates as YYYY-MM-DD."},
		{"no signals", "", "Enter dates as YYYY-MM-DD."},
		{"outside the book", `{"from":"` + book.First().AddDate(0, 0, -1).Format(time.DateOnly) + `","to":"` + day(book, 10) + `"}`,
			"Choose dates from " + day(book, 0) + " to " + book.Last().Format(time.DateOnly) + "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := "/series"
			if tt.signals != "" {
				path += "?datastar=" + url.QueryEscape(tt.signals)
			}
			// The answer is the reason alone, escaped, which Datastar puts
			// inside #range-error; no signals change.
			body := innerAnswer(t, serve(New(base, book), httptest.NewRequest("GET", path, nil)), "#range-error")
			if want := html.EscapeString(tt.msg); body != want {
				t.Errorf("got %q, want %q", body, want)
			}
		})
	}
}

func TestSeriesBadSignals(t *testing.T) {
	rec := serve(New(base, newBook(t)), httptest.NewRequest("GET", "/series?datastar=%7Bfrom:", nil))
	if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), "bad signals") {
		t.Errorf("GET /series with bad signals = %d %q, want 400 bad signals", rec.Code, rec.Body.String())
	}
}

// TestStreamSetupFailure pins the SDK's answer to a response that cannot
// stream: datastar.NewSSE panics, which chi's Recoverer in cmd/app turns
// into a 500 and a logged stack trace.
func TestStreamSetupFailure(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("GET /series on a writer that cannot flush did not panic")
		}
	}()
	New(base, newBook(t)).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, goodRange(t))
}

// newBook returns a book made at the fixed clock's time with seed 1, closed
// when the test ends.
func newBook(t *testing.T) *sales.Book {
	t.Helper()
	b := sales.NewBook(fixedClock{}, 1)
	t.Cleanup(b.Close)
	return b
}

// day returns the date n days after the book's first, as YYYY-MM-DD.
func day(b *sales.Book, n int) string { return b.First().AddDate(0, 0, n).Format(time.DateOnly) }

// goodRange returns a GET of /series whose signals ask for a range the
// book holds, which is answered with a stream.
func goodRange(t *testing.T) *http.Request {
	t.Helper()
	b := newBook(t)
	return httptest.NewRequest("GET", "/series?datastar="+url.QueryEscape(`{"from":"`+day(b, 10)+`","to":"`+day(b, 39)+`"}`), nil)
}

// innerAnswer returns the body of rec, failing t unless it is a 200
// text/html answer whose datastar-selector header names selector and whose
// datastar-mode header is inner: Datastar puts the body inside that element.
func innerAnswer(t *testing.T, rec *httptest.ResponseRecorder, selector string) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type %q, want text/html", ct)
	}
	if sel, mode := rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"); sel != selector || mode != "inner" {
		t.Errorf("datastar-selector %q, datastar-mode %q, want %q and inner", sel, mode, selector)
	}
	return rec.Body.String()
}

// stream serves a GET of path from h and returns the events it sent.
func stream(t *testing.T, h http.Handler, path string) []sse.Event {
	t.Helper()
	rec := serve(h, httptest.NewRequest("GET", path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %q, want 200", path, rec.Code, rec.Body.String())
	}
	return ssetest.Parse(t, rec.Body.Bytes())
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
