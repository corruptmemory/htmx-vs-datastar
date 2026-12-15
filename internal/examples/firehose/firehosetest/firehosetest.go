// Package firehosetest holds what the tests of example 12's columns share:
// the page's copy, readers of the table and the controls that a page, an
// answer or a stream event shows, the requests each column's page sends,
// and checks that every column must pass.
package firehosetest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// Two lab sessions, as two browsers have.
const (
	SessA = session.ID("0123456789abcdef0123456789abcdef")
	SessB = session.ID("fedcba9876543210fedcba9876543210")
)

// Seed is the seed of every hose a check makes.
const Seed = 1

// Stopped is the status line of a session that is not running.
const Stopped = "Stopped."

// Running returns the status line of a session running at rate updates a
// second.
func Running(rate int) string { return "Running at " + strconv.Itoa(rate) + " a second." }

// StatusOf returns the status line that s shows.
func StatusOf(s firehose.Status) string {
	if s.Running {
		return Running(s.Rate)
	}
	return Stopped
}

// Group writes n, which must not be negative, with its thousands grouped by
// commas: 1234 becomes "1,234".
func Group(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Page is what a page shows beyond its table: the rates the rate choice
// offers, in order, the one selected, whether it has a Start and a Stop
// button, and the status line.
type Page struct {
	Rates       []int
	Selected    int
	Start, Stop bool
	Status      string
}

var (
	tableRE   = regexp.MustCompile(`(?s)<table id="hose">.*?</table>`)
	captionRE = regexp.MustCompile(`^<table id="hose"><caption>Update ([0-9,]+)</caption>`)
	headRE    = regexp.MustCompile(`<thead><tr><td></td><th>A</th><th>B</th><th>C</th><th>D</th><th>E</th><th>F</th><th>G</th><th>H</th><th>I</th><th>J</th></tr></thead>`)
	rowRE     = regexp.MustCompile(`<tr><th>Row (\d+)</th>((?:<td>[0-9,]+</td>){10})</tr>`)
	cellRE    = regexp.MustCompile(`<td>([0-9,]+)</td>`)
	bodyRE    = regexp.MustCompile(`(?s)<tbody>(.*)</tbody></table>$`)
	selectRE  = regexp.MustCompile(`(?s)<label>Updates a second <select\b[^>]*>(.*?)</select></label>`)
	optionRE  = regexp.MustCompile(`<option( selected)?>(\d+)</option>`)
	startRE   = regexp.MustCompile(`<button\b[^>]*>Start</button>`)
	stopRE    = regexp.MustCompile(`<button\b[^>]*>Stop</button>`)
	statusRE  = regexp.MustCompile(`<p id="status" role="status"[^>]*>([^<]*)</p>`)
)

// number reads s, a whole number from 0 written as [Group] writes it,
// failing t when it is not one.
func number(t testing.TB, s string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil || n < 0 || Group(n) != s {
		t.Fatalf("%q is not a whole number grouped by commas", s)
	}
	return n
}

// ParseTable reads s, HTML that is exactly one table: <table id="hose">,
// captioned "Update" and the update number, with a header row naming the
// columns A to J after an empty corner cell, and rows "Row 1" to "Row 50",
// each a row header and ten cells of whole numbers from 0 to
// [firehose.MaxValue] grouped by commas. It returns the table, failing t
// when s is anything else.
func ParseTable(t testing.TB, s string) firehose.Table {
	t.Helper()
	caption := captionRE.FindStringSubmatch(s)
	if caption == nil || !strings.HasSuffix(s, "</table>") || strings.Count(s, "<table") != 1 {
		t.Fatalf("not one table captioned Update N: %.300q", s)
	}
	if !headRE.MatchString(s) {
		t.Fatalf("table without the header row A to J: %.300q", s)
	}
	body := bodyRE.FindStringSubmatch(s)
	if body == nil {
		t.Fatalf("table without a body ending it: %.300q", s)
	}
	var tb firehose.Table
	tb.Update = number(t, caption[1])
	rows := rowRE.FindAllStringSubmatch(body[1], -1)
	if len(rows) != firehose.Rows || strings.Join(rowRE.FindAllString(body[1], -1), "") != body[1] {
		t.Fatalf("table body of %d rows, want %d rows of a header and ten cells each and nothing else: %.300q", len(rows), firehose.Rows, body[1])
	}
	for r, row := range rows {
		if row[1] != strconv.Itoa(r+1) {
			t.Fatalf("row %d is headed Row %s", r+1, row[1])
		}
		for c, cell := range cellRE.FindAllStringSubmatch(row[2], -1) {
			v := number(t, cell[1])
			if v > firehose.MaxValue {
				t.Fatalf("row %d, column %d holds %d, more than %d", r+1, c+1, v, firehose.MaxValue)
			}
			tb.Cells[r][c] = v
		}
	}
	return tb
}

// FindTable returns the one table in s, read by [ParseTable], failing t
// when s holds none or more than one.
func FindTable(t testing.TB, s string) firehose.Table {
	t.Helper()
	all := tableRE.FindAllString(s, -1)
	if len(all) != 1 {
		t.Fatalf("%d tables, want 1: %.300q", len(all), s)
	}
	return ParseTable(t, all[0])
}

// ParsePage reads what s, a page, shows beyond its table: the rate choice,
// labelled "Updates a second", the Start and Stop buttons, and the status
// line, a live region. It fails t when the page has no rate choice or no
// status line, or more than one of either.
func ParsePage(t testing.TB, s string) Page {
	t.Helper()
	sel := selectRE.FindAllStringSubmatch(s, -1)
	if len(sel) != 1 {
		t.Fatalf("%d rate choices labelled \"Updates a second\", want 1: %.400q", len(sel), s)
	}
	status := statusRE.FindAllStringSubmatch(s, -1)
	if len(status) != 1 {
		t.Fatalf("%d status lines, want 1", len(status))
	}
	p := Page{Start: startRE.MatchString(s), Stop: stopRE.MatchString(s), Status: status[0][1]}
	for _, o := range optionRE.FindAllStringSubmatch(sel[0][1], -1) {
		rate, _ := strconv.Atoi(o[2])
		p.Rates = append(p.Rates, rate)
		if o[1] != "" {
			if p.Selected != 0 {
				t.Errorf("the rate choice selects both %d and %d", p.Selected, rate)
			}
			p.Selected = rate
		}
	}
	return p
}

// Status returns the status of sess in hose and its table, failing t when
// the hose is closed.
func Status(t testing.TB, hose *firehose.Hose, sess session.ID) (firehose.Status, firehose.Table) {
	t.Helper()
	s, tb, err := hose.Status(sess)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	return s, tb
}

// In returns r with sess as its lab session.
func In(sess session.ID, r *http.Request) *http.Request {
	return r.WithContext(session.With(r.Context(), sess))
}

// Request returns a request with method, path and, when not empty, body of
// content type ct.
func Request(method, path, ct, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	return r
}

// Serve serves r from h, in session sess, and returns what h wrote.
func Serve(h http.Handler, sess session.ID, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, In(sess, r))
	return rec
}

// GetPage returns the page h serves to sess, failing t unless it is 200
// text/html.
func GetPage(t testing.TB, h http.Handler, sess session.ID) string {
	t.Helper()
	rec := Serve(h, sess, httptest.NewRequest("GET", "/", nil))
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET / = %d %q %.200q, want 200 text/html", rec.Code, ct, rec.Body.String())
	}
	return rec.Body.String()
}

// Stream is a stream request that a handler serves in a goroutine of a
// testing/synctest bubble.
type Stream struct {
	rec    *httptest.ResponseRecorder
	cancel context.CancelFunc
	done   chan struct{}
}

// OpenStream serves r, a stream request, from h in session sess, in a new
// goroutine of the bubble, with a context derived from t's, then waits
// until every goroutine in the bubble is blocked. The request ends at the
// latest when t's cleanup runs.
func OpenStream(t testing.TB, h http.Handler, sess session.ID, r *http.Request) *Stream {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	s := &Stream{rec: httptest.NewRecorder(), cancel: cancel, done: make(chan struct{})}
	r = r.WithContext(session.With(ctx, sess))
	go func() {
		defer close(s.done)
		h.ServeHTTP(s.rec, r)
	}()
	t.Cleanup(s.Close)
	synctest.Wait()
	return s
}

// Close ends the request, waits for the handler to return, then waits until
// every goroutine in the bubble is blocked. It may be called more than once.
func (s *Stream) Close() {
	s.cancel()
	<-s.done
	synctest.Wait()
}

// Ended reports whether the handler has returned.
func (s *Stream) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// Recorder returns the recorder the handler writes to. Read it only while
// every other goroutine in the bubble is blocked, as after synctest.Wait.
func (s *Stream) Recorder() *httptest.ResponseRecorder { return s.rec }

// Messages returns the data of each unnamed event sent so far, as htmx's
// hx-sse swaps it, failing t for a named event or one with an id or a
// retry. Call it only while every other goroutine in the bubble is blocked.
func (s *Stream) Messages(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, e := range ssetest.Parse(t, s.rec.Body.Bytes()) {
		if e.Name != "" || e.ID != "" || e.Retry != 0 {
			t.Fatalf("event %+v, want unnamed messages with data alone", e)
		}
		out = append(out, e.Data)
	}
	return out
}

// Events returns the HTML of each datastar-patch-elements event sent so far,
// failing t for any other event, or one that names a selector or a mode, so
// that Datastar morphs the HTML into the element with its id. Call it only
// while every other goroutine in the bubble is blocked.
func (s *Stream) Events(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, e := range ssetest.Parse(t, s.rec.Body.Bytes()) {
		if e.Name != "datastar-patch-elements" || e.ID != "" || e.Retry != 0 {
			t.Fatalf("event %+v, want datastar-patch-elements with data alone", e)
		}
		var lines []string
		for _, line := range strings.Split(e.Data, "\n") {
			v, ok := strings.CutPrefix(line, "elements ")
			if !ok {
				t.Fatalf("data line %q, want only elements lines", line)
			}
			lines = append(lines, v)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return out
}
