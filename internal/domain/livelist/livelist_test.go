package livelist

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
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

func mustView(t *testing.T, l *List) View {
	t.Helper()
	v, err := l.View()
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	return v
}

func TestNew(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		want := []Item{
			{1, "Book the meeting room", false, "Ada"},
			{2, "Order printer paper", false, "Ada"},
			{3, "Water the plants", false, "Ada"},
		}
		if v := mustView(t, l); !slices.Equal(v.Items, want) || v.Connected != 0 {
			t.Fatalf("View = %+v, want %v and 0 connected", v, want)
		}
	})
}

func TestNormalizeText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"trimmed", "  milk  ", "milk"},
		{"tab removed", "a\tb", "ab"},
		{"cut to 80 code points", strings.Repeat("é", 100), strings.Repeat("é", 80)},
		{"controls only", "\x00 \x7f", ""},
		{"markup kept", `<b>&amp;"'`, `<b>&amp;"'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeText(tt.in); got != tt.want {
				t.Errorf("NormalizeText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestUserName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Bea", "Bea"},
		{"abcdefghijkl", "abcdefghijkl"},
		{"", "Ada"},
		{"<script>", "Ada"},
		{"Bea1", "Ada"},
		{"abcdefghijklm", "Ada"},
		{"Zoë", "Ada"},
	}
	for _, tt := range tests {
		if got := UserName(tt.in); got != tt.want {
			t.Errorf("UserName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAdd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		it, err := l.Add("  milk\t ", "Bea")
		if err != nil || it != (Item{4, "milk", false, "Bea"}) {
			t.Fatalf("Add = %+v, %v", it, err)
		}
		if _, err := l.Add(" \x00 ", "Bea"); !errors.Is(err, ErrEmpty) {
			t.Errorf("empty Add error = %v, want ErrEmpty", err)
		}
		if err := l.Delete(4); err != nil {
			t.Fatal(err)
		}
		if it, _ := l.Add("eggs", "Bea"); it.ID != 5 {
			t.Errorf("id after delete = %d, want 5", it.ID)
		}
		for len(mustView(t, l).Items) < MaxItems {
			if _, err := l.Add("x", "Ada"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := l.Add("one more", "Ada"); !errors.Is(err, ErrFull) {
			t.Errorf("51st Add error = %v, want ErrFull", err)
		}
		if n := len(mustView(t, l).Items); n != MaxItems {
			t.Errorf("items = %d, want %d", n, MaxItems)
		}
	})
}

func TestSetDoneAndDelete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		ch, stop, err := l.Subscribe()
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		notified(ch)
		if err := l.SetDone(2, true); err != nil || !notified(ch) {
			t.Fatalf("SetDone(2, true) = %v, notified false", err)
		}
		if err := l.SetDone(2, true); err != nil || notified(ch) {
			t.Errorf("repeated SetDone: err %v, or notified", err)
		}
		if got := mustView(t, l).Items[1].Done; !got {
			t.Error("item 2 not done")
		}
		if err := l.SetDone(9, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetDone(9) = %v, want ErrNotFound", err)
		}
		if err := l.Delete(9); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(9) = %v, want ErrNotFound", err)
		}
		if notified(ch) {
			t.Error("a refused call notified")
		}
		if err := l.Delete(1); err != nil || !notified(ch) {
			t.Errorf("Delete(1) = %v, or not notified", err)
		}
		if err := l.Delete(1); !errors.Is(err, ErrNotFound) {
			t.Errorf("second Delete(1) = %v, want ErrNotFound", err)
		}
		if n := len(mustView(t, l).Items); n != 2 {
			t.Errorf("items = %d, want 2", n)
		}
	})
}

func TestSubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		a, stopA, err := l.Subscribe()
		if err != nil {
			t.Fatal(err)
		}
		if !notified(a) {
			t.Error("a not notified of its own joining")
		}
		b, stopB, _ := l.Subscribe()
		if !notified(a) || !notified(b) {
			t.Error("a and b not both notified when b joined")
		}
		if c := mustView(t, l).Connected; c != 2 {
			t.Errorf("Connected = %d, want 2", c)
		}
		stopA()
		stopA()
		if c := mustView(t, l).Connected; c != 1 {
			t.Errorf("Connected = %d, want 1", c)
		}
		if !notified(b) {
			t.Error("b not notified when a left")
		}
		if notified(a) {
			t.Error("a notified after it stopped")
		}

		// b never reads: adds must not block, and one notice stays pending.
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 40 {
				l.Add("x", "Ada")
			}
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("40 adds did not return")
		}
		if len(b) != 1 {
			t.Errorf("pending notices = %d, want 1", len(b))
		}
		stopB()
	})
}

func TestConcurrentAdds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		var wg sync.WaitGroup
		ids := make([]int, 10)
		for i := range ids {
			wg.Go(func() {
				it, err := l.Add("x", "Ada")
				if err != nil {
					t.Error(err)
				}
				ids[i] = it.ID
			})
		}
		wg.Wait()
		slices.Sort(ids)
		if len(slices.Compact(ids)) != 10 {
			t.Errorf("ids = %v, want 10 distinct", ids)
		}
		if a, b := mustView(t, l), mustView(t, l); !slices.Equal(a.Items, b.Items) || len(a.Items) != 13 {
			t.Errorf("views differ or wrong length: %v / %v", a.Items, b.Items)
		}
	})
}

func TestReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		sub, stopSub, _ := l.Subscribe()
		defer stopSub()
		watch, stopWatch := l.Watch("s1")
		defer stopWatch()
		notified(sub)
		l.Add("extra", "Bea")
		l.Add("more", "Bea") // ids 4 and 5
		l.SetDone(1, true)
		l.Delete(2)
		notified(sub)
		notified(watch)
		l.Reset("s2")
		if !notified(sub) || !notified(watch) {
			t.Error("subscriber or watcher not notified by Reset")
		}
		v := mustView(t, l)
		if len(v.Items) != 3 || v.Items[0] != (Item{1, "Book the meeting room", false, "Ada"}) || v.Connected != 1 {
			t.Errorf("View after Reset = %+v", v)
		}
		if it, _ := l.Add("again", "Ada"); it.ID != 6 {
			t.Errorf("id after Reset = %d, want 6", it.ID)
		}
		for _, id := range []int{4, 5} {
			if err := l.SetDone(id, true); !errors.Is(err, ErrNotFound) {
				t.Errorf("SetDone(%d) after Reset = %v, want ErrNotFound", id, err)
			}
			if err := l.Delete(id); !errors.Is(err, ErrNotFound) {
				t.Errorf("Delete(%d) after Reset = %v, want ErrNotFound", id, err)
			}
		}
	})
}

func TestSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		defer l.Close()
		stop := func() func() { _, s, _ := l.Subscribe(); return s }()
		defer stop()
		a, err := json.Marshal(l.Snapshot("s1"))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(l.Snapshot("s2"))
		if string(a) != string(b) {
			t.Errorf("snapshots differ: %s / %s", a, b)
		}
		for _, want := range []string{`"items":[{"id":1,"text":"Book the meeting room","done":false,"by":"Ada"}`, "Water the plants", `"connected":1`, `"scope":"This list is shared by every session."`} {
			if !strings.Contains(string(a), want) {
				t.Errorf("snapshot %s lacks %q", a, want)
			}
		}
	})
}

func TestClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New()
		sub, stopSub, _ := l.Subscribe()
		watch, stopWatch := l.Watch("s")
		l.Close()
		l.Close()
		for range sub { // a pending notice may come first
		}
		for range watch {
		}
		if _, err := l.View(); !errors.Is(err, ErrClosed) {
			t.Errorf("View = %v, want ErrClosed", err)
		}
		if _, err := l.Add("x", "Ada"); !errors.Is(err, ErrClosed) {
			t.Errorf("Add = %v, want ErrClosed", err)
		}
		if err := l.SetDone(1, true); !errors.Is(err, ErrClosed) {
			t.Errorf("SetDone = %v, want ErrClosed", err)
		}
		if err := l.Delete(1); !errors.Is(err, ErrClosed) {
			t.Errorf("Delete = %v, want ErrClosed", err)
		}
		if _, _, err := l.Subscribe(); !errors.Is(err, ErrClosed) {
			t.Errorf("Subscribe = %v, want ErrClosed", err)
		}
		w, stop := l.Watch("s")
		if _, ok := <-w; ok {
			t.Error("Watch on a closed list not closed")
		}
		stop()
		l.Reset("s")
		l.Snapshot("s")
		stopSub()
		stopWatch()
		time.Sleep(time.Second)
	})
}
