package hx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const base = "/x/dashboard/htmx"

func TestPageConnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		defer feed.Close()
		rec := httptest.NewRecorder()
		New(base, feed).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		tests := []struct {
			name string
			sub  string
			want int
		}{
			{"connect", `hx-sse:connect="` + base + `/stream"`, 1},
			{"cards", `id="card-`, len(metrics.DefaultSpecs)},
			{"no out-of-band swap on the page's cards", `hx-swap-oob`, 0},
			{"sse extension", `/static/vendor/htmx/ext/hx-sse.min.js`, 1},
		}
		for _, tt := range tests {
			if got := strings.Count(body, tt.sub); got != tt.want {
				t.Errorf("%s: %q appears %d times, want %d", tt.name, tt.sub, got, tt.want)
			}
		}
	})
}

func TestStreamSendsCards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		defer feed.Close()
		events := ssetest.Stream(t, New(base, feed), "GET", "/stream", 1100*time.Millisecond)
		// The snapshot at once, then in the first 1.1s: queue at 0.5s, then
		// orders, queue, p95 and throughput at 1s.
		if len(events) != 6 {
			t.Fatalf("got %d events, want 6: %+v", len(events), events)
		}
		ids := []string{"orders", "queue", "errors", "p95", "users", "throughput"}
		assertSnapshot(t, events[0], ids)
		updates := []string{"queue", "orders", "queue", "p95", "throughput"}
		for i, id := range updates {
			if !strings.Contains(events[i+1].Data, `id="card-`+id+`"`) {
				t.Errorf("update %d: want card %q, got %q", i, id, events[i+1].Data)
			}
		}
		for i, e := range events {
			if e.Name != "" {
				t.Errorf("event %d: name %q, want none", i, e.Name)
			}
			if !strings.HasPrefix(e.Data, `<article id="card-`) {
				t.Errorf("event %d: data %q, want a card", i, e.Data)
			}
			cards := strings.Count(e.Data, `<article `)
			if n := strings.Count(e.Data, `<article id="card-`); n != cards {
				t.Errorf("event %d: %d of %d cards have an id", i, n, cards)
			}
			if n := strings.Count(e.Data, ` hx-swap-oob="outerMorph"`); n != cards {
				t.Errorf("event %d: %d of %d cards are swapped out of band by outerMorph", i, n, cards)
			}
			if strings.Contains(e.Data, "hx-partial") || strings.Contains(e.Data, "hx-target") {
				t.Errorf("event %d: data %q, want no partial and no target", i, e.Data)
			}
		}
	})
}

func TestStreamReleasesOnDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		defer feed.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			New(base, feed).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/stream", nil).WithContext(ctx))
		}()
		synctest.Wait()
		if n := feed.Subscribers(); n != 1 {
			t.Fatalf("while streaming: %d subscribers, want 1", n)
		}
		cancel()
		<-done
		if n := feed.Subscribers(); n != 0 {
			t.Errorf("after the request ended: %d subscribers, want 0", n)
		}
	})
}

func TestStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		feed := metrics.NewFeed(clock.System{}, 1, metrics.DefaultSpecs)
		defer feed.Close()
		rec := httptest.NewRecorder()
		New(base, feed).ServeHTTP(ssetest.NoFlush{ResponseWriter: rec}, httptest.NewRequest("GET", "/stream", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET /stream on a writer that cannot flush = %d, want 500", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/event-stream") {
			t.Errorf("Content-Type %q: the failure answers as a stream", ct)
		}
		if n := feed.Subscribers(); n != 0 {
			t.Errorf("after the failed setup: %d subscribers, want 0", n)
		}
	})
}

// assertSnapshot fails unless e carries every card, with the ids in order.
func assertSnapshot(t *testing.T, e sse.Event, ids []string) {
	t.Helper()
	pos := 0
	for _, id := range ids {
		i := strings.Index(e.Data[pos:], `id="card-`+id+`"`)
		if i < 0 {
			t.Errorf("snapshot: card %q missing or out of order in %q", id, e.Data)
			return
		}
		pos += i + 1
	}
	if got := strings.Count(e.Data, `id="card-`); got != len(ids) {
		t.Errorf("snapshot has %d cards, want %d", got, len(ids))
	}
}
