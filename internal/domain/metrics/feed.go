package metrics

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// subscriberBuffer is the capacity of a subscriber's channel.
const subscriberBuffer = 64

// Feed ticks a set of cards, each at its own rate, and publishes every
// change. One actor goroutine owns all state and drives every card from one
// timer, applying ticks that fall due together in spec order. Every method is
// safe for concurrent use and returns promptly after Close.
type Feed struct {
	reqs      chan func(*feedState)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	final     []Card // the cards at Close; read only after done is closed
}

// feedState is the state owned by the actor goroutine.
type feedState struct {
	cards    []Card
	specs    []Spec
	rngs     []*rand.Rand
	due      []time.Time
	subs     map[int]chan Card
	watches  map[int]chan struct{}
	nextID   int
	timer    *time.Timer
	timerSet bool
}

// NewFeed starts a feed of the cards described by specs. Each card starts at
// the middle of its range. The same seed and specs on a clock that ticks the
// same way give the same sequence of updates.
func NewFeed(clk clock.Clock, seed uint64, specs []Spec) *Feed {
	f := &Feed{
		reqs: make(chan func(*feedState)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &feedState{
		specs:   slices.Clone(specs),
		subs:    map[int]chan Card{},
		watches: map[int]chan struct{}{},
	}
	start := clk.Now()
	for i, sp := range st.specs {
		c := Card{ID: sp.ID, Title: sp.Title, Unit: sp.Unit, Value: (sp.Min + sp.Max) / 2, Updated: start}
		if sp.Spark {
			c.History = []float64{c.Value}
		}
		st.cards = append(st.cards, c)
		st.rngs = append(st.rngs, rand.New(rand.NewPCG(seed, uint64(i))))
		st.due = append(st.due, start.Add(sp.Every))
	}
	go f.run(clk, st)
	return f
}

// run is the actor loop.
func (f *Feed) run(clk clock.Clock, st *feedState) {
	defer close(f.done)
	defer func() {
		if st.timer != nil {
			st.timer.Stop()
		}
		f.final = copyCards(st.cards)
		for _, ch := range st.subs {
			close(ch)
		}
		for _, ch := range st.watches {
			close(ch)
		}
	}()
	arm := func() {
		next, ok := st.nextDue()
		if !ok {
			return
		}
		d := next.Sub(clk.Now())
		if st.timer == nil {
			st.timer = clk.NewTimer(d)
		} else {
			st.timer.Reset(d)
		}
	}
	arm()
	var fire <-chan time.Time
	for {
		if st.timer != nil {
			fire = st.timer.C
		}
		select {
		case <-f.quit:
			return
		case fn := <-f.reqs:
			fn(st)
		case <-fire:
			now := clk.Now()
			for i := range st.specs {
				if !st.due[i].After(now) {
					st.tick(i, now)
					st.due[i] = st.due[i].Add(st.specs[i].Every)
				}
			}
			arm()
		}
	}
}

// nextDue returns the earliest due time across specs.
func (st *feedState) nextDue() (time.Time, bool) {
	var next time.Time
	for i, d := range st.due {
		if st.specs[i].Every <= 0 {
			continue
		}
		if next.IsZero() || d.Before(next) {
			next = d
		}
	}
	return next, !next.IsZero()
}

// tick moves card i one step and publishes it.
func (st *feedState) tick(i int, now time.Time) {
	sp, c := st.specs[i], &st.cards[i]
	v := c.Value + (st.rngs[i].Float64()*2-1)*(sp.Max-sp.Min)*0.1
	v = math.Round(min(max(v, sp.Min), sp.Max)*10) / 10
	c.Value, c.Updated = v, now
	if sp.Spark {
		c.History = append(slices.Clone(c.History), v)
		if len(c.History) > historyLen {
			c.History = c.History[len(c.History)-historyLen:]
		}
	}
	pub := copyCard(*c)
	for _, ch := range st.subs {
		select {
		case ch <- pub:
		default:
		}
	}
	for _, ch := range st.watches {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func copyCard(c Card) Card {
	c.History = slices.Clone(c.History)
	return c
}

func copyCards(cs []Card) []Card {
	out := make([]Card, len(cs))
	for i, c := range cs {
		out[i] = copyCard(c)
	}
	return out
}

// do runs fn on the actor and waits for it. It reports false when the feed
// has been closed, in which case fn may not have run.
func (f *Feed) do(fn func(*feedState)) bool {
	ran := make(chan struct{})
	req := func(st *feedState) { fn(st); close(ran) }
	select {
	case f.reqs <- req:
	case <-f.done:
		return false
	}
	select {
	case <-ran:
		return true
	case <-f.done:
		return false
	}
}

// Cards returns copies of all cards in spec order. After Close it returns the
// cards as they last were.
func (f *Feed) Cards() []Card {
	var out []Card
	if f.do(func(st *feedState) { out = copyCards(st.cards) }) {
		return out
	}
	<-f.done
	return copyCards(f.final)
}

// Snapshot returns [Feed.Cards]. The feed is not per session, so sess is
// ignored.
func (f *Feed) Snapshot(session.ID) any { return f.Cards() }

// Subscribe returns a channel of card updates and a function that ends the
// subscription. A subscriber that falls 64 updates behind misses further
// updates until it catches up. The channel is closed by Close; on a closed
// feed it is returned closed. The function is safe to call more than once and
// after Close.
func (f *Feed) Subscribe() (<-chan Card, func()) {
	var ch chan Card
	var id int
	if !f.do(func(st *feedState) {
		ch = make(chan Card, subscriberBuffer)
		id = st.nextID
		st.nextID++
		st.subs[id] = ch
	}) {
		return closedChan[Card](), func() {}
	}
	return ch, f.releaser(func(st *feedState) { delete(st.subs, id) })
}

// closedChan returns a closed channel, for callers that arrive after Close.
// Only the actor closes a channel it has registered, so no channel has two
// closers.
func closedChan[T any]() chan T {
	ch := make(chan T)
	close(ch)
	return ch
}

// Subscribers returns the number of open subscriptions: 0 after Close.
func (f *Feed) Subscribers() int {
	n := 0
	f.do(func(st *feedState) { n = len(st.subs) })
	return n
}

// Watch returns a channel that receives a value after any card updates, and a
// function that ends the watch. Updates in a burst merge into one pending
// value. The feed is not per session, so sess is ignored. The channel is
// closed by Close; on a closed feed it is returned closed.
func (f *Feed) Watch(session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !f.do(func(st *feedState) {
		ch = make(chan struct{}, 1)
		id = st.nextID
		st.nextID++
		st.watches[id] = ch
	}) {
		return closedChan[struct{}](), func() {}
	}
	return ch, f.releaser(func(st *feedState) { delete(st.watches, id) })
}

// releaser returns an idempotent function that runs fn on the actor, doing
// nothing once the feed is closed.
func (f *Feed) releaser(fn func(*feedState)) func() {
	var once sync.Once
	return func() { once.Do(func() { f.do(fn) }) }
}

// Reset does nothing: the feed keeps no per-session state.
func (f *Feed) Reset(session.ID) {}

// Close stops the feed's timer and actor, and closes every subscriber and
// watch channel. It may be called more than once.
func (f *Feed) Close() {
	f.closeOnce.Do(func() { close(f.quit) })
	<-f.done
}
