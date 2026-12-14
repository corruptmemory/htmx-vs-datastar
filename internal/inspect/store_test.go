package inspect

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// entryFor returns an entry for session sess and the pane of example and
// column.
func entryFor(sess session.ID, example, column string) Entry {
	return Entry{Session: sess, Pane: Pane{Example: example, Column: column}, Kind: KindExchange}
}

// seqs returns the Seq of each entry, in order.
func seqs(es []Entry) []uint64 {
	out := make([]uint64, len(es))
	for i, e := range es {
		out[i] = e.Seq
	}
	return out
}

func TestStoreSlowSubscriberNeverBlocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewStore(500)
		defer s.Close()
		ch, stop := s.Subscribe("s1", "demo")
		defer stop()
		for range 10_000 {
			s.Add(entryFor("s1", "demo", "ds-sdk"))
		}
		synctest.Wait()
		n := 0
		for range ch {
			n++
		}
		if n != SubscriberBuffer {
			t.Errorf("slow subscriber got %d entries before its channel closed, want %d", n, SubscriberBuffer)
		}
		if got := len(s.Recent("s1", "demo")); got != 500 {
			t.Errorf("Recent kept %d entries, want 500", got)
		}
	})
}

func TestStoreTwoSubscribers(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	a, stopA := s.Subscribe("s1", "demo")
	defer stopA()
	b, stopB := s.Subscribe("s1", "demo")
	defer stopB()
	columns := []string{"ds-sdk", "ds-raw", "htmx"}
	for i := range 30 {
		s.Add(entryFor("s1", "demo", columns[i%3]))
	}
	var gotA, gotB []Entry
	for range 30 {
		gotA = append(gotA, <-a)
		gotB = append(gotB, <-b)
	}
	sa, sb := seqs(gotA), seqs(gotB)
	for i := range sa {
		if sa[i] != sb[i] {
			t.Fatalf("subscribers disagree at %d: %v vs %v", i, sa, sb)
		}
		if i > 0 && sa[i] <= sa[i-1] {
			t.Fatalf("Seq not increasing at %d: %v", i, sa)
		}
	}
}

func TestStoreSubscribeScope(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	ch, stop := s.Subscribe("s1", "demo")
	defer stop()
	s.Add(entryFor("s2", "demo", "ds-sdk"))  // another session
	s.Add(entryFor("s1", "other", "ds-sdk")) // another example
	s.Add(entryFor("s1", "demo", "htmx"))    // this one
	s.Add(entryFor("s1", "demo", "ds-raw"))  // and this one
	got := []Entry{<-ch, <-ch}
	for _, e := range got {
		if e.Session != "s1" || e.Pane.Example != "demo" {
			t.Errorf("subscriber got %+v, want only session s1, example demo", e)
		}
	}
	if got[0].Pane.Column != "htmx" || got[1].Pane.Column != "ds-raw" {
		t.Errorf("columns = %q, %q; want htmx, ds-raw", got[0].Pane.Column, got[1].Pane.Column)
	}
	select {
	case e := <-ch:
		t.Errorf("unexpected entry %+v", e)
	default:
	}
}

func TestStoreUnsubscribe(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	ch, stop := s.Subscribe("s1", "demo")
	stop()
	stop() // idempotent
	s.Add(entryFor("s1", "demo", "htmx"))
	if e, ok := <-ch; ok {
		t.Errorf("got %+v after stop, want a closed channel", e)
	}
}

func TestStoreRecentBounded(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	for range 600 {
		s.Add(entryFor("s1", "demo", "ds-sdk"))
	}
	got := s.Recent("s1", "demo")
	if len(got) != 500 {
		t.Fatalf("Recent kept %d entries, want 500", len(got))
	}
	if first, last := got[0].Seq, got[499].Seq; first != 101 || last != 600 {
		t.Errorf("kept Seq %d..%d, want 101..600", first, last)
	}
}

// TestStoreBoundedPerColumn checks that each column of an example is bounded
// on its own: a column that fills up drops only its own oldest entries.
func TestStoreBoundedPerColumn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewStore(3)
		defer s.Close()
		adds := []struct {
			column string
			n      int
		}{
			{"ds-raw", 2},  // Seq 1-2
			{"htmx", 1},    // Seq 3
			{"ds-sdk", 10}, // Seq 4-13; only 11-13 are kept
			{"htmx", 1},    // Seq 14
		}
		for _, a := range adds {
			for range a.n {
				s.Add(entryFor("s1", "demo", a.column))
			}
		}
		want := map[string][]uint64{
			"ds-raw": {1, 2},
			"htmx":   {3, 14},
			"ds-sdk": {11, 12, 13},
		}
		got := map[string][]uint64{}
		for _, e := range s.Recent("s1", "demo") {
			got[e.Pane.Column] = append(got[e.Pane.Column], e.Seq)
		}
		for col, seqs := range want {
			if !slices.Equal(got[col], seqs) {
				t.Errorf("%s kept Seq %v, want %v", col, got[col], seqs)
			}
		}
	})
}

func TestStoreRecentMergesColumns(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	columns := []string{"ds-sdk", "htmx", "ds-raw", "htmx", "ds-sdk"}
	for _, c := range columns {
		s.Add(entryFor("s1", "demo", c))
		s.Add(entryFor("s1", "other", c))
		s.Add(entryFor("s2", "demo", c))
	}
	got := s.Recent("s1", "demo")
	if len(got) != len(columns) {
		t.Fatalf("Recent returned %d entries, want %d", len(got), len(columns))
	}
	for i, e := range got {
		if e.Session != "s1" || e.Pane.Example != "demo" || e.Pane.Column != columns[i] {
			t.Errorf("entry %d = %+v, want s1/demo/%s", i, e, columns[i])
		}
		if i > 0 && e.Seq <= got[i-1].Seq {
			t.Errorf("Seq not increasing: %v", seqs(got))
		}
	}
}

func TestStoreClear(t *testing.T) {
	s := NewStore(500)
	defer s.Close()
	for _, c := range []string{"ds-sdk", "ds-raw", "htmx"} {
		s.Add(entryFor("s1", "demo", c))
		s.Add(entryFor("s1", "other", c))
		s.Add(entryFor("s2", "demo", c))
	}
	s.Clear("s1", "demo")
	tests := []struct {
		sess    session.ID
		example string
		want    int
	}{
		{"s1", "demo", 0},
		{"s1", "other", 3},
		{"s2", "demo", 3},
	}
	for _, tt := range tests {
		if got := len(s.Recent(tt.sess, tt.example)); got != tt.want {
			t.Errorf("Recent(%s, %s) has %d entries, want %d", tt.sess, tt.example, got, tt.want)
		}
	}
}

func TestStoreClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewStore(500)
		ch, stop := s.Subscribe("s1", "demo")
		s.Add(entryFor("s1", "demo", "htmx"))
		s.Close()
		if e := <-ch; e.Pane.Column != "htmx" {
			t.Errorf("buffered entry = %+v, want the htmx entry", e)
		}
		if _, ok := <-ch; ok {
			t.Error("subscriber channel still open after Close")
		}
		// After Close nothing blocks or panics.
		s.Add(entryFor("s1", "demo", "htmx"))
		s.Clear("s1", "demo")
		stop()
		if got := s.Recent("s1", "demo"); got != nil {
			t.Errorf("Recent after Close = %v, want nil", got)
		}
		late, lateStop := s.Subscribe("s1", "demo")
		lateStop()
		if _, ok := <-late; ok {
			t.Error("Subscribe after Close returned an open channel")
		}
	})
}

// TestEntryJSON covers an event entry's JSON: every field of the entry, and
// the event's size only when its data was cut.
func TestEntryJSON(t *testing.T) {
	tests := []struct {
		name      string
		ev        sse.Event
		eventKeys []string
		size      any // the event's size, nil when absent
	}{
		{"uncut event", sse.Event{Name: "tick", Data: "1"}, []string{"data", "name"}, nil},
		{"cut event", sse.Event{Name: "tick", Data: "12", Size: 100_000}, []string{"data", "name", "size"}, 100_000.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := entryFor("s1", "demo", "htmx")
			e.Kind = KindEvent
			e.Event = &tt.ev
			b, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			want := []string{"at", "elapsedMs", "event", "headers", "kind", "method", "pane", "path", "proto",
				"query", "rawBytes", "req", "reqBody", "respBody", "respType", "seq", "status", "wireBytes"}
			if keys := sortedKeys(got); !slices.Equal(keys, want) {
				t.Errorf("keys = %v, want %v", keys, want)
			}
			pane := got["pane"].(map[string]any)
			if pane["example"] != "demo" || pane["column"] != "htmx" {
				t.Errorf("pane = %v", pane)
			}
			if body := got["respBody"].(map[string]any); len(body) != 3 || body["truncated"] != false {
				t.Errorf("respBody = %v, want text, size and truncated", body)
			}
			ev := got["event"].(map[string]any)
			if keys := sortedKeys(ev); !slices.Equal(keys, tt.eventKeys) || ev["size"] != tt.size {
				t.Errorf("event = %v, want keys %v and size %v", ev, tt.eventKeys, tt.size)
			}
		})
	}
}

// sortedKeys returns the keys of m, sorted.
func sortedKeys(m map[string]any) []string {
	return slices.Sorted(maps.Keys(m))
}
