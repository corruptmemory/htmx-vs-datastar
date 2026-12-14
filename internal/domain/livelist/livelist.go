// Package livelist is the list shared by every session of the live-list
// example: a short list of items that anyone can add to, tick off and delete,
// with a count of the open subscriptions. One actor goroutine owns the state.
package livelist

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	// MaxItems is the most items the list holds.
	MaxItems = 50
	// MaxText is the longest an item's text may be, in code points.
	MaxText = 80
	// DefaultUser is the user name given for anything that is not a name.
	DefaultUser = "Ada"
)

var (
	// ErrEmpty is returned for text that is empty once normalized.
	ErrEmpty = errors.New("livelist: text is empty")
	// ErrFull is returned for an add to a list of [MaxItems] items.
	ErrFull = errors.New("livelist: list is full")
	// ErrNotFound is returned for an id that is not on the list.
	ErrNotFound = errors.New("livelist: no such item")
	// ErrClosed is returned by a list that has been closed.
	ErrClosed = errors.New("livelist: closed")
)

// Item is one entry of the list.
type Item struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
	By   string `json:"by"` // the user who added it
}

// View is the list as a page shows it.
type View struct {
	Items     []Item
	Connected int // open subscriptions
}

// startItems are the items of a new or reset list, added by [DefaultUser].
var startItems = []string{"Book the meeting room", "Order printer paper", "Water the plants"}

// NormalizeText removes control characters from s, trims spaces from both
// ends and cuts the result to [MaxText] code points.
func NormalizeText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxText {
		s = strings.TrimSpace(string(r[:MaxText]))
	}
	return s
}

// UserName returns s when it is 1 to 12 ASCII letters, and [DefaultUser]
// otherwise.
func UserName(s string) string {
	if s == "" || len(s) > 12 {
		return DefaultUser
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return DefaultUser
		}
	}
	return s
}

// List is the shared list. One actor goroutine owns all state. Every method
// is safe for concurrent use and returns promptly after Close.
type List struct {
	reqs      chan func(*state)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	final     View // the list at Close; read only after done is closed
}

// state is owned by the actor goroutine.
type state struct {
	items   []Item
	nextID  int
	subs    map[int]chan struct{}
	watches map[int]chan struct{}
	nextSub int
}

// New starts a list holding the three starting items, added by [DefaultUser].
func New() *List {
	l := &List{
		reqs: make(chan func(*state)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &state{subs: map[int]chan struct{}{}, watches: map[int]chan struct{}{}}
	st.restart()
	go l.run(st)
	return l
}

// restart puts the starting items back, with ids 1 to 3. The next id never
// falls, so no item added later takes an id an earlier one had, and a stale
// request cannot reach a different item.
func (st *state) restart() {
	st.items = nil
	for i, text := range startItems {
		st.items = append(st.items, Item{ID: i + 1, Text: text, By: DefaultUser})
	}
	st.nextID = max(st.nextID, len(startItems)+1)
}

func (st *state) view() View {
	return View{Items: slices.Clone(st.items), Connected: len(st.subs)}
}

// notify sends a pending notice to every subscriber and watcher; a notice
// already pending stands for this one.
func (st *state) notify() {
	for _, m := range []map[int]chan struct{}{st.subs, st.watches} {
		for _, ch := range m {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

// run is the actor loop.
func (l *List) run(st *state) {
	defer close(l.done)
	defer func() {
		l.final = st.view()
		l.final.Connected = 0
		for _, ch := range st.subs {
			close(ch)
		}
		for _, ch := range st.watches {
			close(ch)
		}
	}()
	for {
		select {
		case <-l.quit:
			return
		case fn := <-l.reqs:
			fn(st)
		}
	}
}

// do runs fn on the actor and waits for it. It reports false when the list
// has been closed, in which case fn may not have run.
func (l *List) do(fn func(*state)) bool {
	ran := make(chan struct{})
	req := func(st *state) { fn(st); close(ran) }
	select {
	case l.reqs <- req:
	case <-l.done:
		return false
	}
	select {
	case <-ran:
		return true
	case <-l.done:
		return false
	}
}

// View returns a copy of the items in the order they were added, and the
// number of open subscriptions.
func (l *List) View() (View, error) {
	var v View
	if !l.do(func(st *state) { v = st.view() }) {
		return View{}, ErrClosed
	}
	return v, nil
}

// Add appends an item with the normalized text, added by the user named by,
// which [UserName] makes safe. It returns [ErrEmpty] for empty text and
// [ErrFull] when the list holds [MaxItems]; nothing is added then.
func (l *List) Add(text, by string) (Item, error) {
	var item Item
	var err error
	if !l.do(func(st *state) {
		text = NormalizeText(text)
		switch {
		case text == "":
			err = ErrEmpty
		case len(st.items) >= MaxItems:
			err = ErrFull
		default:
			item = Item{ID: st.nextID, Text: text, By: UserName(by)}
			st.nextID++
			st.items = append(st.items, item)
			st.notify()
		}
	}) {
		return Item{}, ErrClosed
	}
	return item, err
}

// SetDone sets item id to done. Setting the state it already has changes
// nothing and notifies nobody. It returns [ErrNotFound] for an unknown id.
func (l *List) SetDone(id int, done bool) error {
	var err error
	if !l.do(func(st *state) {
		i := slices.IndexFunc(st.items, func(it Item) bool { return it.ID == id })
		switch {
		case i < 0:
			err = ErrNotFound
		case st.items[i].Done != done:
			st.items[i].Done = done
			st.notify()
		}
	}) {
		return ErrClosed
	}
	return err
}

// Delete removes item id, which keeps its id retired. It returns
// [ErrNotFound] for an unknown id.
func (l *List) Delete(id int) error {
	var err error
	if !l.do(func(st *state) {
		i := slices.IndexFunc(st.items, func(it Item) bool { return it.ID == id })
		if i < 0 {
			err = ErrNotFound
			return
		}
		st.items = slices.Delete(st.items, i, i+1)
		st.notify()
	}) {
		return ErrClosed
	}
	return err
}

// Subscribe opens a connection and returns a channel of capacity 1 that
// receives a notice after any change to the items or to the number of
// connections, the subscriber's own joining included. Notices merge. The
// connection counts until the returned function is called, which is safe to
// call more than once and after Close. Close closes the channel. A closed
// list returns [ErrClosed].
func (l *List) Subscribe() (<-chan struct{}, func(), error) {
	var ch chan struct{}
	var id int
	if !l.do(func(st *state) {
		ch = make(chan struct{}, 1)
		id = st.nextSub
		st.nextSub++
		st.subs[id] = ch
		st.notify()
	}) {
		return nil, nil, ErrClosed
	}
	return ch, l.releaser(func(st *state) {
		delete(st.subs, id)
		st.notify()
	}), nil
}

// Snapshot returns the same state for every session: the items, the number
// of connections, and a line saying the list is shared by every session.
func (l *List) Snapshot(session.ID) any {
	v, err := l.View()
	if err != nil {
		<-l.done
		v = l.final
	}
	return struct {
		Items     []Item `json:"items"`
		Connected int    `json:"connected"`
		Scope     string `json:"scope"`
	}{v.Items, v.Connected, "This list is shared by every session."}
}

// Watch returns a channel that receives a value after the list changes, and
// a function that ends the watch. Notices merge. A watch is not a
// connection: it does not count in [View.Connected]. Close closes the
// channel; on a closed list it is returned closed. The function does nothing
// after Close.
func (l *List) Watch(session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !l.do(func(st *state) {
		ch = make(chan struct{}, 1)
		id = st.nextSub
		st.nextSub++
		st.watches[id] = ch
	}) {
		ch = make(chan struct{})
		close(ch)
		return ch, func() {}
	}
	return ch, l.releaser(func(st *state) { delete(st.watches, id) })
}

// releaser returns an idempotent function that runs fn on the actor, doing
// nothing once the list is closed.
func (l *List) releaser(fn func(*state)) func() {
	var once sync.Once
	return func() { once.Do(func() { l.do(fn) }) }
}

// Reset restores the three starting items for everyone, whichever session
// asks, and notifies every subscriber and watcher.
func (l *List) Reset(session.ID) {
	l.do(func(st *state) {
		st.restart()
		st.notify()
	})
}

// Close stops the actor and closes every subscriber and watch channel. It
// may be called more than once.
func (l *List) Close() {
	l.closeOnce.Do(func() { close(l.quit) })
	<-l.done
}
