package jobs

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const sess session.ID = "s1"

// settle lets fake time pass long enough for any 100-step job to finish.
func settle() {
	time.Sleep(100 * 601 * time.Millisecond)
	synctest.Wait()
}

func TestJobRunsToSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		j, err := r.Start(sess, Spec{Steps: 20})
		if err != nil || j.ID != "job-1" || j.Status != StatusRunning {
			t.Fatalf("Start = %+v, %v", j, err)
		}
		time.Sleep(20 * 600 * time.Millisecond)
		synctest.Wait()
		got, ok := r.Current(sess)
		if !ok || got.Status != StatusSucceeded || got.Done != 20 || len(got.Log) != 20 || got.Percent() != 100 || got.Ended.IsZero() {
			t.Fatalf("Current = %+v, %v", got, ok)
		}
		if got.Log[19] != "step 20 of 20 done" {
			t.Errorf("last log = %q", got.Log[19])
		}
	})
}

func TestJobFailsAtStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		r.Start(sess, Spec{Steps: 20, FailAt: 12})
		settle()
		got, _ := r.Current(sess)
		last := got.Log[len(got.Log)-1]
		if got.Status != StatusFailed || got.Done != 11 || !strings.Contains(last, "step 12 of 20 failed") {
			t.Fatalf("job = %+v", got)
		}
		if want := "step 12 of 20 failed: the made-up service refused the request"; last != want {
			t.Errorf("last log = %q", last)
		}
	})
}

func TestCancelRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		r.Start(sess, Spec{Steps: 20})
		time.Sleep(2 * time.Second)
		synctest.Wait()
		j, err := r.Cancel(sess)
		if err != nil || j.Status != StatusCanceled || j.Ended.IsZero() {
			t.Fatalf("Cancel = %+v, %v", j, err)
		}
		if last := j.Log[len(j.Log)-1]; !strings.HasPrefix(last, "canceled at step") {
			t.Errorf("last log = %q", last)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if after, _ := r.Current(sess); after.Done != j.Done {
			t.Errorf("job kept stepping: %d -> %d", j.Done, after.Done)
		}
	})
}

func TestCancelFinishedIsNoOp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		r.Start(sess, Spec{Steps: 2})
		settle()
		before, _ := r.Current(sess)
		got, err := r.Cancel(sess)
		if err != nil || !slices.Equal(got.Log, before.Log) || got.Status != StatusSucceeded {
			t.Fatalf("Cancel = %+v, %v; want %+v", got, err, before)
		}
	})
}

func TestCancelWithoutJob(t *testing.T) {
	r := NewRunner(clock.System{}, 1)
	defer r.Close()
	if _, err := r.Cancel(sess); !errors.Is(err, ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
}

func TestStartWhileRunningIsBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		first, _ := r.Start(sess, Spec{Steps: 5})
		got, err := r.Start(sess, Spec{Steps: 9})
		if !errors.Is(err, ErrBusy) || got.ID != first.ID || got.Steps != 5 {
			t.Fatalf("Start = %+v, %v", got, err)
		}
		if cur, _ := r.Current(sess); cur.ID != first.ID || cur.Steps != 5 {
			t.Errorf("running job changed: %+v", cur)
		}
		settle()
		next, err := r.Start(sess, Spec{Steps: 3})
		if err != nil || next.ID != "job-2" || next.Steps != 3 {
			t.Errorf("replacing a finished job = %+v, %v", next, err)
		}
	})
}

func TestStartValidation(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{"steps 0", Spec{Steps: 0}, "steps"},
		{"steps 101", Spec{Steps: 101}, "steps"},
		{"failAt -1", Spec{Steps: 20, FailAt: -1}, "failAt"},
		{"failAt 21", Spec{Steps: 20, FailAt: 21}, "failAt"},
	}
	r := NewRunner(clock.System{}, 1)
	defer r.Close()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := r.Start(sess, tt.spec)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want one naming %q", err, tt.want)
			}
		})
	}
	if _, ok := r.Current(sess); ok {
		t.Error("a rejected Start left a job")
	}
}

func TestUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		ch, stop := r.Updates(sess) // before any job
		if n := r.Subscribers(sess); n != 1 {
			t.Fatalf("Subscribers = %d", n)
		}
		var got []Job
		done := make(chan struct{})
		go func() {
			defer close(done)
			for j := range ch {
				got = append(got, j)
			}
		}()
		r.Start(sess, Spec{Steps: 20})
		settle()
		stop()
		stop()
		<-done
		if len(got) != 21 || got[20].Status != StatusSucceeded || got[0].Done != 0 {
			t.Fatalf("got %d copies, last %+v", len(got), got[len(got)-1])
		}
		for i := 1; i < len(got); i++ {
			if got[i-1].Done > got[i].Done {
				t.Fatalf("copies out of order at %d", i)
			}
		}
		if n := r.Subscribers(sess); n != 0 {
			t.Errorf("Subscribers after stop = %d", n)
		}
	})
}

func TestUpdatesFullDropsOldest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		ch, stop := r.Updates(sess)
		defer stop()
		r.Start(sess, Spec{Steps: 30})
		settle() // 31 copies, nobody reading
		if len(ch) != updateBuffer {
			t.Fatalf("queued = %d, want %d", len(ch), updateBuffer)
		}
		var last Job
		for len(ch) > 0 {
			last = <-ch
		}
		if last.Status != StatusSucceeded || last.Done != 30 {
			t.Errorf("reader ended on %+v, want the final copy", last)
		}
	})
}

func TestCopiesDoNotAlias(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		ch, stop := r.Updates(sess)
		defer stop()
		r.Start(sess, Spec{Steps: 5})
		time.Sleep(1500 * time.Millisecond) // a few steps, not all
		synctest.Wait()
		var published Job
		for len(ch) > 0 {
			published = <-ch
		}
		if len(published.Log) == 0 || published.Finished() {
			t.Fatalf("want a mid-job published copy with a log, got %+v", published)
		}
		want := slices.Clone(published.Log)
		for i := range published.Log {
			published.Log[i] = "mangled"
		}
		cur, _ := r.Current(sess)
		snap := r.Snapshot(sess).(Job)
		for i := range cur.Log {
			cur.Log[i] = "mangled"
		}
		for i := range snap.Log {
			snap.Log[i] = "mangled"
		}
		again, _ := r.Current(sess)
		if !slices.Equal(again.Log, want) {
			t.Fatalf("a copy aliased the actor's log: %v, want %v", again.Log, want)
		}
	})
}

func TestDeterministicDurations(t *testing.T) {
	run := func() time.Duration {
		var d time.Duration
		synctest.Test(t, func(t *testing.T) {
			r := NewRunner(clock.System{}, 7)
			defer r.Close()
			r.Start(sess, Spec{Steps: 20})
			settle()
			j, _ := r.Current(sess)
			d = j.Ended.Sub(j.Started)
		})
		return d
	}
	a, b := run(), run()
	if a != b || a < 20*150*time.Millisecond || a > 20*600*time.Millisecond {
		t.Fatalf("durations %v and %v", a, b)
	}
}

func TestSessionsAreIndependent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		a, _ := r.Start("a", Spec{Steps: 4})
		b, _ := r.Start("b", Spec{Steps: 4, FailAt: 2})
		settle()
		ja, _ := r.Current("a")
		jb, _ := r.Current("b")
		if a.ID != "job-1" || b.ID != "job-2" || ja.Status != StatusSucceeded || jb.Status != StatusFailed {
			t.Fatalf("a = %+v, b = %+v", ja, jb)
		}
	})
}

func TestNoTimerWithoutRunningJob(t *testing.T) {
	armed := func(r *Runner) bool {
		var on bool
		if !r.do(func(st *runnerState) { on = st.timer != nil }) {
			t.Fatal("runner closed")
		}
		return on
	}
	tests := []struct {
		name string
		end  func(r *Runner)
	}{
		{"natural finish", func(r *Runner) { settle() }},
		{"cancel mid-step", func(r *Runner) {
			time.Sleep(time.Second)
			synctest.Wait()
			r.Cancel(sess)
		}},
		{"reset while running", func(r *Runner) { r.Reset(sess) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := NewRunner(clock.System{}, 1)
				defer r.Close()
				if armed(r) {
					t.Fatal("timer armed before any job")
				}
				r.Start(sess, Spec{Steps: 20})
				if !armed(r) {
					t.Fatal("timer not armed while a job runs")
				}
				tt.end(r)
				if armed(r) {
					t.Error("timer still armed with no running job")
				}
			})
		})
	}
}

func TestReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		w, stop := r.Watch(sess)
		defer stop()
		ch, stopU := r.Updates(sess)
		defer stopU()
		r.Start(sess, Spec{Steps: 20})
		<-w
		r.Reset(sess)
		if _, ok := r.Current(sess); ok {
			t.Fatal("Current after Reset is true")
		}
		if r.Snapshot(sess) != nil {
			t.Error("Snapshot after Reset is not nil")
		}
		var last Job
		for len(ch) > 0 {
			last = <-ch
		}
		if last.Status != StatusCanceled || !strings.HasPrefix(last.Log[len(last.Log)-1], "canceled at step") {
			t.Errorf("last published = %+v", last)
		}
		select {
		case <-w:
		default:
			t.Error("Reset did not signal the watcher")
		}
		r.Reset(sess) // no job: no-op
	})
}

func TestWatchSignalsEveryChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		w, stop := r.Watch(sess)
		defer stop()
		if cap(w) != 1 {
			t.Fatalf("cap = %d", cap(w))
		}
		wait := func(what string) {
			t.Helper()
			select {
			case <-w:
			default:
				t.Fatalf("no signal after %s", what)
			}
		}
		r.Start(sess, Spec{Steps: 3})
		wait("Start")
		time.Sleep(time.Hour)
		synctest.Wait()
		wait("the steps")
		r.Start(sess, Spec{Steps: 3})
		wait("second Start")
		r.Cancel(sess)
		wait("Cancel")
	})
}

func TestJSON(t *testing.T) {
	j := Job{ID: "job-1", Steps: 3, Status: StatusRunning, Log: []string{}}
	b, _ := json.Marshal(j)
	for _, want := range []string{`"id":"job-1"`, `"steps":3`, `"done":0`, `"failAt":0`, `"status":"running"`, `"log":[]`, `"started"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %s", b, want)
		}
	}
	if strings.Contains(string(b), "ended") {
		t.Errorf("%s has ended while running", b)
	}
}

func TestAfterClose(t *testing.T) {
	r := NewRunner(clock.System{}, 1)
	ch, stop := r.Updates(sess)
	w, stopW := r.Watch(sess)
	r.Close()
	r.Close()
	if _, ok := <-ch; ok {
		t.Error("Updates channel not closed by Close")
	}
	if _, ok := <-w; ok {
		t.Error("Watch channel not closed by Close")
	}
	stop()
	stopW()
	if _, err := r.Start(sess, Spec{Steps: 3}); !errors.Is(err, ErrClosed) {
		t.Errorf("Start err = %v", err)
	}
	if _, err := r.Cancel(sess); !errors.Is(err, ErrClosed) {
		t.Errorf("Cancel err = %v", err)
	}
	if _, ok := r.Current(sess); ok {
		t.Error("Current ok after Close")
	}
	if r.Subscribers(sess) != 0 || r.Snapshot(sess) != nil {
		t.Error("Subscribers or Snapshot not empty after Close")
	}
	r.Reset(sess)
	ch2, stop2 := r.Updates(sess)
	w2, stopW2 := r.Watch(sess)
	if _, ok := <-ch2; ok {
		t.Error("Updates after Close not closed")
	}
	if _, ok := <-w2; ok {
		t.Error("Watch after Close not closed")
	}
	stop2()
	stopW2()
}

func TestRaceClose(t *testing.T) {
	for range 300 {
		r := NewRunner(clock.System{}, 1)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(3)
			go func() {
				defer wg.Done()
				r.Start(sess, Spec{Steps: 3})
				r.Cancel(sess)
			}()
			go func() {
				defer wg.Done()
				_, stop := r.Updates(sess)
				stop()
			}()
			go func() {
				defer wg.Done()
				_, stop := r.Watch(sess)
				stop()
			}()
		}
		r.Close()
		wg.Wait()
	}
}

func TestStepErrorsDoNotFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		first, err := r.Start(sess, Spec{Steps: 4, Name: "people.csv", StepErrors: map[int][]string{2: {"a", "b"}, 3: {"c"}}})
		if err != nil || first.Name != "people.csv" || len(first.Errors) != 0 {
			t.Fatalf("Start = %+v, %v", first, err)
		}
		settle()
		got, _ := r.Current(sess)
		if got.Status != StatusSucceeded || got.Done != 4 || got.Name != "people.csv" {
			t.Fatalf("job = %+v", got)
		}
		if want := []string{"a", "b", "c"}; !slices.Equal(got.Errors, want) {
			t.Errorf("Errors = %q, want %q", got.Errors, want)
		}
		wantLog := []string{"step 1 of 4 done", "step 2 of 4 done, 2 errors", "step 3 of 4 done, 1 error", "step 4 of 4 done"}
		if !slices.Equal(got.Log, wantLog) {
			t.Errorf("Log = %q, want %q", got.Log, wantLog)
		}
	})
}

func TestStepErrorsFailedStepReportsNone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		r.Start(sess, Spec{Steps: 4, FailAt: 2, StepErrors: map[int][]string{1: {"x"}, 2: {"y"}}})
		settle()
		got, _ := r.Current(sess)
		if got.Status != StatusFailed || !slices.Equal(got.Errors, []string{"x"}) {
			t.Fatalf("job = %+v", got)
		}
	})
}

func TestStepErrorsValidation(t *testing.T) {
	tests := []struct {
		name string
		key  int
		want string
	}{
		{"zero", 0, "stepErrors has step 0, outside 1 to 4"},
		{"negative", -3, "stepErrors has step -3, outside 1 to 4"},
		{"past the end", 5, "stepErrors has step 5, outside 1 to 4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := NewRunner(clock.System{}, 1)
				defer r.Close()
				_, err := r.Start(sess, Spec{Steps: 4, StepErrors: map[int][]string{tt.key: {"a"}}})
				if err == nil || err.Error() != tt.want {
					t.Fatalf("err = %v, want %q", err, tt.want)
				}
				if _, ok := r.Current(sess); ok {
					t.Error("a rejected Start left a job")
				}
			})
		})
	}
}

func TestCopiesDoNotAliasErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner(clock.System{}, 1)
		defer r.Close()
		in := map[int][]string{1: {"a", "b"}}
		r.Start(sess, Spec{Steps: 2, StepErrors: in})
		in[1][0] = "changed by the caller"
		settle()
		first, _ := r.Current(sess)
		first.Errors[0] = "changed"
		first.Errors = append(first.Errors[:1], "x")
		second, _ := r.Current(sess)
		if want := []string{"a", "b"}; !slices.Equal(second.Errors, want) {
			t.Errorf("Errors = %q, want %q", second.Errors, want)
		}
	})
}

// TestStepThatRanReportsRan closes the runner from inside a step: the step
// ran, so do must say so.
func TestStepThatRanReportsRan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for range 200 {
			r := NewRunner(clock.System{}, 1)
			ran := r.do(func(*runnerState) { r.closeOnce.Do(func() { close(r.quit) }) })
			r.Close()
			if !ran {
				t.Fatal("do reported closed for a step that ran")
			}
		}
	})
}
