package users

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

const (
	sess  session.ID = "s1"
	sess2 session.ID = "s2"
)

func newStore(t *testing.T, seed uint64) *Store {
	t.Helper()
	s := NewStore(clock.System{}, seed)
	t.Cleanup(s.Close)
	return s
}

func list(t *testing.T, s *Store, id session.ID, q Query) Page {
	t.Helper()
	p, err := s.List(id, q)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return p
}

func TestListFiltersSortsPages(t *testing.T) {
	s := newStore(t, 7)
	first := list(t, s, sess, Query{})
	if first.Total != DefaultCount || first.Pages != 25 || len(first.Users) != PageSize || first.Page != 1 {
		t.Fatalf("default page: total %d pages %d users %d page %d", first.Total, first.Pages, len(first.Users), first.Page)
	}
	one := first.Users[3]
	tests := []struct {
		name  string
		q     Query
		check func(t *testing.T, p Page)
	}{
		{"one email", Query{Q: strings.ToUpper(one.Email)}, func(t *testing.T, p Page) {
			if p.Total != 1 || p.Users[0].ID != one.ID {
				t.Errorf("total %d users %v", p.Total, p.Users)
			}
		}},
		{"name substring", Query{Q: one.Name[:3]}, func(t *testing.T, p Page) {
			if p.Total < 1 {
				t.Error("no match")
			}
			for _, u := range p.Users {
				if !strings.Contains(strings.ToLower(u.Name+" "+u.Email), strings.ToLower(one.Name[:3])) {
					t.Errorf("%+v does not match", u)
				}
			}
		}},
		{"admin", Query{Role: RoleAdmin}, func(t *testing.T, p Page) {
			if p.Total == 0 || p.Total > DefaultCount/4 {
				t.Errorf("admins = %d", p.Total)
			}
			for _, u := range p.Users {
				if u.Role != RoleAdmin {
					t.Errorf("%+v is not admin", u)
				}
			}
		}},
		{"email desc", Query{Sort: SortEmail, Desc: true}, func(t *testing.T, p Page) {
			emails := make([]string, len(p.Users))
			for i, u := range p.Users {
				emails[i] = u.Email
			}
			if !slices.IsSortedFunc(emails, func(a, b string) int { return strings.Compare(b, a) }) {
				t.Errorf("not descending: %v", emails)
			}
		}},
		{"created asc", Query{Sort: SortCreated}, func(t *testing.T, p Page) {
			if !slices.IsSortedFunc(p.Users, func(a, b User) int { return a.Created.Compare(b.Created) }) {
				t.Error("created not ascending")
			}
		}},
		{"page 999 clamps", Query{Page: 999}, func(t *testing.T, p Page) {
			if p.Page != 25 || p.Query.Page != 25 || len(p.Users) != PageSize {
				t.Errorf("page %d query page %d users %d", p.Page, p.Query.Page, len(p.Users))
			}
		}},
		{"no match", Query{Q: "zzzzzz-nobody"}, func(t *testing.T, p Page) {
			if p.Total != 0 || p.Pages != 1 || p.Page != 1 || len(p.Users) != 0 {
				t.Errorf("%+v", p)
			}
		}},
		{"normalized query returned", Query{Q: "  x ", Sort: "bogus", Page: -1}, func(t *testing.T, p Page) {
			if p.Query.Q != "x" || p.Query.Sort != SortName || p.Query.Page != 1 {
				t.Errorf("query = %+v", p.Query)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { tt.check(t, list(t, s, sess, tt.q)) })
	}
}

// TestSortTiesOrderByID pins the order of users whose sort field is equal:
// by ID ascending, whichever way the sort runs.
func TestSortTiesOrderByID(t *testing.T) {
	s := newStore(t, 7)
	for _, desc := range []bool{false, true} {
		p := list(t, s, sess, Query{Sort: SortRole, Desc: desc})
		ties := 0
		for i := 1; i < len(p.Users); i++ {
			a, b := p.Users[i-1], p.Users[i]
			if a.Role != b.Role {
				continue
			}
			ties++
			if a.ID >= b.ID {
				t.Errorf("desc %v: users %d and %d share role %s, IDs out of order", desc, a.ID, b.ID, a.Role)
			}
		}
		if ties == 0 {
			t.Errorf("desc %v: no two users on the page share a role", desc)
		}
	}
}

func TestSeededData(t *testing.T) {
	s := newStore(t, 3)
	var all []User
	for p := 1; p <= 25; p++ {
		all = append(all, list(t, s, sess, Query{Page: p}).Users...)
	}
	if len(all) != DefaultCount {
		t.Fatalf("got %d users", len(all))
	}
	emails := map[string]bool{}
	roles := map[Role]int{}
	inactive := 0
	now := time.Now()
	for _, u := range all {
		if emails[u.Email] || !strings.HasSuffix(u.Email, "@example.com") || strings.TrimSpace(u.Name) == "" {
			t.Fatalf("bad user %+v", u)
		}
		emails[u.Email] = true
		roles[u.Role]++
		if !u.Active {
			inactive++
		}
		if u.Created.After(now) || u.Created.Before(now.AddDate(-3, 0, -1)) {
			t.Errorf("created %v out of range", u.Created)
		}
	}
	if roles[RoleAdmin] < 20 || roles[RoleAdmin] > 90 || roles[RoleEditor] < 100 || roles[RoleEditor] > 200 || roles[RoleViewer] < 250 {
		t.Errorf("roles = %v", roles)
	}
	if inactive < 5 || inactive > 70 {
		t.Errorf("inactive = %d", inactive)
	}
}

// fixedClock reports one instant, so seeded creation times repeat.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }

func TestDeterministicSeed(t *testing.T) {
	mk := func(seed uint64) *Store {
		s := NewStore(fixedClock{}, seed)
		t.Cleanup(s.Close)
		return s
	}
	a, b, c := mk(7), mk(7), mk(8)
	pa, pb, pc := list(t, a, sess, Query{}), list(t, b, sess, Query{}), list(t, c, sess, Query{})
	if !slices.Equal(pa.Users, pb.Users) {
		t.Error("same seed gave different pages")
	}
	if slices.Equal(pa.Users, pc.Users) {
		t.Error("different seed gave the same page")
	}
}

func TestUpdateValidates(t *testing.T) {
	s := newStore(t, 7)
	page := list(t, s, sess, Query{})
	u, other := page.Users[0], page.Users[1]
	tests := []struct {
		name  string
		edit  Edit
		field string
		msg   string
	}{
		{"empty name", Edit{"  ", u.Email, "admin"}, "name", "Enter a name."},
		{"long name", Edit{strings.Repeat("é", 61), u.Email, "admin"}, "name", "Keep the name under 60 characters."},
		{"no at", Edit{"Ok", "nope", "admin"}, "email", "Enter an email address like name@example.com."},
		{"no dot", Edit{"Ok", "a@b", "admin"}, "email", "Enter an email address like name@example.com."},
		{"two ats", Edit{"Ok", "a@b@c.com", "admin"}, "email", "Enter an email address like name@example.com."},
		{"taken", Edit{"Ok", strings.ToUpper(other.Email), "admin"}, "email", "Another user has that email address."},
		{"bad role", Edit{"Ok", u.Email, "owner"}, "role", "Choose a role."},
		{"empty role", Edit{"Ok", u.Email, ""}, "role", "Choose a role."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Update(sess, u.ID, tt.edit)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v", err)
			}
			if got := ve.For(tt.field); got != tt.msg {
				t.Errorf("For(%s) = %q, want %q", tt.field, got, tt.msg)
			}
		})
	}
	// Errors come in field order.
	_, err := s.Update(sess, u.ID, Edit{"", "x", "y"})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Errors) != 3 || ve.Errors[0].Field != "name" || ve.Errors[1].Field != "email" || ve.Errors[2].Field != "role" {
		t.Errorf("field order: %v", err)
	}
	// Own email in another case is fine.
	got, err := s.Update(sess, u.ID, Edit{" New Name ", strings.ToUpper(u.Email), "viewer"})
	if err != nil || got.Name != "New Name" || got.Role != RoleViewer || got.ID != u.ID || got.Created != u.Created {
		t.Fatalf("valid edit = %+v, %v", got, err)
	}
	if g, err := s.Get(sess, u.ID); err != nil || g != got {
		t.Errorf("Get = %+v, %v; want %+v", g, err, got)
	}
}

func TestNotFound(t *testing.T) {
	s := newStore(t, 7)
	id := list(t, s, sess, Query{}).Users[0].ID
	if _, err := s.Delete(sess, id); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{9999, id} {
		if _, err := s.Get(sess, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%d) = %v", id, err)
		}
		if _, err := s.Update(sess, id, Edit{"A", "a@b.co", "admin"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("Update(%d) = %v", id, err)
		}
		if _, err := s.Delete(sess, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(%d) = %v", id, err)
		}
	}
}

func TestSessionsAreIndependent(t *testing.T) {
	s := newStore(t, 7)
	u := list(t, s, sess, Query{}).Users[0]
	del, err := s.Delete(sess, u.ID)
	if err != nil || del != u {
		t.Fatalf("Delete = %+v, %v", del, err)
	}
	if p := list(t, s, sess, Query{}); p.Total != DefaultCount-1 {
		t.Errorf("own total = %d", p.Total)
	}
	if p := list(t, s, sess2, Query{}); p.Total != DefaultCount {
		t.Errorf("other total = %d", p.Total)
	}
	if _, err := s.Get(sess2, u.ID); err != nil {
		t.Errorf("other session lost user: %v", err)
	}
}

func TestCopiesDoNotAlias(t *testing.T) {
	s := newStore(t, 7)
	p := list(t, s, sess, Query{})
	p.Users[0].Name = "Mutated"
	if q := list(t, s, sess, Query{}); q.Users[0].Name == "Mutated" {
		t.Error("List result aliases the store")
	}
	m := s.Snapshot(sess).(map[string]any)
	m["users"] = -1
	if s.Snapshot(sess).(map[string]any)["users"] == -1 {
		t.Error("Snapshot aliases the store")
	}
}

func TestSetActive(t *testing.T) {
	s := newStore(t, 7)
	ids := []int{3, 7, 9999}
	// Make sure 3 and 7 start active.
	if _, err := s.SetActive(sess, []int{3, 7}, true); err != nil {
		t.Fatal(err)
	}
	if n, err := s.SetActive(sess, ids, false); n != 2 || err != nil {
		t.Errorf("first = %d, %v", n, err)
	}
	if n, err := s.SetActive(sess, ids, false); n != 0 || err != nil {
		t.Errorf("again = %d, %v", n, err)
	}
	if u, _ := s.Get(sess, 3); u.Active {
		t.Error("user 3 still active")
	}
	if n, _ := s.SetActive(sess, []int{3}, true); n != 1 {
		t.Errorf("activate = %d", n)
	}
}

// TestSetActiveDeduplicates covers ids that repeat, singly and in bulk.
func TestSetActiveDeduplicates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t, 7)
		if _, err := s.SetActive(sess, []int{3, 7}, true); err != nil {
			t.Fatal(err)
		}
		if n, err := s.SetActive(sess, []int{3, 3, 7, 3, 7, 9999, 9999}, false); n != 2 || err != nil {
			t.Errorf("repeated ids = %d, %v; want 2", n, err)
		}
		all := make([]int, 0, 20*DefaultCount)
		for range 20 {
			for id := 1; id <= DefaultCount; id++ {
				all = append(all, id)
			}
		}
		if _, err := s.SetActive(sess, all, true); err != nil {
			t.Fatal(err)
		}
		if n, err := s.SetActive(sess, all, false); n != DefaultCount || err != nil {
			t.Errorf("every id 20 times = %d, %v; want %d", n, err, DefaultCount)
		}
	})
}

func TestSnapshotAndReset(t *testing.T) {
	s := newStore(t, 7)
	snap := func() (n int, active int, roles map[string]int, changes []string) {
		t.Helper()
		b, err := json.Marshal(s.Snapshot(sess))
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			Users   int            `json:"users"`
			Active  int            `json:"active"`
			Roles   map[string]int `json:"roles"`
			Changes []string       `json:"changes"`
		}
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"changes":[`) {
			t.Fatalf("changes not an array: %s", b)
		}
		return v.Users, v.Active, v.Roles, v.Changes
	}
	n, _, roles, changes := snap()
	if n != DefaultCount || roles["admin"]+roles["editor"]+roles["viewer"] != DefaultCount || len(changes) != 0 {
		t.Fatalf("start: %d %v %v", n, roles, changes)
	}
	if _, err := s.Delete(sess, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(sess, 17, Edit{"Zed Quill", "zed.quill@example.com", "viewer"}); err != nil {
		t.Fatal(err)
	}
	s.SetActive(sess, []int{5, 6, 8}, false)
	s.SetActive(sess, []int{5}, true)
	n, _, _, changes = snap()
	want := []string{"activated 1 user", "deactivated 3 users", "updated user 17", "deleted user 3"}
	if n != DefaultCount-1 || !slices.Equal(changes, want) {
		t.Errorf("after: n %d changes %v", n, changes)
	}
	s.Reset(sess)
	if p := list(t, s, sess, Query{}); p.Total != DefaultCount {
		t.Errorf("after Reset total = %d", p.Total)
	}
	if _, _, _, changes = snap(); len(changes) != 0 {
		t.Errorf("changes after Reset = %v", changes)
	}
}

func TestChangesKeepTen(t *testing.T) {
	s := newStore(t, 7)
	for id := 1; id <= 12; id++ {
		if _, err := s.Delete(sess, id); err != nil {
			t.Fatal(err)
		}
	}
	c := s.Snapshot(sess).(map[string]any)["changes"].([]string)
	if len(c) != 10 || c[0] != "deleted user 12" || c[9] != "deleted user 3" {
		t.Errorf("changes = %v", c)
	}
}

func TestWatchSignalsChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewStore(clock.System{}, 7)
		defer s.Close()
		w, stop := s.Watch(sess)
		defer stop()
		if cap(w) != 1 {
			t.Fatalf("cap = %d", cap(w))
		}
		got := func(what string) {
			t.Helper()
			synctest.Wait()
			select {
			case <-w:
			default:
				t.Fatalf("no notice after %s", what)
			}
		}
		none := func(what string) {
			t.Helper()
			synctest.Wait()
			select {
			case <-w:
				t.Fatalf("notice after %s", what)
			default:
			}
		}
		s.Update(sess, 1, Edit{"Zed Quill", "zed.quill@example.com", "admin"})
		got("Update")
		s.Delete(sess, 2)
		got("Delete")
		s.SetActive(sess, []int{4}, false)
		got("SetActive")
		s.SetActive(sess, []int{4}, false)
		none("a SetActive that changed nothing")
		s.Update(sess2, 1, Edit{"Zed Quill", "zed.quill@example.com", "admin"})
		none("another session's change")
		s.Reset(sess)
		got("Reset")
	})
}

func TestAfterClose(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		afterClose(t)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a call on a closed store did not return within 1 s")
	}
}

// afterClose checks every method of a closed store.
func afterClose(t *testing.T) {
	s := NewStore(clock.System{}, 7)
	w, stopW := s.Watch(sess)
	s.Close()
	s.Close()
	if _, ok := <-w; ok {
		t.Error("Watch channel not closed by Close")
	}
	stopW()
	if _, err := s.List(sess, Query{}); !errors.Is(err, ErrClosed) {
		t.Errorf("List = %v", err)
	}
	if _, err := s.Get(sess, 1); !errors.Is(err, ErrClosed) {
		t.Errorf("Get = %v", err)
	}
	if _, err := s.Update(sess, 1, Edit{}); !errors.Is(err, ErrClosed) {
		t.Errorf("Update = %v", err)
	}
	if _, err := s.Delete(sess, 1); !errors.Is(err, ErrClosed) {
		t.Errorf("Delete = %v", err)
	}
	if _, err := s.SetActive(sess, []int{1}, true); !errors.Is(err, ErrClosed) {
		t.Errorf("SetActive = %v", err)
	}
	s.Snapshot(sess)
	s.Reset(sess)
	w2, stop2 := s.Watch(sess)
	if _, ok := <-w2; ok {
		t.Error("Watch after Close not closed")
	}
	stop2()
}

func TestRaceClose(t *testing.T) {
	for range 300 {
		s := NewStore(clock.System{}, 1)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(2)
			go func() {
				defer wg.Done()
				s.Delete(sess, 3)
				s.List(sess, Query{})
				s.Reset(sess)
			}()
			go func() {
				defer wg.Done()
				_, stop := s.Watch(sess)
				stop()
			}()
		}
		s.Close()
		wg.Wait()
	}
}

// TestStepThatRanReportsRan closes the store from inside a step: the step
// ran, so do must say so.
func TestStepThatRanReportsRan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for range 200 {
			s := NewStore(clock.System{}, 1)
			ran := s.do(func(*storeState) { s.closeOnce.Do(func() { close(s.quit) }) })
			s.Close()
			if !ran {
				t.Fatal("do reported closed for a step that ran")
			}
		}
	})
}
