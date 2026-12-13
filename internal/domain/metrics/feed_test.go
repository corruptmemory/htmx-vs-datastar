package metrics

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
)

func TestFeedTicksAtSpecRates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		specs := []Spec{
			{ID: "a", Every: time.Second, Min: 0, Max: 100},
			{ID: "b", Every: 500 * time.Millisecond, Min: 0, Max: 100},
		}
		f := NewFeed(clock.System{}, 1, specs)
		defer f.Close()
		ch, stop := f.Subscribe()
		defer stop()
		time.Sleep(2001 * time.Millisecond)
		synctest.Wait()
		got := map[CardID]int{}
		for len(ch) > 0 {
			got[(<-ch).ID]++
		}
		if got["a"] != 2 || got["b"] != 4 {
			t.Fatalf("updates = %v, want a:2 b:4", got)
		}
	})
}

func drain(ch <-chan Card, n int) []Card {
	var out []Card
	for len(ch) > 0 && len(out) < n {
		out = append(out, <-ch)
	}
	return out
}

func TestFeedDeterministic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := NewFeed(clock.System{}, 7, DefaultSpecs)
		b := NewFeed(clock.System{}, 7, DefaultSpecs)
		defer a.Close()
		defer b.Close()
		cha, stopA := a.Subscribe()
		defer stopA()
		chb, stopB := b.Subscribe()
		defer stopB()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		ra, rb := drain(cha, 10), drain(chb, 10)
		if len(ra) != 10 || !slices.EqualFunc(ra, rb, func(x, y Card) bool {
			return x.ID == y.ID && x.Value == y.Value && x.Updated.Equal(y.Updated) && slices.Equal(x.History, y.History)
		}) {
			t.Fatalf("feeds differ:\n%v\n%v", ra, rb)
		}
	})
}

func TestFeedValuesInRange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		specs := []Spec{{ID: "a", Every: time.Second, Min: 10, Max: 20}}
		f := NewFeed(clock.System{}, 3, specs)
		defer f.Close()
		ch, stop := f.Subscribe()
		defer stop()
		for i := 0; i < 1000; i++ {
			time.Sleep(time.Second)
			synctest.Wait()
			c := <-ch
			if c.Value < 10 || c.Value > 20 {
				t.Fatalf("tick %d: %v out of range", i, c.Value)
			}
		}
	})
}

func TestFeedSparkHistoryCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		specs := []Spec{{ID: "s", Every: time.Second, Min: 0, Max: 100, Spark: true}}
		f := NewFeed(clock.System{}, 3, specs)
		defer f.Close()
		if h := f.Cards()[0].History; len(h) != 1 || h[0] != 50 {
			t.Fatalf("start history = %v, want [50]", h)
		}
		time.Sleep(40 * time.Second)
		synctest.Wait()
		c := f.Cards()[0]
		if len(c.History) != 30 || c.History[29] != c.Value {
			t.Fatalf("history len %d, newest %v, value %v", len(c.History), c.History[len(c.History)-1], c.Value)
		}
		c.History[0] = -1
		if f.Cards()[0].History[0] == -1 {
			t.Fatal("Cards history aliases the actor's slice")
		}
	})
}

func TestUnsubscribeReleases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(clock.System{}, 1, DefaultSpecs)
		defer f.Close()
		_, stop := f.Subscribe()
		if n := f.Subscribers(); n != 1 {
			t.Fatalf("Subscribers = %d, want 1", n)
		}
		stop()
		stop()
		if n := f.Subscribers(); n != 0 {
			t.Fatalf("Subscribers = %d, want 0", n)
		}
	})
}

func TestSlowSubscriberDoesNotStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		specs := []Spec{{ID: "a", Every: 100 * time.Millisecond, Min: 0, Max: 100}}
		f := NewFeed(clock.System{}, 1, specs)
		defer f.Close()
		slow, stopSlow := f.Subscribe()
		defer stopSlow()
		fast, stopFast := f.Subscribe()
		defer stopFast()
		got := 0
		for range 100 {
			time.Sleep(100 * time.Millisecond)
			synctest.Wait()
			<-fast
			got++
		}
		if got != 100 || len(slow) != subscriberBuffer || f.Subscribers() != 2 {
			t.Fatalf("got %d, slow buffered %d, subscribers %d", got, len(slow), f.Subscribers())
		}
	})
}

func TestWatchSignalsOnUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(clock.System{}, 1, DefaultSpecs)
		defer f.Close()
		w, stop := f.Watch("")
		defer stop()
		if len(w) != 0 {
			t.Fatal("signalled before any update")
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if len(w) != 1 {
			t.Fatalf("pending signals = %d, want 1 (coalesced)", len(w))
		}
		<-w
		time.Sleep(time.Second)
		synctest.Wait()
		if len(w) != 1 {
			t.Fatal("no signal after a further update")
		}
	})
}

func TestMethodsAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(clock.System{}, 1, DefaultSpecs)
		ch, stopSub := f.Subscribe()
		w, stopWatch := f.Watch("")
		f.Close()
		f.Close()
		stopSub()
		stopWatch()
		f.Reset("")
		if n := len(f.Cards()); n != len(DefaultSpecs) {
			t.Fatalf("Cards after Close = %d cards", n)
		}
		if f.Snapshot("") == nil || f.Subscribers() != 0 {
			t.Fatal("Snapshot nil or Subscribers != 0 after Close")
		}
		if _, ok := <-ch; ok {
			t.Fatal("subscriber channel not closed")
		}
		if _, ok := <-w; ok {
			t.Fatal("watch channel not closed")
		}
		c2, s2 := f.Subscribe()
		w2, s3 := f.Watch("")
		s2()
		s3()
		if _, ok := <-c2; ok {
			t.Fatal("late subscriber delivers")
		}
		if _, ok := <-w2; ok {
			t.Fatal("late watch delivers")
		}
	})
}

func TestSubscribeWatchRaceClose(t *testing.T) {
	for range 300 {
		f := NewFeed(clock.System{}, 1, DefaultSpecs)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(2)
			go func() {
				defer wg.Done()
				ch, stop := f.Subscribe()
				stop()
				_ = ch
			}()
			go func() {
				defer wg.Done()
				ch, stop := f.Watch("")
				stop()
				_ = ch
			}()
		}
		f.Close()
		wg.Wait()
	}
}
