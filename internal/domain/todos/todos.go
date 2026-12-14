// Package todos holds each session's todo list for the TodoMVC example. The
// lists are separate: a session sees and changes only its own. One actor
// goroutine owns all state.
package todos

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	// MaxTitle is the longest a todo's title may be, in code points.
	MaxTitle = 200
	// MaxTodos is the most todos one session holds.
	MaxTodos = 500
)

var (
	// ErrEmpty is returned for a title that is empty once normalized.
	ErrEmpty = errors.New("todos: title is empty")
	// ErrFull is returned for an add to a session holding [MaxTodos].
	ErrFull = errors.New("todos: list is full")
	// ErrNotFound is returned for an id that is not in the session's list.
	ErrNotFound = errors.New("todos: no such todo")
	// ErrClosed is returned by a store that has been closed.
	ErrClosed = errors.New("todos: closed")
)

// Todo is one entry of a session's list.
type Todo struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Completed bool   `json:"completed"`
}

// NormalizeTitle removes control characters (line breaks and the C1 range
// included) from s, trims spaces from both ends and cuts the result to
// [MaxTitle] code points.
func NormalizeTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxTitle {
		s = strings.TrimSpace(string(r[:MaxTitle]))
	}
	return s
}

// Store keeps one todo list per session. One actor goroutine owns all state.
// Every method is safe for concurrent use and returns promptly after Close.
type Store struct {
	reqs      chan func(*state)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	final     map[session.ID][]Todo // the lists at Close; read only after done is closed
}

// list is one session's todos, in the order they were added.
type list struct {
	todos  []Todo
	nextID int // never falls, so an id is never reused
}

// state is owned by the actor goroutine.
type state struct {
	lists   map[session.ID]*list
	subs    map[session.ID]map[int]chan struct{}
	watches map[session.ID]map[int]chan struct{}
	nextSub int
}

// New starts a store with no sessions.
func New() *Store {
	s := &Store{
		reqs: make(chan func(*state)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &state{
		lists:   map[session.ID]*list{},
		subs:    map[session.ID]map[int]chan struct{}{},
		watches: map[session.ID]map[int]chan struct{}{},
	}
	go s.run(st)
	return s
}

// of returns sess's list, creating it empty on first use.
func (st *state) of(sess session.ID) *list {
	l := st.lists[sess]
	if l == nil {
		l = &list{nextID: 1}
		st.lists[sess] = l
	}
	return l
}

// notify sends a pending notice to every subscriber and watcher of sess; a
// notice already pending stands for this one.
func (st *state) notify(sess session.ID) {
	for _, m := range []map[int]chan struct{}{st.subs[sess], st.watches[sess]} {
		for _, ch := range m {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

// run is the actor loop.
func (s *Store) run(st *state) {
	defer close(s.done)
	defer func() {
		s.final = make(map[session.ID][]Todo, len(st.lists))
		for sess, l := range st.lists {
			s.final[sess] = slices.Clone(l.todos)
		}
		for _, ms := range []map[session.ID]map[int]chan struct{}{st.subs, st.watches} {
			for _, m := range ms {
				for _, ch := range m {
					close(ch)
				}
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

// do runs fn on the actor and waits for it. It reports false when the store
// has been closed, in which case fn may not have run.
func (s *Store) do(fn func(*state)) bool {
	ran := make(chan struct{})
	req := func(st *state) { fn(st); close(ran) }
	select {
	case s.reqs <- req:
	case <-s.done:
		return false
	}
	select {
	case <-ran:
		return true
	case <-s.done:
		return false
	}
}

// act runs fn on the actor for sess's list and returns its error, or
// [ErrClosed] after Close. fn reports whether it changed the list, which
// notifies the session's subscribers and watchers.
func (s *Store) act(sess session.ID, fn func(l *list) (changed bool, err error)) error {
	var err error
	if !s.do(func(st *state) {
		var changed bool
		if changed, err = fn(st.of(sess)); changed {
			st.notify(sess)
		}
	}) {
		return ErrClosed
	}
	return err
}

func (l *list) index(id int) int {
	return slices.IndexFunc(l.todos, func(t Todo) bool { return t.ID == id })
}

// List returns a copy of sess's todos in the order they were added. A
// session with none yet has an empty, non-nil list.
func (s *Store) List(sess session.ID) ([]Todo, error) {
	var out []Todo
	if !s.do(func(st *state) { out = slices.Clone(st.of(sess).todos) }) {
		return nil, ErrClosed
	}
	if out == nil {
		out = []Todo{}
	}
	return out, nil
}

// Add appends a todo with the normalized title, not completed. It returns
// [ErrEmpty] for an empty title and [ErrFull] when the session holds
// [MaxTodos]; nothing is added then. Ids rise and are never reused.
func (s *Store) Add(sess session.ID, title string) (Todo, error) {
	var td Todo
	err := s.act(sess, func(l *list) (bool, error) {
		title := NormalizeTitle(title)
		switch {
		case title == "":
			return false, ErrEmpty
		case len(l.todos) >= MaxTodos:
			return false, ErrFull
		}
		td = Todo{ID: l.nextID, Title: title}
		l.nextID++
		l.todos = append(l.todos, td)
		return true, nil
	})
	return td, err
}

// SetCompleted sets todo id to completed. Setting the state it already has
// changes nothing and notifies nobody. It returns [ErrNotFound] for an id not
// in the session's list.
func (s *Store) SetCompleted(sess session.ID, id int, completed bool) error {
	return s.act(sess, func(l *list) (bool, error) {
		i := l.index(id)
		if i < 0 {
			return false, ErrNotFound
		}
		changed := l.todos[i].Completed != completed
		l.todos[i].Completed = completed
		return changed, nil
	})
}

// SetAllCompleted sets every todo of the session to completed. Nobody is
// notified when none changes.
func (s *Store) SetAllCompleted(sess session.ID, completed bool) error {
	return s.act(sess, func(l *list) (bool, error) {
		changed := false
		for i := range l.todos {
			if l.todos[i].Completed != completed {
				l.todos[i].Completed = completed
				changed = true
			}
		}
		return changed, nil
	})
}

// Rename gives todo id the normalized title. A title that is empty once
// normalized deletes the todo, and deleted is then true. It returns
// [ErrNotFound] for an id not in the session's list, whatever the title.
func (s *Store) Rename(sess session.ID, id int, title string) (deleted bool, err error) {
	err = s.act(sess, func(l *list) (bool, error) {
		i := l.index(id)
		if i < 0 {
			return false, ErrNotFound
		}
		title := NormalizeTitle(title)
		if title == "" {
			l.todos = slices.Delete(l.todos, i, i+1)
			deleted = true
			return true, nil
		}
		changed := l.todos[i].Title != title
		l.todos[i].Title = title
		return changed, nil
	})
	return deleted, err
}

// Delete removes todo id, whose id stays retired. It returns [ErrNotFound]
// for an id not in the session's list.
func (s *Store) Delete(sess session.ID, id int) error {
	return s.act(sess, func(l *list) (bool, error) {
		i := l.index(id)
		if i < 0 {
			return false, ErrNotFound
		}
		l.todos = slices.Delete(l.todos, i, i+1)
		return true, nil
	})
}

// ClearCompleted removes the session's completed todos, keeping the order of
// the rest. Nobody is notified when none was completed.
func (s *Store) ClearCompleted(sess session.ID) error {
	return s.act(sess, func(l *list) (bool, error) {
		n := len(l.todos)
		l.todos = slices.DeleteFunc(l.todos, func(t Todo) bool { return t.Completed })
		return len(l.todos) != n, nil
	})
}

// subscribe registers a channel of capacity 1 for sess in the map pick selects, and returns it
// with an idempotent function that unregisters it. On a closed store it
// reports false.
func (s *Store) subscribe(sess session.ID, pick func(*state) map[session.ID]map[int]chan struct{}) (<-chan struct{}, func(), bool) {
	var ch chan struct{}
	var id int
	if !s.do(func(st *state) {
		ch = make(chan struct{}, 1)
		id = st.nextSub
		st.nextSub++
		m := pick(st)
		if m[sess] == nil {
			m[sess] = map[int]chan struct{}{}
		}
		m[sess][id] = ch
	}) {
		return nil, nil, false
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			s.do(func(st *state) { delete(pick(st)[sess], id) })
		})
	}
	return ch, stop, true
}

// Updates returns a channel of capacity 1 that receives a notice after
// sess's todos change, and a function that ends the subscription. Notices
// merge: one pending notice stands for any number of changes, and a reader
// that never reads blocks no writer. There is no notice on subscribing. The
// function is safe to call more than once and after Close; Close closes the
// channel. A closed store returns [ErrClosed].
func (s *Store) Updates(sess session.ID) (<-chan struct{}, func(), error) {
	ch, stop, ok := s.subscribe(sess, func(st *state) map[session.ID]map[int]chan struct{} { return st.subs })
	if !ok {
		return nil, nil, ErrClosed
	}
	return ch, stop, nil
}

// Snapshot returns sess's todos as the state panel shows them. After Close it
// returns the state at Close.
func (s *Store) Snapshot(sess session.ID) any {
	l, err := s.List(sess)
	if err != nil {
		<-s.done
		l = s.final[sess]
		if l == nil {
			l = []Todo{}
		}
	}
	return struct {
		Todos []Todo `json:"todos"`
	}{l}
}

// Watch returns a channel that receives a value after sess's todos change,
// and a function that ends the watch. Notices merge. Close closes the
// channel; on a closed store it is returned closed. The function does
// nothing after Close.
func (s *Store) Watch(sess session.ID) (<-chan struct{}, func()) {
	ch, stop, ok := s.subscribe(sess, func(st *state) map[session.ID]map[int]chan struct{} { return st.watches })
	if !ok {
		ch := make(chan struct{})
		close(ch)
		return ch, func() {}
	}
	return ch, stop
}

// Reset empties sess's list and notifies its subscribers and watchers. Ids
// already used stay retired, so a stale request cannot reach a new todo.
func (s *Store) Reset(sess session.ID) {
	s.act(sess, func(l *list) (bool, error) {
		l.todos = nil
		return true, nil
	})
}

// Close stops the actor and closes every Updates and Watch channel. It may be
// called more than once.
func (s *Store) Close() {
	s.closeOnce.Do(func() { close(s.quit) })
	<-s.done
}
