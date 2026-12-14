package customers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	sess  session.ID = "s1"
	sess2 session.ID = "s2"
)

var _ lab.Observable = (*Desk)(nil)

func good(email string) Draft {
	return Draft{Name: "Ada Brook", Email: email, Plan: "team", Seats: "12"}
}

func TestSaveWaitsThenStores(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		start := time.Now()
		c, err := d.Save(context.Background(), sess, Draft{Name: "  Ada Brook ", Email: " ada@example.com ", Plan: "team", Seats: " 12 "})
		if err != nil {
			t.Fatalf("Save: %v", err)
		}
		if w := time.Since(start); w < time.Second || w > 3*time.Second {
			t.Errorf("waited %v, want 1s to 3s", w)
		}
		if c.ID != 1 || c.Name != "Ada Brook" || c.Email != "ada@example.com" || c.Plan != "team" || c.Seats != 12 || !c.Saved.Equal(time.Now()) {
			t.Errorf("customer = %+v", c)
		}
		got := d.List(sess)
		if len(got) != 1 || got[0] != c {
			t.Errorf("List = %+v", got)
		}
		if other := d.List(sess2); len(other) != 0 {
			t.Errorf("other session sees %+v", other)
		}
	})
}

func TestDelayDeterministic(t *testing.T) {
	delays := func(seed uint64) []time.Duration {
		var out []time.Duration
		synctest.Test(t, func(t *testing.T) {
			d := NewDesk(clock.System{}, seed)
			defer d.Close()
			for i := range 3 {
				start := time.Now()
				email := string(rune('a'+i)) + "@example.com"
				if _, err := d.Save(context.Background(), sess, good(email)); err != nil {
					t.Fatalf("Save: %v", err)
				}
				out = append(out, time.Since(start))
			}
		})
		return out
	}
	a, b := delays(5), delays(5)
	if !slices.Equal(a, b) {
		t.Errorf("same seed: %v then %v", a, b)
	}
	if a[0] == a[1] && a[1] == a[2] {
		t.Errorf("one delay for every save: %v", a)
	}
	for _, w := range a {
		if w < time.Second || w > 3*time.Second {
			t.Errorf("delay %v outside 1s to 3s", w)
		}
	}
	if c := delays(6); slices.Equal(a, c) {
		t.Errorf("seeds 5 and 6 gave the same delays %v", a)
	}
}

func TestValidation(t *testing.T) {
	const (
		noName  = "Enter a name."
		longNm  = "Keep the name under 80 characters."
		badMail = "Enter an email address like name@example.com."
		dupMail = "That email address is already saved."
		noPlan  = "Choose a plan."
		badSeat = "Enter a number of seats from 1 to 500."
	)
	long := strings.Repeat("x", 81)
	tests := []struct {
		name string
		dr   Draft
		want []FieldError
	}{
		{"valid", good("new@example.com"), nil},
		{"blank everything", Draft{}, []FieldError{{"name", noName}, {"email", badMail}, {"plan", noPlan}, {"seats", badSeat}}},
		{"spaces only name", Draft{Name: "   ", Email: "a@example.com", Plan: "team", Seats: "1"}, []FieldError{{"name", noName}}},
		{"long name", Draft{Name: long, Email: "a@example.com", Plan: "team", Seats: "1"}, []FieldError{{"name", longNm}}},
		{"name of 80 two-byte runes", Draft{Name: strings.Repeat("é", 80), Email: "a@example.com", Plan: "team", Seats: "1"}, nil},
		{"name of 81 two-byte runes", Draft{Name: strings.Repeat("é", 81), Email: "a@example.com", Plan: "team", Seats: "1"}, []FieldError{{"name", longNm}}},
		{"name of 80", Draft{Name: long[:80], Email: "a@example.com", Plan: "team", Seats: "1"}, nil},
		{"email no at", good("nope.example.com"), []FieldError{{"email", badMail}}},
		{"email no dot", good("a@example"), []FieldError{{"email", badMail}}},
		{"email trailing dot", good("a@example."), []FieldError{{"email", badMail}}},
		{"email two ats", good("a@b@example.com"), []FieldError{{"email", badMail}}},
		{"email inner space", good("a b@example.com"), []FieldError{{"email", badMail}}},
		{"duplicate", good("taken@example.com"), []FieldError{{"email", dupMail}}},
		{"duplicate other case", good(" TAKEN@Example.com "), []FieldError{{"email", dupMail}}},
		{"unknown plan", Draft{Name: "A", Email: "a@example.com", Plan: "gold", Seats: "1"}, []FieldError{{"plan", noPlan}}},
		{"seats text", Draft{Name: "A", Email: "a@example.com", Plan: "team", Seats: "abc"}, []FieldError{{"seats", badSeat}}},
		{"seats zero", Draft{Name: "A", Email: "a@example.com", Plan: "team", Seats: "0"}, []FieldError{{"seats", badSeat}}},
		{"seats 501", Draft{Name: "A", Email: "a@example.com", Plan: "team", Seats: "501"}, []FieldError{{"seats", badSeat}}},
		{"seats 500", Draft{Name: "A", Email: "a@example.com", Plan: "team", Seats: "500"}, nil},
		{"seats 1", Draft{Name: "A", Email: "a@example.com", Plan: "starter", Seats: "1"}, nil},
		{"seats fraction", Draft{Name: "A", Email: "a@example.com", Plan: "team", Seats: "1.5"}, []FieldError{{"seats", badSeat}}},
		{"name and seats", Draft{Name: "", Email: "a@example.com", Plan: "business", Seats: "x"}, []FieldError{{"name", noName}, {"seats", badSeat}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDesk(clock.System{}, 1)
				defer d.Close()
				if _, err := d.Save(context.Background(), sess, good("taken@example.com")); err != nil {
					t.Fatalf("first Save: %v", err)
				}
				_, err := d.Save(context.Background(), sess, tt.dr)
				if tt.want == nil {
					if err != nil {
						t.Fatalf("err = %v", err)
					}
					got := d.List(sess)
					if len(got) != 2 || got[0].Name != strings.TrimSpace(tt.dr.Name) || got[0].Email != strings.TrimSpace(tt.dr.Email) || got[0].Plan != tt.dr.Plan {
						t.Errorf("stored %+v, want the second customer to be %+v", got, tt.dr)
					}
					return
				}
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("err = %v, want *ValidationError", err)
				}
				if !slices.Equal(ve.Errors, tt.want) {
					t.Errorf("errors = %v, want %v", ve.Errors, tt.want)
				}
				for _, fe := range tt.want {
					if ve.For(fe.Field) != fe.Message {
						t.Errorf("For(%q) = %q", fe.Field, ve.For(fe.Field))
					}
				}
				if ve.For("nothing") != "" || ve.Error() == "" {
					t.Errorf("For(nothing) = %q, Error() = %q", ve.For("nothing"), ve.Error())
				}
				if n := len(d.List(sess)); n != 1 {
					t.Errorf("a rejected save stored: %d customers", n)
				}
			})
		})
	}
}

func TestDuplicateInOtherSessionAllowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		a, errA := d.Save(context.Background(), sess, good("same@example.com"))
		b, errB := d.Save(context.Background(), sess2, good("same@example.com"))
		if errA != nil || errB != nil || a.ID != 1 || b.ID != 1 {
			t.Errorf("a = %+v %v, b = %+v %v", a, errA, b, errB)
		}
	})
}

// TestDuplicateWhileWaiting saves one email from four requests whose timers
// all fire at the same instant. Each starts later than the one before by the
// difference of the seed's consecutive delays, so that all four delays end
// together, which needs a seed whose first four delays decrease. The actor
// serves one save and rejects the other three. A desk that validated in one
// actor step and stored in a later one would let a second save validate
// between the two and store both; with four saves racing for 40 rounds on
// each of three seeds, that shows on every run.
func TestDuplicateWhileWaiting(t *testing.T) {
	const saves = 4
	tested := 0
	for seed := uint64(1); seed <= 5000 && tested < 3; seed++ {
		ref := NewDesk(clock.System{}, seed)
		var delays [saves]time.Duration
		ref.do(func(st *state) {
			for i := range delays {
				delays[i] = st.delay()
			}
		})
		ref.Close()
		if !slices.IsSortedFunc(delays[:], func(a, b time.Duration) int { return int(b - a) }) || len(slices.Compact(slices.Clone(delays[:]))) != saves {
			continue
		}
		tested++
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			// The goroutines wake together and the actor serves them in
			// whatever order the scheduler gives, so the broken desk is
			// caught on a share of the rounds; many rounds make that certain.
			for round := range 40 {
				synctest.Test(t, func(t *testing.T) {
					d := NewDesk(clock.System{}, seed)
					defer d.Close()
					var wg sync.WaitGroup
					results := make([]error, saves)
					for i := range results {
						wg.Add(1)
						go func() {
							defer wg.Done()
							_, results[i] = d.Save(context.Background(), sess, good("race@example.com"))
						}()
						if i+1 < saves {
							time.Sleep(delays[i] - delays[i+1]) // the next save's timer ends with this one's
						}
					}
					wg.Wait()
					var stored, rejected int
					for _, err := range results {
						var ve *ValidationError
						switch {
						case err == nil:
							stored++
						case errors.As(err, &ve) && ve.For("email") == "That email address is already saved.":
							rejected++
						default:
							t.Errorf("unexpected error %v", err)
						}
					}
					if stored != 1 || rejected != saves-1 {
						t.Errorf("round %d: stored %d, rejected %d", round, stored, rejected)
					}
					if n := len(d.List(sess)); n != 1 {
						t.Errorf("round %d: %d customers", round, n)
					}
				})
			}
		})
	}
	if tested == 0 {
		t.Fatal("no seed has four decreasing delays")
	}
}

// TestFinishedContextDrawsNoDelay saves with a context that is done already:
// it answers the context's error and leaves the seed's first delay for the
// next save.
func TestFinishedContextDrawsNoDelay(t *testing.T) {
	firstSave := func(d *Desk) time.Duration {
		start := time.Now()
		if _, err := d.Save(context.Background(), sess, good("a@example.com")); err != nil {
			t.Fatalf("Save: %v", err)
		}
		return time.Since(start)
	}
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 9)
		defer d.Close()
		want := firstSave(d)
		d2 := NewDesk(clock.System{}, 9)
		defer d2.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := d2.Save(ctx, sess, good("a@example.com")); !errors.Is(err, context.Canceled) {
			t.Errorf("Save with a done context = %v, want context.Canceled", err)
		}
		if got := firstSave(d2); got != want {
			t.Errorf("next save waited %v, want the seed's first delay %v", got, want)
		}
	})
}

func TestCanceledSaveStoresNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		ctx, cancel := context.WithCancel(context.Background())
		errc := make(chan error, 1)
		go func() {
			_, err := d.Save(ctx, sess, good("a@example.com"))
			errc <- err
		}()
		time.Sleep(500 * time.Millisecond)
		cancel()
		synctest.Wait()
		if err := <-errc; !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		time.Sleep(10 * time.Second)
		if n := len(d.List(sess)); n != 0 {
			t.Errorf("%d customers after a canceled save", n)
		}
	})
}

func TestListNewestFirstAndSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		snap := func() map[string]any {
			raw, err := json.Marshal(d.Snapshot(sess))
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			return m
		}
		if m := snap(); m["count"] != float64(0) || len(m["customers"].([]any)) != 0 {
			t.Errorf("empty snapshot = %v", m)
		}
		for i := range 12 {
			if _, err := d.Save(context.Background(), sess, good(string(rune('a'+i))+"@example.com")); err != nil {
				t.Fatal(err)
			}
		}
		l := d.List(sess)
		if len(l) != 12 || l[0].ID != 12 || l[11].ID != 1 {
			t.Errorf("List order: first %d last %d of %d", l[0].ID, l[len(l)-1].ID, len(l))
		}
		l[0].Name = "changed"
		if d.List(sess)[0].Name == "changed" {
			t.Error("List handed out the actor's slice")
		}
		m := snap()
		cs := m["customers"].([]any)
		if m["count"] != float64(12) || len(cs) != 10 || cs[0].(map[string]any)["id"] != float64(12) {
			t.Errorf("snapshot count %v, %d customers", m["count"], len(cs))
		}
	})
}

// TestReadsCreateNoState reads a session that never saved: List and
// Snapshot answer empty and keep no state for it.
func TestReadsCreateNoState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		if l := d.List(sess); l == nil || len(l) != 0 {
			t.Errorf("List = %#v, want empty and not nil", l)
		}
		if m, _ := d.Snapshot(sess).(map[string]any); m["count"] != 0 {
			t.Errorf("Snapshot = %v, want count 0", m)
		}
		var n int
		d.do(func(st *state) { n = len(st.sessions) })
		if n != 0 {
			t.Errorf("reads allocated %d sessions", n)
		}
	})
}

func TestWatchSignalsChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		ch, stop := d.Watch(sess)
		select {
		case <-ch:
			t.Fatal("notice before any change")
		default:
		}
		if _, err := d.Save(context.Background(), sess, good("a@example.com")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ch:
		default:
			t.Error("no notice after a save")
		}
		d.Reset(sess)
		select {
		case <-ch:
		default:
			t.Error("no notice after Reset")
		}
		stop()
		stop()
		if _, ok := <-ch; ok {
			t.Error("channel open after stop")
		}
	})
}

func TestResetAndAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		ch, stop := d.Watch(sess)
		for _, s := range []session.ID{sess, sess2} {
			if _, err := d.Save(context.Background(), s, good("a@example.com")); err != nil {
				t.Fatal(err)
			}
		}
		d.Reset(sess)
		if n := len(d.List(sess)); n != 0 {
			t.Errorf("after Reset %d customers", n)
		}
		if n := len(d.List(sess2)); n != 1 {
			t.Errorf("Reset touched another session: %d", n)
		}
		c, err := d.Save(context.Background(), sess, good("a@example.com"))
		if err != nil || c.ID != 1 {
			t.Errorf("after Reset: %+v %v", c, err)
		}

		d.Close()
		d.Close()
		if _, ok := <-ch; ok {
			// drain a pending notice, then the close
			if _, ok := <-ch; ok {
				t.Error("watch channel still open after Close")
			}
		}
		stop()
		if _, err := d.Save(context.Background(), sess, good("b@example.com")); !errors.Is(err, ErrClosed) {
			t.Errorf("Save after Close = %v", err)
		}
		if l := d.List(sess); len(l) != 0 {
			t.Errorf("List after Close = %v", l)
		}
		if s := d.Snapshot(sess); s != nil {
			t.Errorf("Snapshot after Close = %v", s)
		}
		d.Reset(sess)
		c2, stop2 := d.Watch(sess)
		if _, ok := <-c2; ok {
			t.Error("Watch after Close returned an open channel")
		}
		stop2()
	})
}

func TestCloseDuringDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		errc := make(chan error, 1)
		go func() {
			_, err := d.Save(context.Background(), sess, good("a@example.com"))
			errc <- err
		}()
		time.Sleep(100 * time.Millisecond)
		d.Close()
		closed := time.Now()
		if err := <-errc; !errors.Is(err, ErrClosed) {
			t.Errorf("err = %v, want ErrClosed", err)
		}
		if w := time.Since(closed); w != 0 {
			t.Errorf("Save returned %v after Close, want at once", w)
		}
	})
}

// TestStepThatRanReportsRan closes the desk from inside a step: the step ran,
// so do must say so.
func TestStepThatRanReportsRan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for range 200 {
			d := NewDesk(clock.System{}, 1)
			ran := d.do(func(*state) { d.closeOnce.Do(func() { close(d.quit) }) })
			d.Close()
			if !ran {
				t.Fatal("do reported closed for a step that ran")
			}
		}
	})
}
