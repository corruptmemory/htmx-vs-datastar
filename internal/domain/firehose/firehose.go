// Package firehose is the table of the fire-hose example: for each session,
// a table of numbers that, while running, a ticker updates at a chosen rate.
// A subscriber that reads more slowly than the table changes gets the newest
// table and passes over the ones in between, so it never falls behind. One
// actor goroutine owns the state.
package firehose

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Rows and Cols are the size of a [Table].
const Rows, Cols = 50, 10

const (
	// Changes is the number of cells each update changes.
	Changes = 50
	// MaxValue is the largest value a cell holds; the smallest is 0.
	MaxValue = 9999
	// DefaultRate is the rate, in updates a second, of a new or reset
	// session.
	DefaultRate = 10
)

// Rates are the rates, in updates a second, that [Hose.SetRate] accepts.
var Rates = []int{1, 5, 10, 20, 30, 60}

var (
	// ErrRate is returned for a rate that is not one of [Rates].
	ErrRate = errors.New("firehose: rate is not one of the choices")
	// ErrClosed is returned by a hose that has been closed, and by
	// [Sub.Next] on a closed Sub.
	ErrClosed = errors.New("firehose: closed")
)

// Table is a session's table of numbers as one update left it.
type Table struct {
	// Update is the number of updates made since the session was made or
	// last reset: 0 for the start table.
	Update int
	// Cells holds the values, each from 0 to [MaxValue], by row and column.
	Cells [Rows][Cols]int
}

// Status is the state of a session's hose.
type Status struct {
	// Rate is the rate, in updates a second.
	Rate int
	// Running reports whether the session has been started and not
	// stopped. A running session makes updates only while it has at least
	// one [Sub]; it waits, still running, while it has none.
	Running bool
	// Update is the number of the current table: see [Table.Update].
	Update int
	// Made counts the updates made since the session was made or last
	// reset.
	Made int
	// Sent counts the tables [Sub.Next] has returned, summed over the
	// session's subscribers.
	Sent int
	// Skipped counts the updates that a subscriber's [Sub.Next] passed over
	// because a newer one existed, summed over the session's subscribers.
	// With one subscriber, open since the start table and having taken the
	// newest table, Made is Sent plus Skipped.
	Skipped int
}

// Hose holds a table for each session and updates the tables of running
// sessions on the clock's tickers. A session's ticker runs only while the
// session is running and has at least one [Sub]; the update number waits
// meanwhile. A session is made, stopped at [DefaultRate] with the start
// table, the first time any method names it. Every session's start table,
// and its sequence of updates, comes from the hose's seed alone.
//
// One actor goroutine owns all state. Every method is safe for concurrent
// use and returns promptly after Close.
type Hose struct {
	seed       uint64
	reqs       chan func(*state)
	quit       chan struct{}
	done       chan struct{}
	forwarders sync.WaitGroup // the goroutines that hand ticks to the actor
	closeOnce  sync.Once
	final      map[session.ID]snapshot // each session's state at Close; read only after done is closed
}

// state is owned by the actor goroutine.
type state struct {
	clk        clock.Clock
	seed       uint64
	reqs       chan func(*state)
	forwarders *sync.WaitGroup
	sessions   map[session.ID]*hoseSession
	nextID     int // the id of the next Sub or watch
}

// hoseSession is one session's hose.
type hoseSession struct {
	rate    int
	running bool
	table   Table
	// seq numbers the current table: one more for each update. Reset leaves
	// it alone, so a Sub's mark never matches a table made before a Reset.
	seq                 int
	made, sent, skipped int
	rng                 *rand.Rand
	subs                map[int]*mark
	watches             map[int]chan struct{}
	tick                *ticking // nil while the ticker is stopped
}

// mark is what the actor keeps of a Sub.
type mark struct {
	// last is the seq of the newest table the Sub may not be given: the one
	// its Next last returned, or the one current when it subscribed or at
	// the last Reset.
	last int
	wake chan struct{} // one slot; signalled after each update
}

// ticking is a session's running ticker and the goroutine that hands its
// ticks to the actor.
type ticking struct {
	ticker *time.Ticker
	stop   chan struct{} // closed to end the goroutine
}

// New starts a hose whose sessions take their tables from seed and their
// tickers from clk.
func New(clk clock.Clock, seed uint64) *Hose {
	h := &Hose{
		seed: seed,
		reqs: make(chan func(*state)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &state{
		clk:        clk,
		seed:       seed,
		reqs:       h.reqs,
		forwarders: &h.forwarders,
		sessions:   map[session.ID]*hoseSession{},
	}
	go h.run(st)
	return h
}

// run is the actor loop.
func (h *Hose) run(st *state) {
	defer close(h.done)
	defer func() {
		h.final = map[session.ID]snapshot{}
		for sess, hs := range st.sessions {
			hs.stopTicker()
			for _, ch := range hs.watches {
				close(ch)
			}
			h.final[sess] = hs.snapshot()
		}
	}()
	for {
		select {
		case <-h.quit:
			return
		case fn := <-h.reqs:
			fn(st)
		}
	}
}

// do runs fn on the actor and waits for it. It reports false only when fn
// never ran: once the actor has taken fn it runs it to the end.
func (h *Hose) do(fn func(*state)) bool {
	ran := make(chan struct{})
	req := func(st *state) { fn(st); close(ran) }
	select {
	case h.reqs <- req:
	case <-h.done:
		return false
	}
	<-ran
	return true
}

// newSession returns a session stopped at DefaultRate with the start table
// drawn from seed.
func newSession(seed uint64) *hoseSession {
	hs := &hoseSession{subs: map[int]*mark{}, watches: map[int]chan struct{}{}}
	hs.restart(seed)
	return hs
}

// restart returns hs to its start: stopped, at DefaultRate, with the start
// table, the start of its sequence of updates and no counts. It leaves seq,
// the Subs and the watches alone.
func (hs *hoseSession) restart(seed uint64) {
	hs.stopTicker()
	hs.rate = DefaultRate
	hs.running = false
	hs.made, hs.sent, hs.skipped = 0, 0, 0
	hs.rng = rand.New(rand.NewPCG(seed, 0))
	hs.table = Table{}
	for r := range Rows {
		for c := range Cols {
			hs.table.Cells[r][c] = hs.rng.IntN(MaxValue + 1)
		}
	}
}

// session returns the session sess, making it if it is new.
func (st *state) session(sess session.ID) *hoseSession {
	hs, ok := st.sessions[sess]
	if !ok {
		hs = newSession(st.seed)
		st.sessions[sess] = hs
	}
	return hs
}

// arm starts the session's ticker when it is running and has a Sub, and
// stops it otherwise.
func (st *state) arm(sess session.ID, hs *hoseSession) {
	want := hs.running && len(hs.subs) > 0
	switch {
	case want && hs.tick == nil:
		st.startTicker(sess, hs)
	case !want && hs.tick != nil:
		hs.stopTicker()
	}
}

// startTicker starts a ticker at the session's rate, and a goroutine that
// hands each of its ticks to the actor. A tick that reaches the actor after
// its ticker was stopped or replaced makes nothing.
func (st *state) startTicker(sess session.ID, hs *hoseSession) {
	tk := &ticking{ticker: st.clk.NewTicker(time.Second / time.Duration(hs.rate)), stop: make(chan struct{})}
	hs.tick = tk
	tick := func(st *state) {
		if cur, ok := st.sessions[sess]; ok && cur.tick == tk {
			cur.update()
		}
	}
	reqs := st.reqs
	st.forwarders.Go(func() {
		for {
			select {
			case <-tk.stop:
				return
			case <-tk.ticker.C:
			}
			select {
			case reqs <- tick:
			case <-tk.stop:
				return
			}
		}
	})
}

// stopTicker stops the session's ticker, if it runs, and its goroutine.
func (hs *hoseSession) stopTicker() {
	if hs.tick == nil {
		return
	}
	hs.tick.ticker.Stop()
	close(hs.tick.stop)
	hs.tick = nil
}

// update makes the next table: Changes distinct cells, chosen from the
// session's sequence, each given a value different from its old one. It
// wakes the Subs and notifies the watchers.
func (hs *hoseSession) update() {
	hs.seq++
	hs.made++
	hs.table.Update++
	for _, i := range hs.rng.Perm(Rows * Cols)[:Changes] {
		cell := &hs.table.Cells[i/Cols][i%Cols]
		v := hs.rng.IntN(MaxValue) // one of the MaxValue values that are not *cell
		if v >= *cell {
			v++
		}
		*cell = v
	}
	for _, m := range hs.subs {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
	hs.notify()
}

// notify sends a pending notice to each of the session's watchers; a notice
// already pending stands for this one.
func (hs *hoseSession) notify() {
	for _, ch := range hs.watches {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Start starts the session's updates. The first comes one period after
// Start, or, while the session has no [Sub], one period after its first Sub
// opens. Starting a running session changes nothing. It returns [ErrClosed]
// after Close.
func (h *Hose) Start(sess session.ID) error {
	if !h.do(func(st *state) {
		hs := st.session(sess)
		if hs.running {
			return
		}
		hs.running = true
		st.arm(sess, hs)
		hs.notify()
	}) {
		return ErrClosed
	}
	return nil
}

// Stop stops the session's updates. The update number waits until the next
// Start. Stopping a stopped session changes nothing. It returns [ErrClosed]
// after Close.
func (h *Hose) Stop(sess session.ID) error {
	if !h.do(func(st *state) {
		hs := st.session(sess)
		if !hs.running {
			return
		}
		hs.running = false
		st.arm(sess, hs)
		hs.notify()
	}) {
		return ErrClosed
	}
	return nil
}

// SetRate sets the session's rate, in updates a second. A change while the
// ticker runs restarts it, so the next update comes one new period after the
// change. Setting the rate the session has changes nothing. It returns an
// error wrapping [ErrRate] when rate is not one of [Rates], leaving the rate
// as it was, and otherwise [ErrClosed] after Close.
func (h *Hose) SetRate(sess session.ID, rate int) error {
	if !slices.Contains(Rates, rate) {
		return fmt.Errorf("%w: %d", ErrRate, rate)
	}
	if !h.do(func(st *state) {
		hs := st.session(sess)
		if hs.rate == rate {
			return
		}
		hs.rate = rate
		if hs.tick != nil {
			hs.stopTicker()
			st.startTicker(sess, hs)
		}
		hs.notify()
	}) {
		return ErrClosed
	}
	return nil
}

// Status returns the session's status and a copy of its current table. It
// returns [ErrClosed] after Close.
func (h *Hose) Status(sess session.ID) (Status, Table, error) {
	var s Status
	var t Table
	if !h.do(func(st *state) {
		hs := st.session(sess)
		s, t = hs.status(), hs.table
	}) {
		return Status{}, Table{}, ErrClosed
	}
	return s, t, nil
}

func (hs *hoseSession) status() Status {
	return Status{
		Rate:    hs.rate,
		Running: hs.running,
		Update:  hs.table.Update,
		Made:    hs.made,
		Sent:    hs.sent,
		Skipped: hs.skipped,
	}
}

// Sub is one subscriber to a session's updates, such as one open stream. Its
// Next is called by one goroutine at a time; Close may be called from any.
type Sub struct {
	h         *Hose
	sess      session.ID
	id        int
	wake      chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

// Subscribe opens a [Sub] to the session's updates, starting at the table
// current now: its first Next waits for a newer one. While the session has a
// Sub open and is running, its ticker runs. It returns [ErrClosed] after
// Close.
func (h *Hose) Subscribe(sess session.ID) (*Sub, error) {
	s := &Sub{h: h, sess: sess, wake: make(chan struct{}, 1), closed: make(chan struct{})}
	if !h.do(func(st *state) {
		hs := st.session(sess)
		s.id = st.nextID
		st.nextID++
		hs.subs[s.id] = &mark{last: hs.seq, wake: s.wake}
		st.arm(sess, hs)
	}) {
		return nil, ErrClosed
	}
	return s, nil
}

// Next returns the newest table newer than the last one it returned, or than
// the one current when s subscribed, waiting for an update when there is
// none. The updates it passes over count as skipped. A Reset makes no table
// that Next returns: the next is the first update after it. Next returns
// ctx.Err() once ctx ends, and [ErrClosed] once s or the hose is closed.
func (s *Sub) Next(ctx context.Context) (Table, error) {
	for {
		select {
		case <-s.closed:
			return Table{}, ErrClosed
		default:
		}
		if err := ctx.Err(); err != nil {
			return Table{}, err
		}
		var t Table
		var found, open bool
		if !s.h.do(func(st *state) { t, found, open = st.take(s.sess, s.id) }) || !open {
			return Table{}, ErrClosed
		}
		if found {
			return t, nil
		}
		select {
		case <-s.wake:
		case <-ctx.Done():
			return Table{}, ctx.Err()
		case <-s.closed:
			return Table{}, ErrClosed
		case <-s.h.done:
			return Table{}, ErrClosed
		}
	}
}

// take gives Sub id of sess the current table, if it is newer than the Sub's
// mark, counting it as sent and the updates passed over as skipped. open is
// false when the Sub is closed.
func (st *state) take(sess session.ID, id int) (t Table, found, open bool) {
	hs := st.session(sess)
	m, ok := hs.subs[id]
	if !ok {
		return Table{}, false, false
	}
	if hs.seq <= m.last {
		return Table{}, false, true
	}
	hs.sent++
	hs.skipped += hs.seq - m.last - 1
	m.last = hs.seq
	hs.notify()
	return hs.table, true, true
}

// Close ends s: a waiting Next returns [ErrClosed], and once the session has
// no Sub left its ticker stops. It is safe to call more than once and after
// the hose's Close.
func (s *Sub) Close() {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.h.do(func(st *state) {
			hs := st.session(s.sess)
			delete(hs.subs, s.id)
			st.arm(s.sess, hs)
		})
	})
}

// snapshot is the state panel's view of a session.
type snapshot struct {
	Rate     int       `json:"rate"`
	Running  bool      `json:"running"`
	Update   int       `json:"update"`
	Made     int       `json:"made"`
	Sent     int       `json:"sent"`
	Skipped  int       `json:"skipped"`
	FirstRow [Cols]int `json:"firstRow"`
}

func (hs *hoseSession) snapshot() snapshot {
	s := hs.status()
	return snapshot{s.Rate, s.Running, s.Update, s.Made, s.Sent, s.Skipped, hs.table.Cells[0]}
}

// Snapshot returns the session's state as the state panel shows it: its
// rate, whether it is running, the update number, the updates made, sent and
// skipped, and the first row of its table. After Close it returns the state
// at Close.
func (h *Hose) Snapshot(sess session.ID) any {
	var s snapshot
	if h.do(func(st *state) { s = st.session(sess).snapshot() }) {
		return s
	}
	<-h.done
	if s, ok := h.final[sess]; ok {
		return s
	}
	return newSession(h.seed).snapshot()
}

// Watch returns a channel that receives a value after the session's state
// changes (a Start, Stop or rate change, an update, a table taken by a Sub's
// Next, or a Reset), and a function that ends the watch. A call that changes
// nothing sends nothing. Notices merge. Close closes the channel; on a
// closed hose it is returned closed. The function does not close the
// channel, and does nothing after Close.
func (h *Hose) Watch(sess session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !h.do(func(st *state) {
		ch = make(chan struct{}, 1)
		id = st.nextID
		st.nextID++
		st.session(sess).watches[id] = ch
	}) {
		ch = make(chan struct{})
		close(ch)
		return ch, func() {}
	}
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.do(func(st *state) { delete(st.session(sess).watches, id) })
		})
	}
}

// Reset returns the session to its start: stopped, at [DefaultRate], with the
// start table, update 0 and no counts, and with its updates to come the same
// as a new session's. Its open Subs stay open; their next table is the first
// update after the Reset. Its watchers are notified.
func (h *Hose) Reset(sess session.ID) {
	h.do(func(st *state) {
		hs := st.session(sess)
		hs.restart(st.seed)
		for _, m := range hs.subs {
			m.last = hs.seq
		}
		hs.notify()
	})
}

// Close stops every ticker and the actor, and closes every Watch channel. A
// waiting Next returns [ErrClosed]. It may be called more than once.
func (h *Hose) Close() {
	h.closeOnce.Do(func() { close(h.quit) })
	<-h.done
	h.forwarders.Wait()
}
