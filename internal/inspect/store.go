package inspect

import (
	"cmp"
	"log"
	"slices"
	"sync"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// SubscriberBuffer is the number of entries a subscriber's channel holds: 5 s
// of entries at 180 a second, three panes each recording 60 events a second.
// A subscriber that falls this far behind is dropped.
const SubscriberBuffer = 5 * 180

// Store keeps the newest entries of each session and pane, and publishes
// every new entry to the subscribers of its session and example. Its state
// belongs to one goroutine; every method is safe to call from any goroutine.
type Store struct {
	perPane int
	cmds    chan command
	quit    chan struct{} // closed by Close
	wg      sync.WaitGroup
}

// exampleKey names one example as one session sees it.
type exampleKey struct {
	sess    session.ID
	example string
}

// subscriber is one Subscribe call's channel and the example it follows.
type subscriber struct {
	key exampleKey
	ch  chan Entry
}

// subscription is the store's answer to a Subscribe command.
type subscription struct {
	id uint64
	ch chan Entry
}

type cmdTag int

const (
	cmdAdd cmdTag = iota
	cmdRecent
	cmdSubscribe
	cmdUnsubscribe
	cmdClear
)

// command is one request to the store's goroutine. Each field is used by
// the commands named beside it.
type command struct {
	tag    cmdTag
	entry  Entry             // cmdAdd
	key    exampleKey        // cmdRecent, cmdSubscribe, cmdClear
	id     uint64            // cmdUnsubscribe
	recent chan []Entry      // cmdRecent
	sub    chan subscription // cmdSubscribe
}

// NewStore starts a store that keeps the newest perPane entries of each
// session, example and column. It panics when perPane is less than 1. Call
// Close to stop it.
func NewStore(perPane int) *Store {
	if perPane < 1 {
		panic("inspect: NewStore needs perPane of at least 1")
	}
	s := &Store{
		perPane: perPane,
		cmds:    make(chan command),
		quit:    make(chan struct{}),
	}
	s.wg.Add(1)
	go s.run()
	return s
}

// run owns the store's state. It exits as soon as Close is called,
// abandoning any command not yet taken, and closes every subscriber channel
// on the way out.
func (s *Store) run() {
	defer s.wg.Done()
	var (
		seq     uint64
		nextSub uint64
		// history holds each example's entries per column, oldest first.
		history = map[exampleKey]map[string][]Entry{}
		subs    = map[uint64]subscriber{}
	)

	add := func(e Entry) {
		seq++
		e.Seq = seq
		key := exampleKey{e.Session, e.Pane.Example}
		columns := history[key]
		if columns == nil {
			columns = map[string][]Entry{}
			history[key] = columns
		}
		kept := columns[e.Pane.Column]
		if len(kept) == s.perPane {
			kept = kept[1:]
		}
		columns[e.Pane.Column] = append(kept, e)
		for id, sub := range subs {
			if sub.key != key {
				continue
			}
			select {
			case sub.ch <- e:
			default: // full: the subscriber has fallen too far behind
				close(sub.ch)
				delete(subs, id)
			}
		}
	}

	recent := func(key exampleKey) []Entry {
		var out []Entry
		for _, kept := range history[key] {
			out = append(out, kept...)
		}
		slices.SortFunc(out, func(a, b Entry) int { return cmp.Compare(a.Seq, b.Seq) })
		return out
	}

	subscribe := func(key exampleKey) subscription {
		nextSub++
		ch := make(chan Entry, SubscriberBuffer)
		subs[nextSub] = subscriber{key: key, ch: ch}
		return subscription{id: nextSub, ch: ch}
	}

	unsubscribe := func(id uint64) {
		if sub, ok := subs[id]; ok {
			close(sub.ch)
			delete(subs, id)
		}
	}

	defer func() {
		for _, sub := range subs {
			close(sub.ch)
		}
	}()
	for {
		select {
		case <-s.quit:
			return
		case c := <-s.cmds:
			switch c.tag {
			case cmdAdd:
				add(c.entry)
			case cmdRecent:
				c.recent <- recent(c.key)
			case cmdSubscribe:
				c.sub <- subscribe(c.key)
			case cmdUnsubscribe:
				unsubscribe(c.id)
			case cmdClear:
				delete(history, c.key)
			}
		}
	}
}

// send hands c to the store's goroutine. It reports false, without
// blocking, once the store is closed.
func (s *Store) send(c command) bool {
	select {
	case s.cmds <- c:
		return true
	case <-s.quit:
		return false
	}
}

// Add assigns e the next Seq, keeps it in the history of its session and
// pane (dropping the oldest entry there when full) and publishes it to the
// subscribers of its session and example. It never waits on a subscriber: one
// whose channel is full is dropped, and its channel closed. After Close, Add
// does nothing.
func (s *Store) Add(e Entry) {
	s.send(command{tag: cmdAdd, entry: e})
}

// Recent returns the kept entries of every column of example for sess,
// merged in Seq order. It returns nil after Close.
func (s *Store) Recent(sess session.ID, example string) []Entry {
	reply := make(chan []Entry, 1)
	if !s.send(command{tag: cmdRecent, key: exampleKey{sess, example}, recent: reply}) {
		return nil
	}
	return <-reply
}

// Subscribe returns a channel that receives every entry added from now on
// for any column of example in sess, and a function that ends the
// subscription and closes the channel. The function may be called more than
// once. The channel holds [SubscriberBuffer] entries; a subscriber that lets
// it fill is dropped and its channel closed. Close closes it too, and after
// Close Subscribe returns a closed channel.
//
// To replay the history and then follow it without a gap, subscribe first,
// then call Recent, and skip received entries whose Seq is not above the
// last one replayed.
func (s *Store) Subscribe(sess session.ID, example string) (<-chan Entry, func()) {
	reply := make(chan subscription, 1)
	if !s.send(command{tag: cmdSubscribe, key: exampleKey{sess, example}, sub: reply}) {
		ch := make(chan Entry)
		close(ch)
		return ch, func() {}
	}
	sub := <-reply
	return sub.ch, func() { s.unsubscribe(sub.id) }
}

// unsubscribe ends subscription id and closes its channel, if the store
// still has it.
func (s *Store) unsubscribe(id uint64) {
	s.send(command{tag: cmdUnsubscribe, id: id})
}

// Clear drops the kept entries of every column of example for sess.
// Subscriptions are unaffected.
func (s *Store) Clear(sess session.ID, example string) {
	s.send(command{tag: cmdClear, key: exampleKey{sess, example}})
}

// Close stops the store and waits until it has stopped. Every subscriber
// channel is closed, and later calls to the store's methods do nothing.
// Closing a store twice is a mistake; the second Close logs it and returns.
func (s *Store) Close() {
	s.stop()
	s.wg.Wait()
}

// stop tells the store's goroutine to exit.
func (s *Store) stop() {
	defer func() {
		if r := recover(); r != nil { // close of a closed channel
			log.Printf("inspect: Store closed twice: %v", r)
		}
	}()
	close(s.quit)
}
