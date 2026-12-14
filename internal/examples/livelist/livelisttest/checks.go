package livelisttest

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// Column says how the page of one column talks to its handler: the
// requests it sends and how it reads the answers.
type Column struct {
	// Name is the column's name, such as "ds-sdk", which its log lines
	// carry.
	Name string
	// Base is the path the handler is served at.
	Base string
	// New returns the column's handler, served at base, over list.
	New func(base string, list *livelist.List) http.Handler
	// Add, Done and Delete return the requests the page sends to add text
	// as user, to set item id done or not done, and to delete item id.
	Add    func(user, text string) *http.Request
	Done   func(id string, done bool) *http.Request
	Delete func(id string) *http.Request
	// Answer reads the answer to an action, an add when add is set, that
	// the list carried out, or refused with refusal, one of [Empty], [Full]
	// and [Gone]. It returns the error line the answer sets. It fails t
	// when the answer is not one the page reads that way, or when it does
	// not empty the add field after an add carried out, or does at any
	// other time.
	Answer func(t testing.TB, rec *httptest.ResponseRecorder, refusal string, add bool) string
	// HTMLOf returns the HTML a stream event's data carries.
	HTMLOf func(t testing.TB, data string) string
	// HandMade are requests the page never sends whose input is malformed.
	// Each must be answered 400.
	HandMade []*http.Request
}

// Datastar returns the Datastar column called name, served at base by the
// handler new makes. Its add posts the signals, {"text": …}, to
// /add?user=<user>; a done box posts to /items/<id>/done?done=true or
// false, and a Delete button deletes /items/<id>, each carrying the
// signals as the page sends them. A done box or a Delete the list carries
// out is answered 204 with no body, the click that sent it having emptied
// the error line; every other answer is 200 application/json, signals that
// set the error line, _error, and after an add carried out, empty the
// field, text.
func Datastar(name, base string, new func(string, *livelist.List) http.Handler) Column {
	return Column{
		Name: name,
		Base: base,
		New:  new,
		Add: func(user, text string) *http.Request {
			b, _ := json.Marshal(map[string]string{"text": text})
			return request("POST", "/add?user="+url.QueryEscape(user), "application/json", string(b))
		},
		Done: func(id string, done bool) *http.Request {
			return request("POST", "/items/"+id+"/done?done="+strconv.FormatBool(done), "application/json", `{"text":""}`)
		},
		Delete: func(id string) *http.Request {
			return request("DELETE", "/items/"+id+"?datastar="+url.QueryEscape(`{"text":""}`), "", "")
		},
		Answer: datastarAnswer,
		HTMLOf: DatastarHTML,
		HandMade: []*http.Request{
			request("POST", "/add?user=Bea", "application/json", `{"text":`),
			request("POST", "/add?user=Bea", "application/json", `{"text":7}`),
			request("POST", "/items/1/done?done=maybe", "application/json", `{}`),
			request("POST", "/items/1/done", "application/json", `{}`),
			request("POST", "/items/x/done?done=true", "application/json", `{}`),
			request("POST", "/items/-1/done?done=true", "application/json", `{}`),
			request("POST", "/items/1.5/done?done=true", "application/json", `{}`),
			request("POST", "/items/99999999999999999999/done?done=true", "application/json", `{}`),
			request("DELETE", "/items/x", "", ""),
			request("DELETE", "/items/-2", "", ""),
		},
	}
}

// datastarAnswer reads a Datastar column's answer. A done box or a Delete
// the list carried out is answered 204 with no body, and the error line,
// emptied by the click that sent it, stays empty. Any other answer is 200,
// application/json, whose _error signal is the error line, and whose text
// signal, there only after an add carried out, empties the add field.
func datastarAnswer(t testing.TB, rec *httptest.ResponseRecorder, refusal string, add bool) string {
	t.Helper()
	if !add && refusal == "" {
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("answer %d %.120q, want 204 with no body", rec.Code, rec.Body.String())
		}
		return ""
	}
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || ct != "application/json" {
		t.Fatalf("answer %d %q %.120q, want 200 application/json", rec.Code, ct, rec.Body.String())
	}
	var signals map[string]*string
	if err := json.Unmarshal(rec.Body.Bytes(), &signals); err != nil {
		t.Fatalf("answer %q: %v", rec.Body.String(), err)
	}
	line, ok := signals["_error"]
	if !ok || line == nil {
		t.Fatalf("answer %q sets no _error signal", rec.Body.String())
	}
	text, cleared := signals["text"]
	if want := add && refusal == ""; cleared != want || cleared && (text == nil || *text != "") {
		t.Errorf("answer %q: want the add field emptied: %v", rec.Body.String(), want)
	}
	if len(signals) > 2 || len(signals) == 2 && !cleared {
		t.Errorf("answer %q sets signals beyond _error and text", rec.Body.String())
	}
	return *line
}

// HTMX returns the htmx column, served at base by the handler new makes. Its
// add posts the form field text to /add?user=<user>; a done box posts its
// field done, "on" when checked and absent when not, to /items/<id>/done,
// and a Delete button deletes /items/<id>. An action carried out is
// answered 200 with no body, which empties the error line; a refusal is
// answered with its copy as the body, 422 for empty text, 409 for a full
// list and 404 for an item that is gone. An add answered 200 resets the
// form.
func HTMX(base string, new func(string, *livelist.List) http.Handler) Column {
	const form = "application/x-www-form-urlencoded"
	return Column{
		Name: "htmx",
		Base: base,
		New:  new,
		Add: func(user, text string) *http.Request {
			return request("POST", "/add?user="+url.QueryEscape(user), form, url.Values{"text": {text}}.Encode())
		},
		Done: func(id string, done bool) *http.Request {
			body := ""
			if done {
				body = "done=on"
			}
			return request("POST", "/items/"+id+"/done", form, body)
		},
		Delete: func(id string) *http.Request { return request("DELETE", "/items/"+id, "", "") },
		Answer: htmxAnswer,
		HTMLOf: PlainHTML,
		HandMade: []*http.Request{
			request("POST", "/items/1/done", form, "done=maybe"),
			request("POST", "/items/x/done", form, "done=on"),
			request("POST", "/items/-1/done", form, "done=on"),
			request("POST", "/items/1.5/done", form, "done=on"),
			request("POST", "/items/99999999999999999999/done", form, "done=on"),
			request("DELETE", "/items/x", "", ""),
			request("DELETE", "/items/-2", "", ""),
		},
	}
}

// htmxStatus is the status the htmx column answers each refusal with.
var htmxStatus = map[string]int{"": http.StatusOK, Empty: http.StatusUnprocessableEntity, Full: http.StatusConflict, Gone: http.StatusNotFound}

// htmxAnswer reads the htmx column's answer: its body is the error line,
// with the status for the refusal. The add form resets itself after a 200
// answer, so the status alone says whether the field is emptied.
func htmxAnswer(t testing.TB, rec *httptest.ResponseRecorder, refusal string, _ bool) string {
	t.Helper()
	if want := htmxStatus[refusal]; rec.Code != want {
		t.Errorf("answer %d %.120q, want %d", rec.Code, rec.Body.String(), want)
	}
	if ct := rec.Header().Get("Content-Type"); rec.Body.Len() > 0 && !strings.HasPrefix(ct, "text/html") {
		t.Errorf("answer of type %q, want text/html", ct)
	}
	return html.UnescapeString(rec.Body.String())
}

// request returns a request with method, path and, when not empty, body of
// content type ct.
func request(method, path, ct, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	return r
}

// serve serves r from h and returns what it wrote.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// CheckPage serves c the page and checks it: the list with its three items
// and the count at render time, the pane's user, named by the user query
// parameter when it is 1 to 12 ASCII letters and Ada otherwise, and an add
// that names that user.
func CheckPage(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name, query, user string
		streams           int // open subscriptions when the page renders
	}{
		{"no user", "", "Ada", 0},
		{"Bea", "?user=Bea", "Bea", 0},
		{"a script", "?user=%3Cscript%3E", "Ada", 0},
		{"too long", "?user=Abcdefghijklm", "Ada", 0},
		{"twelve letters", "?user=Abcdefghijkl", "Abcdefghijkl", 0},
		{"with a stream open", "?user=Cy", "Cy", 1},
		{"with two streams open", "", "Ada", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				list := livelist.New()
				defer list.Close()
				for range tt.streams {
					_, leave, err := list.Subscribe()
					if err != nil {
						t.Fatal(err)
					}
					defer leave()
				}
				rec := serve(c.New(c.Base, list), request("GET", "/"+tt.query, "", ""))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET /%s = %d, want 200", tt.query, rec.Code)
				}
				raw := rec.Body.String()
				if got, want := Parse(t, raw), With(tt.streams); !Equal(got, want) {
					t.Errorf("page shows %+v, want %+v", got, want)
				}
				if want := "<p>You are " + tt.user + ".</p>"; !strings.Contains(raw, want) {
					t.Errorf("page does not say %q", want)
				}
				if want := c.Base + "/add?user=" + tt.user; !strings.Contains(html.UnescapeString(raw), want) {
					t.Errorf("page does not add at %s", want)
				}
				if strings.Contains(raw, "<script>") {
					t.Error("page holds an unescaped <script>")
				}
			})
		})
	}
}

// CheckStream checks c's stream: its first event shows the whole list and
// the count; a change made by another goroutine is the next event; a second
// stream makes every open stream's count 2, and ending it brings the first
// back to 1.
func CheckStream(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		list := livelist.New()
		defer list.Close()
		h := c.New(c.Base, list)

		a := Open(t, h)
		if got := a.Lists(t, c.HTMLOf); len(got) != 1 || !Equal(got[0], With(1)) {
			t.Fatalf("stream A opened with %+v, want one event of %+v", got, With(1))
		}
		if ct := a.Recorder().Header().Get("Content-Type"); ct != "text/event-stream" {
			t.Errorf("stream answered %q, want text/event-stream", ct)
		}

		go func() {
			if _, err := list.Add("Milk", "Bea"); err != nil {
				t.Errorf("Add: %v", err)
			}
		}()
		synctest.Wait()
		milk := Item{Text: "Milk", By: "Bea"}
		if got := a.Lists(t, c.HTMLOf); len(got) != 2 || !Equal(got[1], With(1, milk)) {
			t.Fatalf("after an add stream A sent %+v, want a second event of %+v", got, With(1, milk))
		}

		b := Open(t, h)
		if got := b.Lists(t, c.HTMLOf); len(got) != 1 || !Equal(got[0], With(2, milk)) {
			t.Errorf("stream B opened with %+v, want one event of %+v", got, With(2, milk))
		}
		if got := a.Lists(t, c.HTMLOf); len(got) != 3 || !Equal(got[2], With(2, milk)) {
			t.Errorf("once B opened stream A sent %+v, want a third event of %+v", got, With(2, milk))
		}

		b.Close()
		if got := a.Lists(t, c.HTMLOf); len(got) != 4 || !Equal(got[3], With(1, milk)) {
			t.Errorf("once B ended stream A sent %+v, want a fourth event of %+v", got, With(1, milk))
		}
		if a.Ended() {
			t.Error("stream A ended by itself")
		}
		a.Close()
		if n := View(t, list).Connected; n != 0 {
			t.Errorf("after both streams ended: %d connected, want 0", n)
		}
	})
}

// CheckActions checks c's adds, done boxes and deletes: what each changes,
// the error line and add field its answer sets, and that each refusal the
// page can cause, an item that is gone included, changes nothing. Then
// every hand-made request with malformed input is answered 400, changing
// nothing.
func CheckActions(t *testing.T, c Column) {
	t.Helper()
	long := strings.Repeat("x", 10_000)
	tests := []struct {
		name    string
		setup   func(t testing.TB, list *livelist.List)
		action  func(c Column) *http.Request
		refusal string // the error line, empty when the list carries the action out
		want    func() List
	}{
		{"add", nil, func(c Column) *http.Request { return c.Add("Bea", "Milk") }, "",
			func() List { return With(0, Item{Text: "Milk", By: "Bea"}) }},
		{"add normalized", nil, func(c Column) *http.Request { return c.Add("Cy", "  Milk\x07 and\x00 bread\t ") }, "",
			func() List { return With(0, Item{Text: "Milk and bread", By: "Cy"}) }},
		{"add by an unnamed user", nil, func(c Column) *http.Request { return c.Add("", "Milk") }, "",
			func() List { return With(0, Item{Text: "Milk", By: "Ada"}) }},
		{"add by a hostile user", nil, func(c Column) *http.Request { return c.Add("<script>", "Milk") }, "",
			func() List { return With(0, Item{Text: "Milk", By: "Ada"}) }},
		{"add hostile text", nil, func(c Column) *http.Request { return c.Add("Bea", Hostile) }, "",
			func() List { return With(0, Item{Text: Hostile, By: "Bea"}) }},
		{"add 10,000 characters", nil, func(c Column) *http.Request { return c.Add("Bea", long) }, "",
			func() List { return With(0, Item{Text: long[:livelist.MaxText], By: "Bea"}) }},
		{"add spaces", nil, func(c Column) *http.Request { return c.Add("Bea", "   \t ") }, Empty,
			func() List { return With(0) }},
		{"add control characters", nil, func(c Column) *http.Request { return c.Add("Bea", "\x00\x07\x1b") }, Empty,
			func() List { return With(0) }},
		{"add nothing", nil, func(c Column) *http.Request { return c.Add("Bea", "") }, Empty,
			func() List { return With(0) }},
		{"add to a full list", Fill, func(c Column) *http.Request { return c.Add("Bea", "Milk") }, Full,
			func() List { return full() }},
		{"done", nil, func(c Column) *http.Request { return c.Done("2", true) }, "",
			func() List { l := With(0); l.Items[1].Done = true; return l }},
		{"not done", markDone(2), func(c Column) *http.Request { return c.Done("2", false) }, "",
			func() List { return With(0) }},
		{"done again", markDone(2), func(c Column) *http.Request { return c.Done("2", true) }, "",
			func() List { l := With(0); l.Items[1].Done = true; return l }},
		{"done, an item deleted", deleteItem(2), func(c Column) *http.Request { return c.Done("2", true) }, Gone,
			func() List { l := With(0); l.Items = append(l.Items[:1], l.Items[2:]...); return l }},
		{"done, an id never on the list", nil, func(c Column) *http.Request { return c.Done("99", true) }, Gone,
			func() List { return With(0) }},
		{"delete", nil, func(c Column) *http.Request { return c.Delete("2") }, "",
			func() List { l := With(0); l.Items = append(l.Items[:1], l.Items[2:]...); return l }},
		{"delete again", deleteItem(2), func(c Column) *http.Request { return c.Delete("2") }, Gone,
			func() List { l := With(0); l.Items = append(l.Items[:1], l.Items[2:]...); return l }},
		{"delete id 0", nil, func(c Column) *http.Request { return c.Delete("0") }, Gone,
			func() List { return With(0) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				list := livelist.New()
				defer list.Close()
				if tt.setup != nil {
					tt.setup(t, list)
				}
				rec := serve(c.New(c.Base, list), tt.action(c))
				if line := c.Answer(t, rec, tt.refusal, strings.HasPrefix(tt.name, "add")); line != tt.refusal {
					t.Errorf("error line %q, want %q", line, tt.refusal)
				}
				if got, want := Of(View(t, list)), tt.want(); !Equal(got, want) {
					t.Errorf("list holds %+v, want %+v", got, want)
				}
			})
		})
	}
	t.Run("hand-made", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			list := livelist.New()
			defer list.Close()
			h := c.New(c.Base, list)
			for _, r := range c.HandMade {
				rec := serve(h, r)
				if rec.Code != http.StatusBadRequest {
					t.Errorf("%s %s = %d %.80q, want 400", r.Method, r.URL, rec.Code, rec.Body.String())
				}
			}
			if got := Of(View(t, list)); !Equal(got, With(0)) {
				t.Errorf("after the hand-made requests the list holds %+v, want %+v", got, With(0))
			}
		})
	})
}

// full returns the list [Fill] makes.
func full() List {
	l := With(0)
	for n := len(l.Items); n < livelist.MaxItems; n++ {
		l.Items = append(l.Items, Item{Text: "Item " + strconv.Itoa(n+1), By: "Ada"})
	}
	return l
}

// markDone returns a setup that marks item id done.
func markDone(id int) func(testing.TB, *livelist.List) {
	return func(t testing.TB, list *livelist.List) {
		if err := list.SetDone(id, true); err != nil {
			t.Fatal(err)
		}
	}
}

// deleteItem returns a setup that deletes item id.
func deleteItem(id int) func(testing.TB, *livelist.List) {
	return func(t testing.TB, list *livelist.List) {
		if err := list.Delete(id); err != nil {
			t.Fatal(err)
		}
	}
}

// CheckEscaped adds [Hostile] text through c and checks that the page and
// the stream show it escaped, in the item's label and its Delete button's
// name, and never as markup.
func CheckEscaped(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		list := livelist.New()
		defer list.Close()
		h := c.New(c.Base, list)
		c.Answer(t, serve(h, c.Add("Bea", Hostile)), "", true)
		page := serve(h, request("GET", "/", "", "")).Body.String()
		s := Open(t, h)
		events := ssetest.Parse(t, s.Recorder().Body.Bytes())
		if len(events) == 0 {
			t.Fatal("the stream sent nothing")
		}
		for name, got := range map[string]string{"page": page, "stream": c.HTMLOf(t, events[0].Data)} {
			if strings.Contains(got, Hostile) || strings.Contains(got, "<b>") {
				t.Errorf("%s shows the text as markup: %.400q", name, got)
			}
			escaped := html.EscapeString(Hostile)
			if want := `aria-label="Delete ` + escaped + `"`; !strings.Contains(got, want) {
				t.Errorf("%s does not name the Delete button %s", name, want)
			}
			if want := "> " + escaped + "</label>"; !strings.Contains(got, want) {
				t.Errorf("%s does not label the done box %s", name, want)
			}
			if items := Parse(t, got).Items; len(items) != 4 || items[3].Text != Hostile {
				t.Errorf("%s shows %+v, want the fourth item %q", name, items, Hostile)
			}
		}
	})
}

// CheckClosed checks c over a closed list: the page, the stream and every
// action are answered 503, and no stream starts.
func CheckClosed(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		list := livelist.New()
		list.Close()
		h := c.New(c.Base, list)
		for _, r := range []*http.Request{
			request("GET", "/", "", ""),
			request("GET", "/stream", "", ""),
			c.Add("Bea", "Milk"),
			c.Done("1", true),
			c.Delete("1"),
		} {
			rec := serve(h, r)
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s %s on a closed list = %d %.80q, want 503", r.Method, r.URL, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct == "text/event-stream" {
				t.Errorf("%s %s on a closed list started a stream", r.Method, r.URL)
			}
		}
	})
}

// CheckClosedWhileStreaming closes the list while c's stream is open: the
// stream ends by itself.
func CheckClosedWhileStreaming(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		list := livelist.New()
		s := Open(t, c.New(c.Base, list))
		list.Close()
		synctest.Wait()
		if !s.Ended() {
			t.Error("the stream stays open once its list is closed")
		}
	})
}

// CheckStreamFailure breaks c's stream at its first event, and at its
// second, sent for an add made a second after the stream opened: each time
// one log line names the example, the column and the path, and none when
// the client has gone.
func CheckStreamFailure(t *testing.T, c Column) {
	t.Helper()
	for _, sent := range []int{0, 1} {
		t.Run("after "+strconv.Itoa(sent)+" events", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				list := livelist.New()
				defer list.Close()
				if sent > 0 {
					time.AfterFunc(time.Second, func() {
						if _, err := list.Add("Milk", "Bea"); err != nil {
							t.Errorf("Add: %v", err)
						}
					})
				}
				ssetest.CheckStreamFailureAfter(t, c.New(c.Base, list), sent, func(ctx context.Context) *http.Request {
					return httptest.NewRequestWithContext(ctx, "GET", "/stream", nil)
				}, "livelist", c.Name, "/stream")
			})
		})
	}
}

// CheckWriteFailure breaks the write of the page, of an add's answer and of
// a refusal's: each answer that has a body logs one line naming the
// example, the column and the path, and none when the client has gone. An
// answer with no body writes nothing, so nothing fails and nothing is
// logged.
func CheckWriteFailure(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name    string
		request func() *http.Request
	}{
		{"page", func() *http.Request { return request("GET", "/", "", "") }},
		{"add", func() *http.Request { return c.Add("Bea", "Milk") }},
		{"refusal", func() *http.Request { return c.Delete("99") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				list := livelist.New()
				defer list.Close()
				h := c.New(c.Base, list)
				other := livelist.New()
				defer other.Close()
				hasBody := serve(c.New(c.Base, other), tt.request()).Body.Len() > 0
				buf := ssetest.CaptureLog(t)
				r := tt.request()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, r.WithContext(t.Context()))
				want, lines := "livelist "+c.Name+" "+r.URL.Path+": ", 0
				if hasBody {
					lines = 1
				}
				if got := buf.String(); strings.Count(got, "\n") != lines || lines == 1 && !strings.Contains(got, want) {
					t.Errorf("live context: log %q, want %d lines holding %q", got, lines, want)
				}
				buf.Reset()
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, tt.request().WithContext(ctx))
				if buf.Len() != 0 {
					t.Errorf("canceled context: log %q, want none", buf.String())
				}
			})
		})
	}
}
