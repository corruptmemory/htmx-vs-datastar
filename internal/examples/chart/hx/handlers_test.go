package hx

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

const base = "/x/chart/htmx"

// fixedClock is a clock.Clock whose Now is a fixed time.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC) }

// seriesScript matches the script element that holds the chart's figures,
// and its JSON.
var seriesScript = regexp.MustCompile(`<script id="series" type="application/json">([^<]*)</script>`)

func TestHXPage(t *testing.T) {
	book := newBook(t)
	rec := serve(New(base, book), "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	from, to := book.DefaultRange()
	if got := series(t, body); len(got.Days) != sales.DefaultSpan || !reflect.DeepEqual(got, mustRange(t, book, from, to)) {
		t.Errorf("#series holds %d days, want the default range's %d", len(got.Days), sales.DefaultSpan)
	}
	last := -1
	for _, src := range []string{"/static/vendor/chartjs/chart.umd.min.js", "/static/examples/chart/sales-chart.js",
		"/static/vendor/htmx/htmx.min.js", "/static/vendor/htmx/ext/hx-live.min.js"} {
		i := strings.Index(body, `src="`+src+`"`)
		if i < 0 || i < last {
			t.Errorf("script %s missing or out of order", src)
		}
		last = i
	}
	for _, s := range []string{
		`<input type="radio" name="measure" value="units" checked>`,
		`<input type="radio" name="measure" value="dollars">`,
		`<input type="checkbox" name="show" value="phone" checked>`,
		`hx-live="SalesChart.draw(this, JSON.parse(q('#series').textContent), q('[name=measure]:checked').value, Object.fromEntries(q('[name=show]').map(c => [c.value, c.checked])))"`,
		`hx-get="` + base + `/series" hx-target="#series" hx-swap="outerHTML" hx-status:422="target:#range-error swap:innerHTML" hx-sync="this:replace"`,
		`<input type="date" name="from" value="` + from.Format(time.DateOnly) + `">`,
		`<input type="date" name="to" value="` + to.Format(time.DateOnly) + `">`,
		`<p id="range-error" role="alert"></p>`,
	} {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
}

func TestHXSeries(t *testing.T) {
	book := newBook(t)
	from, to := day(book, 10), day(book, 39)
	rec := serve(New(base, book), "/series?"+url.Values{"from": {from}, "to": {to}}.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /series = %d %q, want 200", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	f, l, _ := book.ParseRange(from, to)
	if got := series(t, body); len(got.Days) != 30 || !reflect.DeepEqual(got, mustRange(t, book, f, l)) {
		t.Errorf("#series holds %d days, want the 30 from %s to %s", len(got.Days), from, to)
	}
	// The line is emptied in place, so it stays the element assistive
	// technology watches.
	if want := `<p id="range-error" role="alert" hx-swap-oob="innerHTML"></p>`; !strings.Contains(body, want) {
		t.Errorf("answer lacks the out-of-band %s", want)
	}
}

func TestHXSeriesRangeError(t *testing.T) {
	book := newBook(t)
	tests := []struct {
		name, from, to, msg string
	}{
		{"not a date", "bogus", day(book, 10), "Enter dates as YYYY-MM-DD."},
		{"no dates", "", "", "Enter dates as YYYY-MM-DD."},
		{"from after to", day(book, 40), day(book, 10), "The start date is after the end date."},
		{"outside the book", book.First().AddDate(0, 0, -1).Format(time.DateOnly), day(book, 10),
			"Choose dates from " + day(book, 0) + " to " + book.Last().Format(time.DateOnly) + "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(New(base, book), "/series?"+url.Values{"from": {tt.from}, "to": {tt.to}}.Encode())
			// The reason alone, which the form puts inside #range-error.
			body := rec.Body.String()
			if want := html.EscapeString(tt.msg); rec.Code != http.StatusUnprocessableEntity || body != want {
				t.Errorf("GET /series = %d %q, want 422 %q", rec.Code, body, want)
			}
		})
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

// mustRange returns the book's figures from through to.
func mustRange(t *testing.T, b *sales.Book, from, to time.Time) sales.Series {
	t.Helper()
	s, err := b.Range(from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// series returns the figures body's #series script holds, and fails t when
// it holds none.
func series(t *testing.T, body string) sales.Series {
	t.Helper()
	m := seriesScript.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no #series script")
	}
	var s sales.Series
	if err := json.Unmarshal([]byte(m[1]), &s); err != nil {
		t.Fatalf("#series: %v", err)
	}
	return s
}

// serve serves a GET of path from h and returns what it wrote.
func serve(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}
