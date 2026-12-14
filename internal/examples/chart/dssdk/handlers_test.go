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
)

const base = "/x/chart/ds-sdk"

// fixedClock is a clock.Clock whose Now is a fixed time.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC) }

// pageSignals are the signals the page declares.
type pageSignals struct {
	Measure string          `json:"_measure"`
	Show    map[string]bool `json:"_show"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Error   *string         `json:"_error"`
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
	if got.Error != nil {
		t.Errorf("signals declare _error %q, want it left to Datastar, which creates it on first read", *got.Error)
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
		`<p id="range-error" role="alert" data-text="$_error"></p>`,
	} {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
}

func TestSeries(t *testing.T) {
	book := newBook(t)
	from, to := day(book, 10), day(book, 39)
	got := signalsAnswer(t, New(base, book), "/series?datastar="+url.QueryEscape(`{"from":"`+from+`","to":"`+to+`"}`))
	f, l, _ := book.ParseRange(from, to)
	want, err := book.Range(f, l)
	if err != nil {
		t.Fatal(err)
	}
	var series sales.Series
	if err := json.Unmarshal(got["_series"], &series); err != nil {
		t.Fatalf("_series: %v", err)
	}
	if len(got) != 2 || string(got["_error"]) != `""` || len(series.Days) != 30 || !reflect.DeepEqual(series, want) {
		t.Errorf("signals %.80q, want _series with the 30 days from %s to %s and an empty _error", got, from, to)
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
			// The answer is the reason in _error alone, which #range-error
			// shows; the figures stay as they were.
			got := signalsAnswer(t, New(base, book), path)
			want, _ := json.Marshal(tt.msg)
			if len(got) != 1 || string(got["_error"]) != string(want) {
				t.Errorf("got %q, want _error %s alone", got, want)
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

// signalsAnswer serves a GET of path from h and returns the signals of its
// answer, failing t unless it is a 200 application/json answer, which
// Datastar patches into the signals.
func signalsAnswer(t *testing.T, h http.Handler, path string) map[string]json.RawMessage {
	t.Helper()
	rec := serve(h, httptest.NewRequest("GET", path, nil))
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || ct != "application/json" {
		t.Fatalf("GET %s = %d %q %.80q, want 200 application/json", path, rec.Code, ct, rec.Body.String())
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return got
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
