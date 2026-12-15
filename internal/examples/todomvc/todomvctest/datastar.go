package todomvctest

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// CheckStream checks a Datastar column's stream: it opens with the app,
// every todo shown, sends the app again after each change to the session's
// list and after nothing else, and ends only when its request does.
func CheckStream(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		Start(t, store, SessA)
		h := c.New(c.Base, store)

		s := OpenStream(t, h, SessA, StreamRequest())
		if ct := s.Recorder().Header().Get("Content-Type"); ct != "text/event-stream" {
			t.Errorf("stream answered %q, want text/event-stream", ct)
		}
		milk, bread, eggs := Todo{1, "Milk", false}, Todo{2, "Bread", false}, Todo{3, "Eggs", false}
		check := func(when string, n int, want []Todo) {
			t.Helper()
			events := s.Events(t)
			if len(events) != n {
				t.Fatalf("%s: stream sent %d events, want %d", when, len(events), n)
			}
			if app := ParseApp(t, events[n-1]); !Equal(app.Main.Todos, want) || app.Footer.Selected != "#/" {
				t.Errorf("%s: stream shows %v, %s selected, want %v, #/ selected", when, app.Main.Todos, app.Footer.Selected, want)
			}
		}
		check("opened", 1, []Todo{milk, bread, eggs})

		go func() {
			if err := store.SetCompleted(SessA, 2, true); err != nil {
				t.Errorf("SetCompleted: %v", err)
			}
		}()
		synctest.Wait()
		bread.Completed = true
		check("Bread completed", 2, []Todo{milk, bread, eggs})

		go func() {
			if err := store.SetCompleted(SessA, 2, true); err != nil {
				t.Errorf("SetCompleted: %v", err)
			}
			if _, err := store.Add(SessB, "Tea"); err != nil {
				t.Errorf("Add: %v", err)
			}
		}()
		synctest.Wait()
		check("nothing changed in session A", 2, []Todo{milk, bread, eggs})

		if s.Ended() {
			t.Error("the stream ended by itself")
		}
	})
}

// CheckStreamFailure breaks a Datastar column's stream at its first event,
// and at its second, sent for a change made a second after the stream
// opened: each time one log line names the example, the column and the
// path, and none when the client has gone.
func CheckStreamFailure(t *testing.T, c Column) {
	t.Helper()
	for _, sent := range []int{0, 1} {
		t.Run("after "+strconv.Itoa(sent)+" events", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				Start(t, store, SessA)
				if sent > 0 {
					time.AfterFunc(time.Second, func() {
						if _, err := store.Add(SessA, "Tea"); err != nil {
							t.Errorf("Add: %v", err)
						}
					})
				}
				ssetest.CheckStreamFailureAfter(t, c.New(c.Base, store), sent, func(ctx context.Context) *http.Request {
					return In(SessA, StreamRequest().WithContext(ctx))
				}, "todomvc", c.Name, "/stream")
			})
		})
	}
}

// CheckClosedWhileStreaming closes the store while a Datastar column's
// stream is open: the stream ends by itself.
func CheckClosedWhileStreaming(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		s := OpenStream(t, c.New(c.Base, store), SessA, StreamRequest())
		store.Close()
		synctest.Wait()
		if !s.Ended() {
			t.Error("the stream stays open once its store is closed")
		}
	})
}
