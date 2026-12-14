// Package livelisttest holds what the tests of example 10's columns share:
// the page's copy, a stream request served in a testing/synctest bubble, and
// a reader of the list a page or a stream event shows.
package livelisttest

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// The error line's copy, one for each refusal the page can cause.
const (
	Empty = "Type something to add."
	Full  = "The list is full: 50 items."
	Gone  = "That item is no longer on the list."
)

// Hostile is item text that must show as typed, escaped, everywhere it
// appears.
const Hostile = `<b>&amp;"'`

// Start is the list a new or reset list shows: three items added by Ada.
var Start = []Item{
	{Text: "Book the meeting room", By: "Ada"},
	{Text: "Order printer paper", By: "Ada"},
	{Text: "Water the plants", By: "Ada"},
}

// Item is one item as a page shows it.
type Item struct {
	Text string
	Done bool
	By   string
}

// List is the list as a page shows it: the connected count and the items.
type List struct {
	Connected int
	Items     []Item
}

var (
	connectedRE = regexp.MustCompile(`Connected: (\d+)<`)
	itemRE      = regexp.MustCompile(`(?s)<li\b[^>]*>(.*?)</li>`)
	boxRE       = regexp.MustCompile(`<input type="checkbox"([^>]*)>`)
	checkedRE   = regexp.MustCompile(` checked(?:[\s/>]|$)`)
	textRE      = regexp.MustCompile(`(?s)<label><input [^>]*>(.*?)</label>`)
	byRE        = regexp.MustCompile(`added by ([^<]*)</span>`)
	deleteRE    = regexp.MustCompile(`<button [^>]*aria-label="Delete ([^"]*)"[^>]*>Delete</button>`)
)

// Parse reads the list that s, HTML as a page or a stream event carries it,
// shows: the connected count and each item's text, done box and author. It
// fails t when s shows no count, or an item without a done box labelled by
// its text, an author, or a Delete button named for the item.
func Parse(t testing.TB, s string) List {
	t.Helper()
	m := connectedRE.FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("no connected count in %.300q", s)
	}
	var l List
	l.Connected, _ = strconv.Atoi(m[1])
	for _, li := range itemRE.FindAllStringSubmatch(s, -1) {
		box, text, by, del := boxRE.FindStringSubmatch(li[1]), textRE.FindStringSubmatch(li[1]), byRE.FindStringSubmatch(li[1]), deleteRE.FindStringSubmatch(li[1])
		if box == nil || text == nil || by == nil || del == nil {
			t.Fatalf("item %q lacks a done box in a label with its text, an author or a Delete button", li[1])
		}
		it := Item{
			Text: html.UnescapeString(strings.TrimSpace(text[1])),
			Done: checkedRE.MatchString(box[1]),
			By:   html.UnescapeString(by[1]),
		}
		if name := html.UnescapeString(del[1]); name != it.Text {
			t.Errorf("Delete button named %q for the item %q", "Delete "+name, it.Text)
		}
		l.Items = append(l.Items, it)
	}
	return l
}

// Equal reports whether a and b show the same count and items.
func Equal(a, b List) bool {
	if a.Connected != b.Connected || len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		if a.Items[i] != b.Items[i] {
			return false
		}
	}
	return true
}

// With returns the starting items followed by more, with connected as the
// count.
func With(connected int, more ...Item) List {
	return List{Connected: connected, Items: append(append([]Item(nil), Start...), more...)}
}

// Of returns the list v holds, as a page shows it.
func Of(v livelist.View) List {
	l := List{Connected: v.Connected}
	for _, it := range v.Items {
		l.Items = append(l.Items, Item{Text: it.Text, Done: it.Done, By: it.By})
	}
	return l
}

// View returns what list holds, failing t when it is closed.
func View(t testing.TB, list *livelist.List) livelist.View {
	t.Helper()
	v, err := list.View()
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	return v
}

// Fill adds items to list, by Ada, until it holds [livelist.MaxItems].
func Fill(t testing.TB, list *livelist.List) {
	t.Helper()
	for n := len(View(t, list).Items); n < livelist.MaxItems; n++ {
		if _, err := list.Add("Item "+strconv.Itoa(n+1), "Ada"); err != nil {
			t.Fatalf("Add item %d: %v", n+1, err)
		}
	}
}

// Stream is a GET /stream request that a handler serves in a goroutine of a
// testing/synctest bubble.
type Stream struct {
	rec    *httptest.ResponseRecorder
	cancel context.CancelFunc
	done   chan struct{}
}

// Open serves GET /stream from h in a new goroutine of the bubble, with a
// context derived from t's, then waits until every goroutine in the bubble
// is blocked. The request ends at the latest when t's cleanup runs.
func Open(t testing.TB, h http.Handler) *Stream {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	s := &Stream{rec: httptest.NewRecorder(), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		h.ServeHTTP(s.rec, httptest.NewRequestWithContext(ctx, "GET", "/stream", nil))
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

// Lists returns the list each event sent so far shows, read by htmlOf from
// the event's data. Call it only while every other goroutine in the bubble
// is blocked, as after synctest.Wait.
func (s *Stream) Lists(t testing.TB, htmlOf func(t testing.TB, data string) string) []List {
	t.Helper()
	var lists []List
	for _, e := range ssetest.Parse(t, s.rec.Body.Bytes()) {
		lists = append(lists, Parse(t, htmlOf(t, e.Data)))
	}
	return lists
}

// DatastarHTML returns the HTML that data, the data of a
// datastar-patch-elements event, patches by id, failing t when the event
// names a selector or a mode.
func DatastarHTML(t testing.TB, data string) string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(data, "\n") {
		v, ok := strings.CutPrefix(line, "elements ")
		if !ok {
			t.Fatalf("data line %q, want only elements lines", line)
		}
		lines = append(lines, v)
	}
	return strings.Join(lines, "\n")
}

// PlainHTML returns data, the HTML of an unnamed event.
func PlainHTML(_ testing.TB, data string) string { return data }

// Serve serves h a request with method, path and, when not empty, body of
// content type ct, and returns what it wrote.
func Serve(h http.Handler, method, path, ct, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", ct)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
