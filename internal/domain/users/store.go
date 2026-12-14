package users

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// maxChanges is the number of entries a Snapshot's changes list keeps.
const maxChanges = 10

var (
	firstNames = []string{
		"Ada", "Bram", "Cleo", "Dara", "Elio", "Faye", "Gus", "Hana", "Ivo", "Juno",
		"Kira", "Leif", "Mona", "Nico", "Odette", "Pip", "Quinn", "Rhea", "Sol", "Tove",
	}
	lastNames = []string{
		"Ashdown", "Brook", "Calder", "Dunmore", "Ellery", "Fenwick", "Gale", "Hollis", "Ingram", "Jessop",
		"Kestrel", "Lowell", "Marlow", "Nolan", "Orchard", "Penrose", "Quill", "Rowan", "Sutton", "Thorne",
	}
)

// Store holds the users of every session. Sessions read one shared seeded
// list until their first change, which gives them a copy. One actor goroutine
// owns all state. Every method is safe for concurrent use and returns
// promptly after Close. Store implements lab.Observable.
type Store struct {
	reqs      chan func(*storeState)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// sessState is a session's copy of the users and its changes, newest first.
type sessState struct {
	users   []User
	changes []string
}

// storeState is the state owned by the actor goroutine.
type storeState struct {
	seeded   []User // never modified; sorted by ID
	sessions map[session.ID]*sessState
	watches  map[session.ID]map[int]chan struct{}
	nextID   int
}

// NewStore starts a store whose seeded list of [DefaultCount] users comes from
// seed. The same seed and clock time give the same users.
func NewStore(clk clock.Clock, seed uint64) *Store {
	s := &Store{
		reqs: make(chan func(*storeState)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &storeState{
		seeded:   seedUsers(clk.Now(), seed),
		sessions: map[session.ID]*sessState{},
		watches:  map[session.ID]map[int]chan struct{}{},
	}
	go s.run(st)
	return s
}

// seedUsers makes the shared list.
func seedUsers(now time.Time, seed uint64) []User {
	rng := rand.New(rand.NewPCG(seed, 0x75736572))
	span := now.Sub(now.AddDate(-3, 0, 0))
	out := make([]User, DefaultCount)
	for i := range out {
		first := firstNames[rng.IntN(len(firstNames))]
		last := lastNames[rng.IntN(len(lastNames))]
		role := RoleViewer
		switch p := rng.IntN(100); {
		case p < 10:
			role = RoleAdmin
		case p < 40:
			role = RoleEditor
		}
		out[i] = User{
			ID:      i + 1,
			Name:    first + " " + last,
			Email:   fmt.Sprintf("%s.%s%d@example.com", strings.ToLower(first), strings.ToLower(last), i+1),
			Role:    role,
			Active:  rng.IntN(100) >= 6,
			Created: now.Add(-time.Duration(rng.Int64N(int64(span)))),
		}
	}
	return out
}

// run is the actor loop.
func (s *Store) run(st *storeState) {
	defer close(s.done)
	defer func() {
		for _, m := range st.watches {
			for _, ch := range m {
				close(ch)
			}
		}
	}()
	for {
		select {
		case <-s.quit:
			return
		case fn := <-s.reqs:
			fn(st)
		}
	}
}

// do runs fn on the actor and waits for it. It reports false only when fn
// never ran: once the actor has taken fn it runs it to the end, so the
// result of a step that ran always reaches the caller.
func (s *Store) do(fn func(*storeState)) bool {
	ran := make(chan struct{})
	req := func(st *storeState) { fn(st); close(ran) }
	select {
	case s.reqs <- req:
	case <-s.done:
		return false
	}
	<-ran
	return true
}

// view returns the users sess sees: its copy, else the shared list. The
// caller must not modify it.
func (st *storeState) view(sess session.ID) []User {
	if ss, ok := st.sessions[sess]; ok {
		return ss.users
	}
	return st.seeded
}

// mutable returns sess's state, copying the shared list on first use.
func (st *storeState) mutable(sess session.ID) *sessState {
	ss, ok := st.sessions[sess]
	if !ok {
		ss = &sessState{users: slices.Clone(st.seeded)}
		st.sessions[sess] = ss
	}
	return ss
}

// record logs a change, newest first, and signals the session's watchers.
func (st *storeState) record(sess session.ID, ss *sessState, format string, args ...any) {
	ss.changes = slices.Insert(ss.changes, 0, fmt.Sprintf(format, args...))
	if len(ss.changes) > maxChanges {
		ss.changes = ss.changes[:maxChanges]
	}
	st.notify(sess)
}

// notify signals the session's watchers.
func (st *storeState) notify(sess session.ID) {
	for _, ch := range st.watches[sess] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// index returns the position of id in users, which is sorted by ID.
func index(users []User, id int) (int, bool) {
	return slices.BinarySearchFunc(users, id, func(u User, id int) int { return cmp.Compare(u.ID, id) })
}

// List returns the page of sess's users that q selects. It normalizes q first
// and clamps the page. It fails with [ErrClosed] after Close.
func (s *Store) List(sess session.ID, q Query) (Page, error) {
	q = q.Normalize()
	var out Page
	if !s.do(func(st *storeState) { out = runQuery(st.view(sess), q) }) {
		return Page{}, ErrClosed
	}
	return out, nil
}

// runQuery filters, sorts and pages users. The page it returns is a new slice.
func runQuery(users []User, q Query) Page {
	needle := strings.ToLower(q.Q)
	var match []User
	for _, u := range users {
		if q.Role != "" && u.Role != q.Role {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(u.Name), needle) && !strings.Contains(strings.ToLower(u.Email), needle) {
			continue
		}
		match = append(match, u)
	}
	slices.SortStableFunc(match, func(a, b User) int {
		var c int
		switch q.Sort {
		case SortEmail:
			c = strings.Compare(strings.ToLower(a.Email), strings.ToLower(b.Email))
		case SortRole:
			c = strings.Compare(string(a.Role), string(b.Role))
		case SortCreated:
			c = a.Created.Compare(b.Created)
		default:
			c = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if q.Desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	pages := max(1, (len(match)+PageSize-1)/PageSize)
	q.Page = min(q.Page, pages)
	lo := (q.Page - 1) * PageSize
	hi := min(lo+PageSize, len(match))
	return Page{
		Users: slices.Clone(match[lo:hi]),
		Total: len(match),
		Page:  q.Page,
		Pages: pages,
		Query: q,
	}
}

// Get returns the user with id. It fails with [ErrNotFound] and, after Close,
// [ErrClosed].
func (s *Store) Get(sess session.ID, id int) (User, error) {
	var u User
	var err error
	if !s.do(func(st *storeState) {
		users := st.view(sess)
		i, ok := index(users, id)
		if !ok {
			err = ErrNotFound
			return
		}
		u = users[i]
	}) {
		return User{}, ErrClosed
	}
	return u, err
}

// validate checks e for user id among users and returns the cleaned edit.
func validate(users []User, id int, e Edit) (Edit, *ValidationError) {
	e.Name = strings.TrimSpace(e.Name)
	e.Email = strings.TrimSpace(e.Email)
	var ve ValidationError
	switch {
	case e.Name == "":
		ve.Errors = append(ve.Errors, FieldError{"name", "Enter a name."})
	case utf8.RuneCountInString(e.Name) > maxName:
		ve.Errors = append(ve.Errors, FieldError{"name", "Keep the name under 60 characters."})
	}
	switch {
	case !validEmail(e.Email):
		ve.Errors = append(ve.Errors, FieldError{"email", "Enter an email address like name@example.com."})
	case slices.ContainsFunc(users, func(u User) bool { return u.ID != id && strings.EqualFold(u.Email, e.Email) }):
		ve.Errors = append(ve.Errors, FieldError{"email", "Another user has that email address."})
	}
	if !slices.Contains(Roles, Role(e.Role)) {
		ve.Errors = append(ve.Errors, FieldError{"role", "Choose a role."})
	}
	if len(ve.Errors) > 0 {
		return e, &ve
	}
	return e, nil
}

// Update changes user id to e and returns the user. It fails with a
// *[ValidationError], [ErrNotFound] and, after Close, [ErrClosed].
func (s *Store) Update(sess session.ID, id int, e Edit) (User, error) {
	var u User
	var err error
	if !s.do(func(st *storeState) {
		users := st.view(sess)
		if _, ok := index(users, id); !ok {
			err = ErrNotFound
			return
		}
		clean, ve := validate(users, id, e)
		if ve != nil {
			err = ve
			return
		}
		ss := st.mutable(sess)
		i, _ := index(ss.users, id)
		ss.users[i].Name, ss.users[i].Email, ss.users[i].Role = clean.Name, clean.Email, Role(clean.Role)
		u = ss.users[i]
		st.record(sess, ss, "updated user %d", id)
	}) {
		return User{}, ErrClosed
	}
	return u, err
}

// Delete removes user id and returns it. It fails with [ErrNotFound] and,
// after Close, [ErrClosed].
func (s *Store) Delete(sess session.ID, id int) (User, error) {
	var u User
	var err error
	if !s.do(func(st *storeState) {
		if _, ok := index(st.view(sess), id); !ok {
			err = ErrNotFound
			return
		}
		ss := st.mutable(sess)
		i, _ := index(ss.users, id)
		u = ss.users[i]
		ss.users = slices.Delete(ss.users, i, i+1)
		st.record(sess, ss, "deleted user %d", id)
	}) {
		return User{}, ErrClosed
	}
	return u, err
}

// SetActive sets Active on the users with the given ids and returns how many
// changed. Unknown ids and users already in that state are skipped. It fails
// with [ErrClosed] after Close.
func (s *Store) SetActive(sess session.ID, ids []int, active bool) (int, error) {
	n := 0
	if !s.do(func(st *storeState) {
		view := st.view(sess)
		var hit []int
		seen := map[int]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if i, ok := index(view, id); ok && view[i].Active != active {
				hit = append(hit, id)
			}
		}
		if len(hit) == 0 {
			return
		}
		ss := st.mutable(sess)
		for _, id := range hit {
			i, _ := index(ss.users, id)
			ss.users[i].Active = active
		}
		n = len(hit)
		verb := "deactivated"
		if active {
			verb = "activated"
		}
		noun := "users"
		if n == 1 {
			noun = "user"
		}
		st.record(sess, ss, "%s %d %s", verb, n, noun)
	}) {
		return 0, ErrClosed
	}
	return n, nil
}

// Snapshot returns the session's counts and recent changes as a JSON-ready
// map: users, active, roles (a count per role) and changes (the last 10,
// newest first). After Close it returns nil.
func (s *Store) Snapshot(sess session.ID) any {
	var out map[string]any
	s.do(func(st *storeState) {
		users := st.view(sess)
		roles := map[string]int{}
		for _, r := range Roles {
			roles[string(r)] = 0
		}
		active := 0
		for _, u := range users {
			roles[string(u.Role)]++
			if u.Active {
				active++
			}
		}
		changes := []string{}
		if ss, ok := st.sessions[sess]; ok {
			changes = slices.Clone(ss.changes)
		}
		out = map[string]any{"users": len(users), "active": active, "roles": roles, "changes": changes}
	})
	if out == nil {
		return nil
	}
	return out
}

// Watch returns a channel with a buffer of one that receives a value after
// every change to the session's users, and a function that ends the watch and
// closes the channel. Changes in a burst merge into one pending value. The
// function is safe to call more than once and after Close. On a closed store
// the channel is returned closed.
func (s *Store) Watch(sess session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !s.do(func(st *storeState) {
		ch = make(chan struct{}, 1)
		id = st.nextID
		st.nextID++
		if st.watches[sess] == nil {
			st.watches[sess] = map[int]chan struct{}{}
		}
		st.watches[sess][id] = ch
	}) {
		closed := make(chan struct{})
		close(closed)
		return closed, func() {}
	}
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.do(func(st *storeState) {
				delete(st.watches[sess], id)
				close(ch)
			})
		})
	}
}

// Reset drops the session's copy and its changes, so that it sees the seeded
// list again, and signals its watchers.
func (s *Store) Reset(sess session.ID) {
	s.do(func(st *storeState) {
		delete(st.sessions, sess)
		st.notify(sess)
	})
}

// Close stops the actor and closes every open Watch channel. It may be called
// more than once.
func (s *Store) Close() {
	s.closeOnce.Do(func() { close(s.quit) })
	<-s.done
}
