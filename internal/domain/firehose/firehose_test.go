package firehose

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	sessA session.ID = "session-a"
	sessB session.ID = "session-b"
)

// notified reports whether ch holds a notice, taking it.
func notified(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func mustStatus(t *testing.T, h *Hose, sess session.ID) (Status, Table) {
	t.Helper()
	st, tb, err := h.Status(sess)
	if err != nil {
		t.Fatalf("Status(%s): %v", sess, err)
	}
	return st, tb
}

func mustStart(t *testing.T, h *Hose, sess session.ID) {
	t.Helper()
	if err := h.Start(sess); err != nil {
		t.Fatalf("Start(%s): %v", sess, err)
	}
}

func mustStop(t *testing.T, h *Hose, sess session.ID) {
	t.Helper()
	if err := h.Stop(sess); err != nil {
		t.Fatalf("Stop(%s): %v", sess, err)
	}
}

func mustSetRate(t *testing.T, h *Hose, sess session.ID, rate int) {
	t.Helper()
	if err := h.SetRate(sess, rate); err != nil {
		t.Fatalf("SetRate(%s, %d): %v", sess, rate, err)
	}
}

func mustSubscribe(t *testing.T, h *Hose, sess session.ID) *Sub {
	t.Helper()
	s, err := h.Subscribe(sess)
	if err != nil {
		t.Fatalf("Subscribe(%s): %v", sess, err)
	}
	return s
}

func mustNext(t *testing.T, s *Sub) Table {
	t.Helper()
	tb, err := s.Next(t.Context())
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	return tb
}

// sleep lets d of fake time pass, then waits until every goroutine of the
// bubble is blocked, so that a tick due at the instant the sleep ends has
// been handled.
func sleep(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func TestRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		if st, _ := mustStatus(t, h, sessA); st.Rate != DefaultRate || DefaultRate != 10 {
			t.Fatalf("new session's rate = %d, DefaultRate %d; want 10", st.Rate, DefaultRate)
		}
		mustStart(t, h, sessA)
		sleep(999 * time.Millisecond)
		if st, _ := mustStatus(t, h, sessA); st.Made != 9 {
			t.Errorf("Made after 999 ms at 10 = %d, want 9", st.Made)
		}
		sleep(time.Millisecond)
		if st, _ := mustStatus(t, h, sessA); st.Made != 10 || st.Rate != 10 {
			t.Fatalf("after 1 s at the default rate: %+v, want Rate 10, Made 10", st)
		}

		sleep(50 * time.Millisecond) // halfway through a period
		mustSetRate(t, h, sessA, 60)
		period := time.Second / 60
		sleep(period - time.Nanosecond)
		if st, _ := mustStatus(t, h, sessA); st.Made != 10 {
			t.Errorf("Made just under one new period after SetRate(60) = %d, want 10", st.Made)
		}
		sleep(time.Nanosecond)
		if st, _ := mustStatus(t, h, sessA); st.Made != 11 {
			t.Errorf("Made one new period after SetRate(60) = %d, want 11", st.Made)
		}
		sleep(time.Second - period)
		if st, _ := mustStatus(t, h, sessA); st.Made != 70 || st.Rate != 60 || !st.Running {
			t.Errorf("1 s after SetRate(60): %+v, want Rate 60, running, Made 70", st)
		}

		if err := h.SetRate(sessA, 7); !errors.Is(err, ErrRate) {
			t.Errorf("SetRate(7) = %v, want ErrRate", err)
		}
		if st, _ := mustStatus(t, h, sessA); st.Rate != 60 {
			t.Errorf("rate after SetRate(7) = %d, want 60 kept", st.Rate)
		}
		for _, rate := range []int{0, -1, 2, 61, 100} {
			if err := h.SetRate(sessA, rate); !errors.Is(err, ErrRate) {
				t.Errorf("SetRate(%d) = %v, want ErrRate", rate, err)
			}
		}
		for _, rate := range Rates {
			mustSetRate(t, h, sessA, rate)
			if st, _ := mustStatus(t, h, sessA); st.Rate != rate {
				t.Errorf("rate after SetRate(%d) = %d", rate, st.Rate)
			}
		}
		if want := []int{1, 5, 10, 20, 30, 60}; !slices.Equal(Rates, want) {
			t.Errorf("Rates = %v, want %v", Rates, want)
		}
	})
}

// changed returns the cells of b that differ from a, as row*Cols+col.
func changed(a, b Table) []int {
	var out []int
	for r := range Rows {
		for c := range Cols {
			if a.Cells[r][c] != b.Cells[r][c] {
				out = append(out, r*Cols+c)
			}
		}
	}
	return out
}

// outOfRange returns the values of tb outside 0 to MaxValue.
func outOfRange(tb Table) []int {
	var out []int
	for _, row := range tb.Cells {
		for _, v := range row {
			if v < 0 || v > MaxValue {
				out = append(out, v)
			}
		}
	}
	return out
}

func TestUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if Rows != 50 || Cols != 10 || Changes != 50 || MaxValue != 9999 {
			t.Fatalf("Rows, Cols, Changes, MaxValue = %d, %d, %d, %d; want 50, 10, 50, 9999", Rows, Cols, Changes, MaxValue)
		}
		h := New(clock.System{}, 7)
		defer h.Close()
		twin := New(clock.System{}, 7)
		defer twin.Close()
		other := New(clock.System{}, 8)
		defer other.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		twinSub := mustSubscribe(t, twin, sessA)
		defer twinSub.Close()

		_, prev := mustStatus(t, h, sessA)
		if prev.Update != 0 {
			t.Errorf("start table's Update = %d, want 0", prev.Update)
		}
		if bad := outOfRange(prev); len(bad) > 0 {
			t.Errorf("start table has values out of range: %v", bad)
		}
		if _, tw := mustStatus(t, twin, sessA); tw != prev {
			t.Error("two hoses with one seed start with different tables")
		}
		if _, ot := mustStatus(t, other, sessA); ot == prev {
			t.Error("hoses with seeds 7 and 8 start with the same table")
		}
		if _, tb := mustStatus(t, h, sessB); tb != prev {
			t.Error("two sessions of one hose start with different tables")
		}

		mustStart(t, h, sessA)
		mustStart(t, twin, sessA)
		for i := 1; i <= 100; i++ {
			tb := mustNext(t, sub)
			if tb.Update != i {
				t.Fatalf("update %d: Next returned Update %d", i, tb.Update)
			}
			if n := len(changed(prev, tb)); n != Changes {
				t.Errorf("update %d changed %d cells to new values, want %d", i, n, Changes)
			}
			if bad := outOfRange(tb); len(bad) > 0 {
				t.Errorf("update %d has values out of range: %v", i, bad)
			}
			if tw := mustNext(t, twinSub); tw != tb {
				t.Errorf("update %d differs between two hoses with one seed", i)
			}
			prev = tb
		}
	})
}

func TestStopStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		mustStart(t, h, sessA)
		sleep(time.Second)
		mustStop(t, h, sessA)
		if st, _ := mustStatus(t, h, sessA); st.Running || st.Made != 10 || st.Update != 10 {
			t.Fatalf("after Stop: %+v, want stopped at update 10", st)
		}
		sleep(5 * time.Second)
		if st, _ := mustStatus(t, h, sessA); st.Running || st.Made != 10 || st.Update != 10 {
			t.Errorf("5 s after Stop: %+v, want nothing made", st)
		}
		if tb := mustNext(t, sub); tb.Update != 10 {
			t.Errorf("Next after Stop = update %d, want 10, the newest", tb.Update)
		}

		mustStart(t, h, sessA)
		start := time.Now()
		if tb := mustNext(t, sub); tb.Update != 11 {
			t.Errorf("first update after Start = %d, want 11", tb.Update)
		}
		if waited := time.Since(start); waited != 100*time.Millisecond {
			t.Errorf("first update came %v after Start, want one period, 100ms", waited)
		}
		sleep(900 * time.Millisecond)
		if st, _ := mustStatus(t, h, sessA); !st.Running || st.Made != 20 || st.Update != 20 {
			t.Errorf("1 s after Start again: %+v, want running at update 20", st)
		}
	})
}

func TestNoSubscriber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		mustStart(t, h, sessA)
		sleep(5 * time.Second)
		if st, _ := mustStatus(t, h, sessA); !st.Running || st.Made != 0 || st.Update != 0 {
			t.Fatalf("5 s running with no Sub: %+v, want running, nothing made", st)
		}

		sub := mustSubscribe(t, h, sessA)
		sleep(time.Second)
		if st, _ := mustStatus(t, h, sessA); st.Made != 10 {
			t.Errorf("1 s after a Sub opened: Made %d, want 10", st.Made)
		}
		sub.Close()
		sleep(5 * time.Second)
		if st, _ := mustStatus(t, h, sessA); !st.Running || st.Made != 10 {
			t.Errorf("5 s after the last Sub closed: %+v, want running, Made still 10", st)
		}

		again := mustSubscribe(t, h, sessA)
		defer again.Close()
		start := time.Now()
		if tb := mustNext(t, again); tb.Update != 11 {
			t.Errorf("first update after a Sub opened again = %d, want 11", tb.Update)
		}
		if waited := time.Since(start); waited != 100*time.Millisecond {
			t.Errorf("first update came %v after the Sub opened, want 100ms", waited)
		}
	})
}

func TestNext(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, h *Hose)
	}{
		{"a new Sub waits for the next update", func(t *testing.T, h *Hose) {
			first := mustSubscribe(t, h, sessA)
			defer first.Close()
			mustStart(t, h, sessA)
			sleep(250 * time.Millisecond)
			late := mustSubscribe(t, h, sessA)
			defer late.Close()
			start := time.Now()
			if tb := mustNext(t, late); tb.Update != 3 {
				t.Errorf("a new Sub's first Next = update %d, want 3, not the current 2", tb.Update)
			}
			if waited := time.Since(start); waited != 50*time.Millisecond {
				t.Errorf("it waited %v, want 50ms", waited)
			}
		}},
		{"a slow subscriber gets the newest", func(t *testing.T, h *Hose) {
			sub := mustSubscribe(t, h, sessA)
			defer sub.Close()
			mustStart(t, h, sessA)
			sleep(time.Second)
			start := time.Now()
			if tb := mustNext(t, sub); tb.Update != 10 {
				t.Errorf("Next after 1 s = update %d, want 10", tb.Update)
			}
			if waited := time.Since(start); waited != 0 {
				t.Errorf("Next waited %v with a newer table there", waited)
			}
			if st, _ := mustStatus(t, h, sessA); st.Sent != 1 || st.Skipped != 9 || st.Made != 10 {
				t.Errorf("counts = %+v, want Made 10, Sent 1, Skipped 9", st)
			}
		}},
		{"Next waits while stopped and ends with its context", func(t *testing.T, h *Hose) {
			sub := mustSubscribe(t, h, sessA)
			defer sub.Close()
			ctx, cancel := context.WithCancel(t.Context())
			var err error
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, err = sub.Next(ctx)
			}()
			sleep(5 * time.Second)
			select {
			case <-done:
				t.Fatalf("Next returned while stopped, with %v", err)
			default:
			}
			cancel()
			synctest.Wait()
			select {
			case <-done:
			default:
				t.Fatal("Next still waits after its context was cancelled")
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Next = %v, want context.Canceled", err)
			}
			ctx, cancel = context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if _, err := sub.Next(ctx); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Next with a deadline while stopped = %v, want context.DeadlineExceeded", err)
			}
			if st, _ := mustStatus(t, h, sessA); st.Sent != 0 || st.Made != 0 {
				t.Errorf("counts = %+v, want nothing made or sent", st)
			}
		}},
		{"two subscribers each get every newest table", func(t *testing.T, h *Hose) {
			one := mustSubscribe(t, h, sessA)
			defer one.Close()
			two := mustSubscribe(t, h, sessA)
			defer two.Close()
			mustStart(t, h, sessA)
			for i := 1; i <= 5; i++ {
				a := mustNext(t, one)
				b := mustNext(t, two)
				if a.Update != i || b != a {
					t.Errorf("round %d: subscribers got updates %d and %d, want %d each, the same table", i, a.Update, b.Update, i)
				}
			}
			sleep(time.Second)
			for _, s := range []*Sub{one, two} {
				if tb := mustNext(t, s); tb.Update != 15 {
					t.Errorf("after 1 s a subscriber got update %d, want 15", tb.Update)
				}
			}
			if st, _ := mustStatus(t, h, sessA); st.Made != 15 || st.Sent != 12 || st.Skipped != 18 {
				t.Errorf("counts = %+v, want Made 15, Sent 6+6, Skipped 9+9", st)
			}
		}},
		{"a closed Sub", func(t *testing.T, h *Hose) {
			sub := mustSubscribe(t, h, sessA)
			mustStart(t, h, sessA)
			sleep(time.Second)
			sub.Close()
			sub.Close()
			if _, err := sub.Next(t.Context()); !errors.Is(err, ErrClosed) {
				t.Errorf("Next on a closed Sub = %v, want ErrClosed", err)
			}
			if st, _ := mustStatus(t, h, sessA); st.Sent != 0 || st.Skipped != 0 {
				t.Errorf("counts = %+v, want nothing sent or skipped", st)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := New(clock.System{}, 1)
				defer h.Close()
				tt.run(t, h)
			})
		})
	}
}

func TestSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		subA := mustSubscribe(t, h, sessA)
		defer subA.Close()
		subB := mustSubscribe(t, h, sessB)
		defer subB.Close()
		mustSetRate(t, h, sessA, 20)
		mustStart(t, h, sessA)
		sleep(time.Second)
		if st, _ := mustStatus(t, h, sessA); !st.Running || st.Made != 20 || st.Rate != 20 {
			t.Errorf("A = %+v, want running at 20, Made 20", st)
		}
		if st, _ := mustStatus(t, h, sessB); st.Running || st.Made != 0 || st.Update != 0 || st.Rate != DefaultRate {
			t.Errorf("B = %+v, want stopped at the default rate, nothing made", st)
		}
	})
}

func TestWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		w, stop := h.Watch(sessA)
		defer stop()
		wB, stopB := h.Watch(sessB)
		defer stopB()
		if notified(w) {
			t.Fatal("a notice before any change")
		}
		changes := []struct {
			name   string
			do     func() error
			notice bool
		}{
			{"start", func() error { return h.Start(sessA) }, true},
			{"start while running", func() error { return h.Start(sessA) }, false},
			{"a rate change", func() error { return h.SetRate(sessA, 20) }, true},
			{"the same rate", func() error { return h.SetRate(sessA, 20) }, false},
			{"a rate refused", func() error {
				if err := h.SetRate(sessA, 7); !errors.Is(err, ErrRate) {
					return errors.New("SetRate(7) was not refused")
				}
				return nil
			}, false},
			{"an update", func() error { sleep(time.Second / 20); return nil }, true},
			{"Next takes it", func() error { _, err := sub.Next(t.Context()); return err }, true},
			{"subscribe", func() error {
				s, err := h.Subscribe(sessA)
				if err == nil {
					s.Close()
				}
				return err
			}, false},
			{"stop", func() error { return h.Stop(sessA) }, true},
			{"stop while stopped", func() error { return h.Stop(sessA) }, false},
			{"reset", func() error { h.Reset(sessA); return nil }, true},
		}
		for _, c := range changes {
			if err := c.do(); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if got := notified(w); got != c.notice {
				t.Errorf("%s: notice %v, want %v", c.name, got, c.notice)
			}
		}
		if notified(wB) {
			t.Error("another session's watch was notified")
		}

		// Each update gives a notice.
		mustStart(t, h, sessA)
		notified(w)
		for i := range 3 {
			sleep(100 * time.Millisecond)
			if !notified(w) {
				t.Errorf("update %d gave no notice", i+1)
			}
		}
		// A stopped watch hears nothing more, and its channel stays open.
		stop()
		sleep(time.Second)
		select {
		case _, ok := <-w:
			t.Errorf("a stopped watch received (open %v)", ok)
		default:
		}
	})
}

// snapshotJSON is Snapshot's JSON form, decoded.
type snapshotJSON struct {
	Rate     int       `json:"rate"`
	Running  bool      `json:"running"`
	Update   int       `json:"update"`
	Made     int       `json:"made"`
	Sent     int       `json:"sent"`
	Skipped  int       `json:"skipped"`
	FirstRow [Cols]int `json:"firstRow"`
}

func decodeSnapshot(t *testing.T, h *Hose, sess session.ID) (snapshotJSON, map[string]any) {
	t.Helper()
	b, err := json.Marshal(h.Snapshot(sess))
	if err != nil {
		t.Fatalf("Snapshot(%s) does not encode: %v", sess, err)
	}
	var s snapshotJSON
	var keys map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("Snapshot %s: %v", b, err)
	}
	if err := json.Unmarshal(b, &keys); err != nil {
		t.Fatalf("Snapshot %s: %v", b, err)
	}
	return s, keys
}

func TestSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		mustSetRate(t, h, sessA, 30)
		mustStart(t, h, sessA)
		sleep(time.Second)
		mustNext(t, sub)
		sleep(100 * time.Millisecond)
		st, tb := mustStatus(t, h, sessA)
		got, keys := decodeSnapshot(t, h, sessA)
		want := snapshotJSON{st.Rate, st.Running, st.Update, st.Made, st.Sent, st.Skipped, tb.Cells[0]}
		if got != want {
			t.Errorf("Snapshot = %+v, want %+v", got, want)
		}
		if want := (snapshotJSON{30, true, 33, 33, 1, 29, tb.Cells[0]}); got != want {
			t.Errorf("Snapshot = %+v, want %+v", got, want)
		}
		if len(keys) != 7 {
			t.Errorf("Snapshot has keys %v, want only rate, running, update, made, sent, skipped and firstRow", slices.Sorted(maps.Keys(keys)))
		}
	})
}

func TestReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		defer h.Close()
		fresh := New(clock.System{}, 1)
		defer fresh.Close()
		sub := mustSubscribe(t, h, sessA)
		defer sub.Close()
		subB := mustSubscribe(t, h, sessB)
		defer subB.Close()
		w, stop := h.Watch(sessA)
		defer stop()

		mustSetRate(t, h, sessA, 30)
		mustStart(t, h, sessA)
		mustStart(t, h, sessB)
		sleep(time.Second)
		if tb := mustNext(t, sub); tb.Update != 30 {
			t.Fatalf("Next = update %d, want 30", tb.Update)
		}
		sleep(200 * time.Millisecond) // six updates that sub has not taken
		notified(w)

		h.Reset(sessA)
		if !notified(w) {
			t.Error("Reset gave the watcher no notice")
		}
		st, tb := mustStatus(t, h, sessA)
		if want := (Status{Rate: 10}); st != want {
			t.Errorf("Status after Reset = %+v, want %+v", st, want)
		}
		_, start := mustStatus(t, fresh, sessA)
		if tb != start {
			t.Errorf("table after Reset is not the start table (Update %d)", tb.Update)
		}
		if got, want := h.Snapshot(sessA), fresh.Snapshot(sessA); !reflect.DeepEqual(got, want) {
			t.Errorf("Snapshot after Reset = %+v, want %+v", got, want)
		}
		if st, _ := mustStatus(t, h, sessB); !st.Running || st.Made != 12 {
			t.Errorf("B after A's Reset = %+v, want running, Made 12", st)
		}

		// The Sub open across the Reset gets nothing until the next Start,
		// then update 1, the same as a fresh hose's.
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if tb, err := sub.Next(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Next after Reset = update %d, %v; want nothing until Start", tb.Update, err)
		}
		mustStart(t, h, sessA)
		got := mustNext(t, sub)
		if st, _ := mustStatus(t, h, sessA); st.Update != 1 || st.Sent != 1 || st.Skipped != 0 || st.Rate != 10 {
			t.Errorf("Status after the first update since Reset = %+v, want Update 1, Sent 1, Skipped 0, Rate 10", st)
		}
		freshSub := mustSubscribe(t, fresh, sessA)
		defer freshSub.Close()
		mustStart(t, fresh, sessA)
		if want := mustNext(t, freshSub); got != want {
			t.Errorf("first update after Reset = update %d, want a fresh hose's update %d", got.Update, want.Update)
		}
	})
}

func TestClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(clock.System{}, 1)
		sub := mustSubscribe(t, h, sessA)
		w, stop := h.Watch(sessA)
		mustStart(t, h, sessA)
		sleep(time.Second)
		if tb := mustNext(t, sub); tb.Update != 10 {
			t.Fatalf("Next = update %d, want 10", tb.Update)
		}

		var nextErr error
		waiting := make(chan struct{})
		go func() {
			defer close(waiting)
			_, nextErr = sub.Next(t.Context())
		}()
		synctest.Wait() // Next waits for update 11
		before := h.Snapshot(sessA)
		h.Close()
		h.Close()
		synctest.Wait()
		select {
		case <-waiting:
		default:
			t.Fatal("Next still waits after Close")
		}
		if !errors.Is(nextErr, ErrClosed) {
			t.Errorf("waiting Next = %v, want ErrClosed", nextErr)
		}
		for range w { // a pending notice may come first; Close closes the channel
		}

		// Every method, called after Close, returns at once.
		start := time.Now()
		var snapA, snapB any
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := h.Start(sessA); !errors.Is(err, ErrClosed) {
				t.Errorf("Start = %v, want ErrClosed", err)
			}
			if err := h.Stop(sessA); !errors.Is(err, ErrClosed) {
				t.Errorf("Stop = %v, want ErrClosed", err)
			}
			if err := h.SetRate(sessA, 20); !errors.Is(err, ErrClosed) {
				t.Errorf("SetRate = %v, want ErrClosed", err)
			}
			if _, _, err := h.Status(sessA); !errors.Is(err, ErrClosed) {
				t.Errorf("Status = %v, want ErrClosed", err)
			}
			if s, err := h.Subscribe(sessA); !errors.Is(err, ErrClosed) || s != nil {
				t.Errorf("Subscribe = %v, %v; want nil, ErrClosed", s, err)
			}
			if _, err := sub.Next(t.Context()); !errors.Is(err, ErrClosed) {
				t.Errorf("Next = %v, want ErrClosed", err)
			}
			sub.Close()
			sub.Close()
			w2, stop2 := h.Watch(sessA)
			if _, ok := <-w2; ok {
				t.Error("Watch on a closed hose gave an open channel")
			}
			stop2()
			stop()
			h.Reset(sessA)
			snapA = h.Snapshot(sessA)
			snapB = h.Snapshot(sessB)
			h.Close()
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("a method blocked after Close")
		}
		if waited := time.Since(start); waited != 0 {
			t.Errorf("the methods took %v of fake time after Close, want none", waited)
		}
		if !reflect.DeepEqual(snapA, before) {
			t.Errorf("Snapshot after Close and Reset = %+v, want the state at Close, %+v", snapA, before)
		}
		fresh := New(clock.System{}, 1)
		defer fresh.Close()
		if want := fresh.Snapshot(sessB); !reflect.DeepEqual(snapB, want) {
			t.Errorf("Snapshot of an unused session after Close = %+v, want the start state, %+v", snapB, want)
		}
		if got, _ := decodeSnapshot(t, h, sessA); got.Update != 10 || got.Sent != 1 || got.Skipped != 9 || !got.Running {
			t.Errorf("Snapshot after Close = %+v, want running at update 10, Sent 1, Skipped 9", got)
		}
	})
}
