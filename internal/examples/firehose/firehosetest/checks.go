package firehosetest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// newHose returns a hose of [Seed] on the system clock, which a bubble
// fakes, closed when t ends.
func newHose(t testing.TB) *firehose.Hose {
	t.Helper()
	hose := firehose.New(clock.System{}, Seed)
	t.Cleanup(hose.Close)
	return hose
}

// act serves r, an action, from h in sess and returns the status line its
// answer sets, read by c.Answer.
func act(t testing.TB, c Column, h http.Handler, sess session.ID, r *http.Request) string {
	t.Helper()
	rec, _ := ssetest.EndsUnaided(t, h, In(sess, r))
	return c.Answer(t, rec)
}

// sleep lets d pass in the bubble, then waits until every goroutine in it
// is blocked.
func sleep(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// CheckPage checks c's page: for a new session, the table of update 0,
// rows Row 1 to Row 50 and columns A to J, holding the hose's start table;
// the rate choice, labelled "Updates a second", offering 1, 5, 10, 20, 30
// and 60 with 10 selected; Start and Stop; the status line "Stopped."; and
// c's wiring. For a session running at 60 a second, after 1,260 updates,
// the page shows that rate selected, "Running at 60 a second." and the
// current table, captioned "Update 1,260".
func CheckPage(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)

		page := GetPage(t, h, SessA)
		_, start := Status(t, hose, SessA)
		if got := FindTable(t, page); got != start || got.Update != 0 {
			t.Errorf("page shows table %d, want the start table, update 0", got.Update)
		}
		want := Page{Rates: firehose.Rates, Selected: 10, Start: true, Stop: true, Status: Stopped}
		if got := ParsePage(t, page); !slices.Equal(got.Rates, want.Rates) || got.Selected != want.Selected || got.Start != want.Start || got.Stop != want.Stop || got.Status != want.Status {
			t.Errorf("page shows %+v, want %+v", got, want)
		}
		for _, w := range c.Wiring {
			if !strings.Contains(page, w) {
				t.Errorf("page lacks %s", w)
			}
		}

		if err := hose.SetRate(SessA, 60); err != nil {
			t.Fatal(err)
		}
		if err := hose.Start(SessA); err != nil {
			t.Fatal(err)
		}
		sub, err := hose.Subscribe(SessA)
		if err != nil {
			t.Fatal(err)
		}
		sleep(21 * time.Second)
		sub.Close()
		synctest.Wait()
		page = GetPage(t, h, SessA)
		_, now := Status(t, hose, SessA)
		if now.Update != 1260 {
			t.Fatalf("the hose made %d updates in 21 s at 60 a second, want 1260", now.Update)
		}
		if got := FindTable(t, page); got != now {
			t.Errorf("page shows table %d, want the current table, %d", got.Update, now.Update)
		}
		if !strings.Contains(page, "<caption>Update 1,260</caption>") {
			t.Error(`page lacks the caption "Update 1,260"`)
		}
		if got := ParsePage(t, page); got.Selected != 60 || got.Status != Running(60) {
			t.Errorf("page selects %d and says %q, want 60 and %q", got.Selected, got.Status, Running(60))
		}
	})
}

// CheckActions runs Start, Stop and rate changes through c, each from the
// state the last left, every rate of [firehose.Rates] among them. Each
// answer sets the status line of the session's new state, and the session's
// status changes as the action asks.
func CheckActions(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name    string
		request func() *http.Request
		rate    int
		running bool
	}{
		{"start", c.Start, 10, true},
		{"start again", c.Start, 10, true},
		{"rate 60 while running", func() *http.Request { return c.Rate("60") }, 60, true},
		{"rate 60 again", func() *http.Request { return c.Rate("60") }, 60, true},
		{"stop", c.Stop, 60, false},
		{"stop again", c.Stop, 60, false},
		{"rate 5 while stopped", func() *http.Request { return c.Rate("5") }, 5, false},
		{"start at 5", c.Start, 5, true},
		{"rate 1", func() *http.Request { return c.Rate("1") }, 1, true},
		{"rate 20", func() *http.Request { return c.Rate("20") }, 20, true},
		{"rate 30", func() *http.Request { return c.Rate("30") }, 30, true},
		{"rate 10", func() *http.Request { return c.Rate("10") }, 10, true},
	}
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)
		for _, tt := range tests {
			line := act(t, c, h, SessA, tt.request())
			s, _ := Status(t, hose, SessA)
			if s.Rate != tt.rate || s.Running != tt.running {
				t.Errorf("%s: rate %d, running %v, want %d, %v", tt.name, s.Rate, s.Running, tt.rate, tt.running)
			}
			if want := StatusOf(s); line != want {
				t.Errorf("%s: the answer sets the status line %q, want %q", tt.name, line, want)
			}
		}
	})
}

// CheckHandMade serves, to a session running at 20 a second, rates that
// are not among the choices and c's hand-made requests: each is answered
// 400, and the session keeps its rate and keeps running.
func CheckHandMade(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)
		act(t, c, h, SessA, c.Rate("20"))
		act(t, c, h, SessA, c.Start())
		var requests []*http.Request
		for _, v := range []string{"7", "x", "0", "-1", "2", "61", "100", ""} {
			requests = append(requests, c.Rate(v))
		}
		for _, r := range append(requests, c.HandMade...) {
			rec, _ := ssetest.EndsUnaided(t, h, In(SessA, r))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s %v = %d %.80q, want 400", r.Method, r.URL, r.Header.Get("Content-Type"), rec.Code, rec.Body.String())
			}
		}
		if s, _ := Status(t, hose, SessA); s.Rate != 20 || !s.Running {
			t.Errorf("after the hand-made requests: rate %d, running %v, want 20, true", s.Rate, s.Running)
		}
	})
}

// CheckStream checks c's update stream, GET <base>/updates: it sends no
// event when it opens, and none in 5 s before Start. Started at 10 a
// second, each update arrives as exactly one event, the whole table with
// its caption, as the hose made it. A rate change to 60 reaches the same
// stream, which then sends 60 updates a second; after Stop it sends
// nothing more. The stream sends nothing but updates, and never ends by
// itself.
func CheckStream(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)
		s := OpenStream(t, h, SessA, c.Stream())
		if ct := s.Recorder().Header().Get("Content-Type"); ct != "text/event-stream" {
			t.Errorf("stream answered %q, want text/event-stream", ct)
		}
		if n := len(c.Read(s, t)); n != 0 {
			t.Fatalf("the stream sent %d events on opening, want none", n)
		}
		sleep(5 * time.Second)
		if n := len(c.Read(s, t)); n != 0 {
			t.Fatalf("the stream sent %d events before Start, want none", n)
		}

		act(t, c, h, SessA, c.Start())
		for i := 1; i <= 10; i++ {
			sleep(100 * time.Millisecond)
			events := c.Read(s, t)
			if len(events) != i {
				t.Fatalf("%d ms after Start: %d events, want %d", i*100, len(events), i)
			}
			_, now := Status(t, hose, SessA)
			if got := ParseTable(t, events[i-1]); got != now || got.Update != i {
				t.Errorf("event %d shows table %d, want the hose's table %d", i, got.Update, now.Update)
			}
		}

		if line := act(t, c, h, SessA, c.Rate("60")); line != Running(60) {
			t.Errorf("the rate change sets %q, want %q", line, Running(60))
		}
		sleep(time.Second)
		events := c.Read(s, t)
		if len(events) != 70 {
			t.Fatalf("1 s after the rate change to 60: %d events, want 70", len(events))
		}
		for i, e := range events[10:] {
			if got := ParseTable(t, e).Update; got != 11+i {
				t.Errorf("event %d shows update %d, want %d", 11+i, got, 11+i)
			}
		}
		_, now := Status(t, hose, SessA)
		if got := ParseTable(t, events[69]); got != now {
			t.Errorf("the last event shows table %d, want the hose's table %d", got.Update, now.Update)
		}

		act(t, c, h, SessA, c.Stop())
		sleep(5 * time.Second)
		if n := len(c.Read(s, t)); n != 70 {
			t.Errorf("5 s after Stop: %d events, want still 70", n)
		}
		if s.Ended() {
			t.Error("the stream ended by itself")
		}
	})
}

// CheckSessions checks that c keeps a hose per session: started in session
// A, session B stays stopped, and their pages say so.
func CheckSessions(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)
		act(t, c, h, SessA, c.Start())
		for _, tt := range []struct {
			sess session.ID
			want string
		}{
			{SessA, Running(10)},
			{SessB, Stopped},
		} {
			if got := ParsePage(t, GetPage(t, h, tt.sess)).Status; got != tt.want {
				t.Errorf("session %.4s…'s page says %q, want %q", tt.sess, got, tt.want)
			}
			if s, _ := Status(t, hose, tt.sess); StatusOf(s) != tt.want {
				t.Errorf("session %.4s… is %+v, want %q", tt.sess, s, tt.want)
			}
		}
	})
}

// CheckStreamFailure breaks c's stream, running at 10 a second, at its
// first event and at its second: each time one log line names the example,
// the column and the path, and none when the client has gone.
func CheckStreamFailure(t *testing.T, c Column) {
	t.Helper()
	for _, sent := range []int{0, 1} {
		t.Run("after "+strconv.Itoa(sent)+" events", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				hose := newHose(t)
				if err := hose.Start(SessA); err != nil {
					t.Fatal(err)
				}
				ssetest.CheckStreamFailureAfter(t, c.New(c.Base, hose), sent, func(ctx context.Context) *http.Request {
					return In(SessA, c.Stream().WithContext(ctx))
				}, "firehose", c.Name, "/updates")
			})
		})
	}
}

// CheckClosed checks c over a closed hose: the page, Start, Stop, a rate
// change and the update stream are answered 503, and no stream starts.
func CheckClosed(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := firehose.New(clock.System{}, Seed)
		hose.Close()
		h := c.New(c.Base, hose)
		for _, r := range []*http.Request{httptest.NewRequest("GET", "/", nil), c.Start(), c.Stop(), c.Rate("20"), c.Stream()} {
			rec, _ := ssetest.EndsUnaided(t, h, In(SessA, r))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s %s on a closed hose = %d %.80q, want 503", r.Method, r.URL, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct == "text/event-stream" {
				t.Errorf("%s %s on a closed hose started a stream", r.Method, r.URL)
			}
		}
	})
}

// CheckClosedWhileStreaming closes the hose while c's stream is open and
// running: the stream ends by itself.
func CheckClosedWhileStreaming(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hose := newHose(t)
		h := c.New(c.Base, hose)
		act(t, c, h, SessA, c.Start())
		s := OpenStream(t, h, SessA, c.Stream())
		sleep(250 * time.Millisecond)
		hose.Close()
		synctest.Wait()
		if !s.Ended() {
			t.Error("the stream stays open once its hose is closed")
		}
	})
}

// CheckWriteFailure breaks the write of the page and of Start's answer:
// each logs one line naming the example, the column and the path, and none
// when the client has gone.
func CheckWriteFailure(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name    string
		request func() *http.Request
	}{
		{"page", func() *http.Request { return httptest.NewRequest("GET", "/", nil) }},
		{"start", c.Start},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := c.New(c.Base, newHose(t))
				buf := ssetest.CaptureLog(t)
				r := tt.request()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, In(SessA, r.WithContext(t.Context())))
				want := "firehose " + c.Name + " " + r.URL.Path + ": "
				if got := buf.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, want) {
					t.Errorf("live context: log %q, want 1 line holding %q", got, want)
				}
				buf.Reset()
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, In(SessA, tt.request().WithContext(ctx)))
				if buf.Len() != 0 {
					t.Errorf("canceled context: log %q, want none", buf.String())
				}
			})
		})
	}
}
