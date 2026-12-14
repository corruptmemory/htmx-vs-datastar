package todos

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	s1 = "session-one"
	s2 = "session-two"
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

func mustList(t *testing.T, s *Store, sess string) []Todo {
	t.Helper()
	l, err := s.List(session.ID(sess))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return l
}

func mustAdd(t *testing.T, s *Store, sess, title string) Todo {
	t.Helper()
	td, err := s.Add(session.ID(sess), title)
	if err != nil {
		t.Fatalf("Add(%q): %v", title, err)
	}
	return td
}

func titles(l []Todo) []string {
	var out []string
	for _, td := range l {
		out = append(out, td.Title)
	}
	return out
}

func TestNormalizeTitle(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"trimmed", "  milk  ", "milk"},
		{"tab removed", "a\tb", "ab"},
		{"line breaks removed", "a\r\nb\n", "ab"},
		{"C1 controls removed", "a\u0085b\u009fc", "abc"},
		{"cut to 200 code points", strings.Repeat("é", 300), strings.Repeat("é", 200)},
		{"exactly 200 kept", strings.Repeat("x", 200), strings.Repeat("x", 200)},
		{"cut then trimmed", strings.Repeat("x", 199) + "  y", strings.Repeat("x", 199)},
		{"controls only", "\x00 \x7f", ""},
		{"empty", "", ""},
		{"markup kept", `<b>&amp;"'`, `<b>&amp;"'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeTitle(tt.in); got != tt.want {
				t.Errorf("NormalizeTitle(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestAdd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		a := mustAdd(t, s, s1, "  milk\t ")
		if a != (Todo{1, "milk", false}) {
			t.Fatalf("Add = %+v", a)
		}
		if _, err := s.Add(s1, " \x00 "); !errors.Is(err, ErrEmpty) {
			t.Errorf("empty Add error = %v, want ErrEmpty", err)
		}
		b := mustAdd(t, s, s1, "eggs")
		if b.ID <= a.ID {
			t.Errorf("ids not increasing: %d then %d", a.ID, b.ID)
		}
		if err := s.Delete(s1, b.ID); err != nil {
			t.Fatal(err)
		}
		if c := mustAdd(t, s, s1, "flour"); c.ID != b.ID+1 {
			t.Errorf("id after delete = %d, want %d (never reused)", c.ID, b.ID+1)
		}
		// Sessions are separate: s2 starts empty, with its own ids.
		if l := mustList(t, s, s2); len(l) != 0 {
			t.Errorf("s2 list = %v, want empty", l)
		}
		if d := mustAdd(t, s, s2, "other"); d.ID != 1 {
			t.Errorf("s2 first id = %d, want 1", d.ID)
		}
		if got := titles(mustList(t, s, s1)); !slices.Equal(got, []string{"milk", "flour"}) {
			t.Errorf("s1 titles = %v", got)
		}
		// Fill s1 to the limit, then one more.
		for len(mustList(t, s, s1)) < MaxTodos {
			mustAdd(t, s, s1, "x")
		}
		if _, err := s.Add(s1, "one more"); !errors.Is(err, ErrFull) {
			t.Errorf("501st Add error = %v, want ErrFull", err)
		}
		if n := len(mustList(t, s, s1)); n != MaxTodos {
			t.Errorf("todos = %d, want %d", n, MaxTodos)
		}
		if _, err := s.Add(s2, "still room"); err != nil {
			t.Errorf("s2 Add after s1 full: %v", err)
		}
	})
}

func TestSetCompleted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		a := mustAdd(t, s, s1, "a")
		if err := s.SetCompleted(s1, a.ID, true); err != nil {
			t.Fatal(err)
		}
		if l := mustList(t, s, s1); !l[0].Completed {
			t.Errorf("not completed: %+v", l)
		}
		if err := s.SetCompleted(s1, 99, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("unknown id = %v, want ErrNotFound", err)
		}
		if err := s.SetCompleted(s2, a.ID, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("other session = %v, want ErrNotFound", err)
		}
	})
}

func TestSetAllCompleted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		var ids []int
		for _, ti := range []string{"a", "b", "c"} {
			ids = append(ids, mustAdd(t, s, s1, ti).ID)
		}
		mustAdd(t, s, s2, "other")
		all := func(sess string, want bool) bool {
			for _, td := range mustList(t, s, sess) {
				if td.Completed != want {
					return false
				}
			}
			return true
		}
		if err := s.SetAllCompleted(s1, true); err != nil || !all(s1, true) {
			t.Errorf("SetAllCompleted(true) = %v, all done %v", err, all(s1, true))
		}
		if !all(s2, false) {
			t.Error("another session's todos changed")
		}
		if err := s.SetAllCompleted(s1, false); err != nil || !all(s1, false) {
			t.Errorf("SetAllCompleted(false) = %v, all open %v", err, all(s1, false))
		}
		if err := s.SetCompleted(s1, ids[1], true); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAllCompleted(s1, true); err != nil || !all(s1, true) {
			t.Errorf("SetAllCompleted(true) after one done = %v, all done %v", err, all(s1, true))
		}
		if err := s.SetAllCompleted("empty", true); err != nil {
			t.Errorf("SetAllCompleted on an empty session = %v", err)
		}
	})
}

func TestRename(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		a := mustAdd(t, s, s1, "a")
		b := mustAdd(t, s, s1, "b")
		if err := s.SetCompleted(s1, a.ID, true); err != nil {
			t.Fatal(err)
		}
		deleted, err := s.Rename(session.ID(s1), a.ID, "  renamed \t")
		if err != nil || deleted {
			t.Fatalf("Rename = %v, %v", deleted, err)
		}
		want := []Todo{{a.ID, "renamed", true}, {b.ID, "b", false}}
		if l := mustList(t, s, s1); !slices.Equal(l, want) {
			t.Errorf("list = %v, want %v", l, want)
		}
		deleted, err = s.Rename(session.ID(s1), a.ID, " \x00 ")
		if err != nil || !deleted {
			t.Fatalf("empty Rename = %v, %v; want deleted", deleted, err)
		}
		if l := mustList(t, s, s1); !slices.Equal(l, []Todo{{b.ID, "b", false}}) {
			t.Errorf("list after delete = %v", l)
		}
		for _, title := range []string{"x", ""} {
			if _, err := s.Rename(session.ID(s1), a.ID, title); !errors.Is(err, ErrNotFound) {
				t.Errorf("Rename(gone, %q) = %v, want ErrNotFound", title, err)
			}
		}
		if _, err := s.Rename(session.ID(s2), b.ID, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Rename in another session = %v, want ErrNotFound", err)
		}
		long := strings.Repeat("é", 300)
		if _, err := s.Rename(session.ID(s1), b.ID, long); err != nil {
			t.Fatal(err)
		}
		if got := mustList(t, s, s1)[0].Title; got != strings.Repeat("é", MaxTitle) {
			t.Errorf("long title kept %d code points, want %d", len([]rune(got)), MaxTitle)
		}
	})
}

func TestDelete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		a := mustAdd(t, s, s1, "a")
		if err := s.Delete(s2, a.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete in another session = %v, want ErrNotFound", err)
		}
		if err := s.Delete(s1, a.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(s1, a.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("second Delete = %v, want ErrNotFound", err)
		}
	})
}

func TestClearCompleted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		var ids []int
		for _, ti := range []string{"a", "b", "c", "d", "e"} {
			ids = append(ids, mustAdd(t, s, s1, ti).ID)
		}
		mustAdd(t, s, s2, "other")
		for _, i := range []int{1, 3} {
			if err := s.SetCompleted(s1, ids[i], true); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.ClearCompleted(s1); err != nil {
			t.Fatal(err)
		}
		want := []Todo{{ids[0], "a", false}, {ids[2], "c", false}, {ids[4], "e", false}}
		if l := mustList(t, s, s1); !slices.Equal(l, want) {
			t.Errorf("list = %v, want %v", l, want)
		}
		if n := len(mustList(t, s, s2)); n != 1 {
			t.Errorf("other session has %d todos, want 1", n)
		}
		if err := s.ClearCompleted(s1); err != nil {
			t.Errorf("ClearCompleted with none done = %v", err)
		}
	})
}

func TestUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		ch, stop, err := s.Updates(session.ID(s1))
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		w, stopW := s.Watch(session.ID(s1))
		defer stopW()
		if notified(ch) || notified(w) {
			t.Fatal("a notice before any change")
		}
		a := mustAdd(t, s, s1, "a")
		b := mustAdd(t, s, s1, "b")
		notified(ch)
		notified(w)

		changes := []struct {
			name string
			do   func() error
		}{
			{"add", func() error { _, err := s.Add(session.ID(s1), "c"); return err }},
			{"complete", func() error { return s.SetCompleted(session.ID(s1), a.ID, true) }},
			{"rename", func() error { _, err := s.Rename(session.ID(s1), a.ID, "renamed"); return err }},
			{"rename to empty", func() error { _, err := s.Rename(session.ID(s1), b.ID, ""); return err }},
			{"delete", func() error { return s.Delete(session.ID(s1), a.ID) }},
			{"set all", func() error { return s.SetAllCompleted(session.ID(s1), true) }},
			{"clear completed", func() error { return s.ClearCompleted(session.ID(s1)) }},
			{"reset", func() error { s.Reset(session.ID(s1)); return nil }},
		}
		for _, c := range changes {
			if err := c.do(); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if !notified(ch) {
				t.Errorf("%s: no Updates notice", c.name)
			}
			if notified(ch) {
				t.Errorf("%s: more than one Updates notice", c.name)
			}
			if !notified(w) {
				t.Errorf("%s: no Watch notice", c.name)
			}
			if notified(w) {
				t.Errorf("%s: more than one Watch notice", c.name)
			}
		}

		// A refused call, or one that changes nothing, notifies nobody.
		c := mustAdd(t, s, s1, "c")
		if err := s.SetCompleted(session.ID(s1), c.ID, true); err != nil {
			t.Fatal(err)
		}
		notified(ch)
		notified(w)
		for name, err := range map[string]error{
			"unknown id":         s.SetCompleted(session.ID(s1), 99, true),
			"already completed":  s.SetCompleted(session.ID(s1), c.ID, true),
			"set all, no change": s.SetAllCompleted(session.ID(s1), true),
		} {
			if (name == "unknown id") != (err != nil) {
				t.Errorf("%s: err = %v", name, err)
			}
		}
		if _, err := s.Add(session.ID(s1), " "); err == nil {
			t.Error("empty Add succeeded")
		}
		if notified(ch) || notified(w) {
			t.Error("a refused or unchanged call notified")
		}

		// Another session's change does not notify.
		mustAdd(t, s, s2, "other")
		s.Reset(session.ID(s2))
		if notified(ch) || notified(w) {
			t.Error("another session's change notified")
		}

		// Two subscribers of one session both hear it; a stopped one does not.
		ch2, stop2, _ := s.Updates(session.ID(s1))
		mustAdd(t, s, s1, "d")
		if !notified(ch) || !notified(ch2) {
			t.Error("both subscribers not notified")
		}
		stop2()
		stop2()
		mustAdd(t, s, s1, "e")
		if !notified(ch) || notified(ch2) {
			t.Error("stopped subscriber notified, or live one not")
		}
	})
}

func TestUpdatesNeverBlocksWriters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		ch, stop, err := s.Updates(session.ID(s1))
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		// The reader never reads: 40 adds must return, leaving one notice.
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 40 {
				s.Add(session.ID(s1), "x")
			}
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("40 adds did not return")
		}
		if len(ch) != 1 {
			t.Errorf("pending notices = %d, want 1", len(ch))
		}
	})
}

func TestSnapshotAndWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		empty, err := json.Marshal(s.Snapshot(session.ID(s1)))
		if err != nil || !strings.Contains(string(empty), `"todos":[]`) {
			t.Fatalf("empty snapshot = %s, %v", empty, err)
		}
		w, stop := s.Watch(session.ID(s1))
		defer stop()
		wOther, stopOther := s.Watch(session.ID(s2))
		defer stopOther()
		td := mustAdd(t, s, s1, "milk")
		if !notified(w) || notified(wOther) {
			t.Error("Watch notice wrong after an add")
		}
		if err := s.SetCompleted(session.ID(s1), td.ID, true); err != nil || !notified(w) {
			t.Errorf("SetCompleted = %v, or Watch not notified", err)
		}
		b, _ := json.Marshal(s.Snapshot(session.ID(s1)))
		want := `"todos":[{"id":1,"title":"milk","completed":true}]`
		if !strings.Contains(string(b), want) {
			t.Errorf("snapshot %s lacks %s", b, want)
		}
		if o, _ := json.Marshal(s.Snapshot(session.ID(s2))); strings.Contains(string(o), "milk") {
			t.Errorf("other session's snapshot shows s1's todo: %s", o)
		}
	})
}

func TestReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		defer s.Close()
		fresh := New()
		defer fresh.Close()
		watch, stopWatch := s.Watch(session.ID(s1))
		defer stopWatch()
		upd, stopUpd, _ := s.Updates(session.ID(s1))
		defer stopUpd()

		a := mustAdd(t, s, s1, "a")
		b := mustAdd(t, s, s1, "b")
		s.SetCompleted(session.ID(s1), a.ID, true)
		s.Delete(session.ID(s1), b.ID) // ids 1 and 2 used
		other := mustAdd(t, s, s2, "kept")
		notified(watch)
		notified(upd)

		s.Reset(session.ID(s1))
		if !notified(watch) || !notified(upd) {
			t.Error("watcher or updates subscriber not notified by Reset")
		}
		// The whole state of s1 is the new state's.
		if got, want := s.Snapshot(session.ID(s1)), fresh.Snapshot(session.ID(s1)); !reflect.DeepEqual(got, want) {
			t.Errorf("Snapshot after Reset = %+v, want %+v", got, want)
		}
		if l := mustList(t, s, s1); len(l) != 0 {
			t.Errorf("List after Reset = %v, want empty", l)
		}
		// Another session is untouched.
		if l := mustList(t, s, s2); !slices.Equal(l, []Todo{other}) {
			t.Errorf("s2 after Reset of s1 = %v", l)
		}
		// Ids never repeat, so a stale request cannot reach a new todo.
		c := mustAdd(t, s, s1, "c")
		if c.ID != 3 {
			t.Errorf("id after Reset = %d, want 3", c.ID)
		}
		for _, id := range []int{a.ID, b.ID} {
			if err := s.SetCompleted(session.ID(s1), id, true); !errors.Is(err, ErrNotFound) {
				t.Errorf("SetCompleted(%d) after Reset = %v, want ErrNotFound", id, err)
			}
			if err := s.Delete(session.ID(s1), id); !errors.Is(err, ErrNotFound) {
				t.Errorf("Delete(%d) after Reset = %v, want ErrNotFound", id, err)
			}
		}
		// The limit counts from the reset state.
		s.Reset(session.ID(s1))
		for range MaxTodos {
			mustAdd(t, s, s1, "x")
		}
	})
}

func TestClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		upd, stopUpd, _ := s.Updates(session.ID(s1))
		watch, stopWatch := s.Watch(session.ID(s1))
		a := mustAdd(t, s, s1, "a")
		mustAdd(t, s, s2, "b")
		before, _ := json.Marshal(s.Snapshot(session.ID(s1)))
		s.Close()
		s.Close()
		for range upd { // a pending notice may come first
		}
		for range watch {
		}
		if _, err := s.List(session.ID(s1)); !errors.Is(err, ErrClosed) {
			t.Errorf("List = %v, want ErrClosed", err)
		}
		if _, err := s.Add(session.ID(s1), "x"); !errors.Is(err, ErrClosed) {
			t.Errorf("Add = %v, want ErrClosed", err)
		}
		if err := s.SetCompleted(session.ID(s1), a.ID, true); !errors.Is(err, ErrClosed) {
			t.Errorf("SetCompleted = %v, want ErrClosed", err)
		}
		if err := s.SetAllCompleted(session.ID(s1), true); !errors.Is(err, ErrClosed) {
			t.Errorf("SetAllCompleted = %v, want ErrClosed", err)
		}
		if _, err := s.Rename(session.ID(s1), a.ID, "x"); !errors.Is(err, ErrClosed) {
			t.Errorf("Rename = %v, want ErrClosed", err)
		}
		if err := s.Delete(session.ID(s1), a.ID); !errors.Is(err, ErrClosed) {
			t.Errorf("Delete = %v, want ErrClosed", err)
		}
		if err := s.ClearCompleted(session.ID(s1)); !errors.Is(err, ErrClosed) {
			t.Errorf("ClearCompleted = %v, want ErrClosed", err)
		}
		if _, _, err := s.Updates(session.ID(s1)); !errors.Is(err, ErrClosed) {
			t.Errorf("Updates = %v, want ErrClosed", err)
		}
		w, stop := s.Watch(session.ID(s1))
		if _, ok := <-w; ok {
			t.Error("Watch on a closed store not closed")
		}
		stop()
		s.Reset(session.ID(s1))
		after, _ := json.Marshal(s.Snapshot(session.ID(s1)))
		if string(after) != string(before) {
			t.Errorf("Snapshot after Close = %s, want the state at Close, %s", after, before)
		}
		stopUpd()
		stopUpd()
		stopWatch()
		synctest.Wait()
	})
}
