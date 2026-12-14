package sales

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
)

// fixedClock is a clock.Clock whose Now is a fixed time.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time {
	return time.Date(2026, 12, 13, 15, 4, 5, 0, time.FixedZone("x", 3600))
}

func newBook(t *testing.T, seed uint64) *Book {
	t.Helper()
	b := NewBook(fixedClock{}, seed)
	t.Cleanup(b.Close)
	return b
}

func TestBookShape(t *testing.T) {
	b := newBook(t, 7)
	wantLast := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if !b.Last().Equal(wantLast) {
		t.Errorf("Last = %v, want %v", b.Last(), wantLast)
	}
	if got := int(b.Last().Sub(b.First()).Hours()/24) + 1; got != Days {
		t.Errorf("First..Last spans %d days, want %d", got, Days)
	}
	from, to := b.DefaultRange()
	s, err := b.Range(from, to)
	if err != nil {
		t.Fatalf("Range: %v", err)
	}
	if len(s.Days) != DefaultSpan || len(s.Channels) != len(Channels) {
		t.Fatalf("days = %d, channels = %d", len(s.Days), len(s.Channels))
	}
	if s.Days[len(s.Days)-1] != "2026-12-13" {
		t.Errorf("last day = %q", s.Days[len(s.Days)-1])
	}
	for i, c := range s.Channels {
		if c.Name != Channels[i] || len(c.Units) != DefaultSpan || len(c.Dollars) != DefaultSpan {
			t.Errorf("channel %d = %q with %d units, %d dollars", i, c.Name, len(c.Units), len(c.Dollars))
		}
		for d := range c.Units {
			if c.Units[d] < 0 || c.Dollars[d] < 0 {
				t.Errorf("%s day %d: %d units, %d dollars", c.Name, d, c.Units[d], c.Dollars[d])
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	tests := []struct {
		name     string
		seedA    uint64
		seedB    uint64
		wantSame bool
	}{
		{"same seed", 7, 7, true},
		{"other seed", 7, 8, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			get := func(seed uint64) Series {
				b := newBook(t, seed)
				s, err := b.Range(b.DefaultRange())
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			if got := reflect.DeepEqual(get(tt.seedA), get(tt.seedB)); got != tt.wantSame {
				t.Errorf("equal = %v, want %v", got, tt.wantSame)
			}
		})
	}
}

func TestRangeErrors(t *testing.T) {
	b := newBook(t, 7)
	tests := []struct {
		name     string
		from, to string
		want     string
	}{
		{"bad month", "2026-13-01", "2026-12-01", "Enter dates as YYYY-MM-DD."},
		{"not a date", "2026-12-01", "soon", "Enter dates as YYYY-MM-DD."},
		{"reversed", "2026-12-10", "2026-12-01", "The start date is after the end date."},
		{"before first", "2026-06-01", "2026-12-01", "Choose dates from " + b.First().Format(dateLayout) + " to 2026-12-13."},
		{"after last", "2026-12-01", "2026-12-14", "Choose dates from " + b.First().Format(dateLayout) + " to 2026-12-13."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := b.ParseRange(tt.from, tt.to)
			var re *RangeError
			if !errors.As(err, &re) || re.Message != tt.want || err.Error() != tt.want {
				t.Errorf("ParseRange(%q, %q) = %v, want %q", tt.from, tt.to, err, tt.want)
			}
		})
	}
	from, to, err := b.ParseRange("2026-12-01", "2026-12-13")
	if err != nil || to.Sub(from) != 12*24*time.Hour {
		t.Errorf("valid range = %v, %v, %v", from, to, err)
	}
}

// TestRangeFailsOnItsOwn covers the errors of Range itself, not through
// ParseRange.
func TestRangeFailsOnItsOwn(t *testing.T) {
	b := newBook(t, 7)
	day := func(s string) time.Time {
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	choose := "Choose dates from " + b.First().Format(dateLayout) + " to 2026-12-13."
	tests := []struct {
		name     string
		from, to time.Time
		want     string
	}{
		{"reversed", day("2026-12-10"), day("2026-12-01"), "The start date is after the end date."},
		{"before first", b.First().AddDate(0, 0, -1), day("2026-12-01"), choose},
		{"after last", day("2026-12-01"), b.Last().AddDate(0, 0, 1), choose},
		{"zero times", time.Time{}, time.Time{}, choose},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := b.Range(tt.from, tt.to)
			var re *RangeError
			if !errors.As(err, &re) || re.Message != tt.want {
				t.Errorf("Range = %v, want a RangeError %q", err, tt.want)
			}
			if len(s.Days) != 0 || len(s.Channels) != 0 {
				t.Errorf("Range returned figures %+v with its error", s)
			}
		})
	}
}

// TestSnapshotChannelsAreACopy changes the channel list of one Snapshot and
// checks that the next, and Channels itself, are untouched.
func TestSnapshotChannelsAreACopy(t *testing.T) {
	b := newBook(t, 7)
	got := b.Snapshot("s1").(map[string]any)["channels"].([]string)
	got[0] = "changed"
	if again := b.Snapshot("s1").(map[string]any)["channels"].([]string); again[0] != "Web" {
		t.Errorf("next Snapshot lists %q first, want Web", again[0])
	}
	if Channels[0] != "Web" {
		t.Errorf("Channels[0] = %q after changing a Snapshot, want Web", Channels[0])
	}
}

// TestRhythmAndTrend checks the shapes sales.go documents: a channel's
// weekend days sell its weekend factor times a weekday, and its base moves
// by its trend over the book.
func TestRhythmAndTrend(t *testing.T) {
	b := newBook(t, 7)
	s, err := b.Range(b.First(), b.Last())
	if err != nil {
		t.Fatal(err)
	}
	for c, ch := range s.Channels {
		m := models[c]
		var weekend, weekday float64
		var nWeekend, nWeekday int
		for i, u := range ch.Units {
			if wd := b.First().AddDate(0, 0, i).Weekday(); wd == time.Saturday || wd == time.Sunday {
				weekend += float64(u)
				nWeekend++
			} else {
				weekday += float64(u)
				nWeekday++
			}
		}
		if got := (weekend / float64(nWeekend)) / (weekday / float64(nWeekday)); math.Abs(got-m.weekend) > 0.1 {
			t.Errorf("%s: weekend over weekday = %.2f, want %.1f", ch.Name, got, m.weekend)
		}
		// Eight whole weeks at each end hold the same mix of weekdays.
		sum := func(lo, hi int) float64 {
			total := 0
			for _, u := range ch.Units[lo:hi] {
				total += u
			}
			return float64(total)
		}
		const window = 56
		got := sum(Days-window, Days) / sum(0, window)
		want := (1 + m.trend*0.845) / (1 + m.trend*0.155) // the base at each window's middle
		if math.Abs(got-want) > 0.06 {
			t.Errorf("%s: last 8 weeks over first 8 = %.2f, want %.2f", ch.Name, got, want)
		}
	}
}

func TestObservable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBook(clock.System{}, 7)
		snap, ok := b.Snapshot("s1").(map[string]any)
		if !ok || snap["days"] != Days {
			t.Fatalf("Snapshot = %#v", b.Snapshot("s1"))
		}
		ch, stop := b.Watch("s1")
		select {
		case <-ch:
			t.Fatal("Watch fired before Close")
		default:
		}
		b.Close()
		if _, open := <-ch; open {
			t.Error("Watch channel not closed by Close")
		}
		stop()
		b.Reset("s1")
		b.Close()
		ch2, stop2 := b.Watch("s1")
		if _, open := <-ch2; open {
			t.Error("Watch after Close not closed")
		}
		stop2()
		if b.Snapshot("s1") == nil {
			t.Error("Snapshot after Close is nil")
		}
	})
}
