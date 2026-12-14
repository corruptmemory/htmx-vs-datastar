// Package customers is the desk behind the slow-save form: a store of
// customers per session, saved after a delay and validated on the server.
package customers

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	maxName     = 80
	minSeats    = 1
	maxSeats    = 500
	minDelay    = time.Second
	maxDelay    = 3 * time.Second
	snapshotMax = 10
)

// Plans lists the plans a customer can have.
var Plans = []string{"starter", "team", "business"}

// Draft is a new customer as typed. Seats stays text so that "abc" is a
// validation error.
type Draft struct {
	Name, Email, Plan, Seats string
}

// Customer is a saved customer.
type Customer struct {
	ID    int       `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Plan  string    `json:"plan"`
	Seats int       `json:"seats"`
	Saved time.Time `json:"saved"`
}

// FieldError is a message about one field of a [Draft].
type FieldError struct {
	Field, Message string
}

// ValidationError lists what is wrong with a [Draft], in field order: name,
// email, plan, seats.
type ValidationError struct {
	Errors []FieldError
}

// Error joins the messages.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Errors))
	for i, fe := range e.Errors {
		parts[i] = fe.Field + ": " + fe.Message
	}
	return strings.Join(parts, "; ")
}

// For returns the message for field, or "" when the field has no error.
func (e *ValidationError) For(field string) string {
	for _, fe := range e.Errors {
		if fe.Field == field {
			return fe.Message
		}
	}
	return ""
}

// ErrClosed reports a call on a closed [Desk].
var ErrClosed = errors.New("customers desk closed")

// Desk holds the customers of every session. One actor goroutine owns all
// state. Every method is safe for concurrent use and returns promptly after
// Close. Desk implements lab.Observable.
type Desk struct {
	reqs      chan func(*state)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	clk       clock.Clock
}

// sessState is one session's customers, oldest first, and its next ID.
type sessState struct {
	customers []Customer
	nextID    int
}

// state is owned by the actor goroutine.
type state struct {
	rng      *rand.Rand
	sessions map[session.ID]*sessState
	watches  map[session.ID]map[int]chan struct{}
	nextWID  int
}

// NewDesk starts a desk. Its save delays come from seed, so the same seed
// gives the same delays in the same order.
func NewDesk(clk clock.Clock, seed uint64) *Desk {
	d := &Desk{
		reqs: make(chan func(*state)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
		clk:  clk,
	}
	st := &state{
		rng:      rand.New(rand.NewPCG(seed, 0x637573746f6d6572)),
		sessions: map[session.ID]*sessState{},
		watches:  map[session.ID]map[int]chan struct{}{},
	}
	go d.run(st)
	return d
}

// run is the actor loop.
func (d *Desk) run(st *state) {
	defer close(d.done)
	defer func() {
		for _, m := range st.watches {
			for _, ch := range m {
				close(ch)
			}
		}
	}()
	for {
		select {
		case <-d.quit:
			return
		case fn := <-d.reqs:
			fn(st)
		}
	}
}

// do runs fn on the actor and waits for it. It reports false only when fn
// never ran: once the actor has taken fn it runs it to the end, so the
// result of a step that ran always reaches the caller.
func (d *Desk) do(fn func(*state)) bool {
	ran := make(chan struct{})
	req := func(st *state) { fn(st); close(ran) }
	select {
	case d.reqs <- req:
	case <-d.done:
		return false
	}
	<-ran
	return true
}

// customers returns the session's customers, oldest first, without creating
// state for a session that has none. The caller must not modify them.
func (st *state) customers(id session.ID) []Customer {
	if ss := st.sessions[id]; ss != nil {
		return ss.customers
	}
	return nil
}

// sess returns the session's state, creating it. Only writers call it.
func (st *state) sess(id session.ID) *sessState {
	ss, ok := st.sessions[id]
	if !ok {
		ss = &sessState{nextID: 1}
		st.sessions[id] = ss
	}
	return ss
}

// notify signals the session's watchers.
func (st *state) notify(id session.ID) {
	for _, ch := range st.watches[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// delay draws a save's delay, uniform over [1 s, 3 s].
func (st *state) delay() time.Duration {
	return minDelay + time.Duration(st.rng.Int64N(int64(maxDelay-minDelay)+1))
}

// Save waits the save's delay, from 1 s to 3 s and drawn per save from the
// seed, on the desk's clock, then validates dr and stores it in one actor
// step. It returns ctx.Err(), saving nothing, when ctx ends first; a
// *[ValidationError] for a draft that fails; and [ErrClosed] when the desk is
// closed before the save is stored. A ctx that has ended already is returned
// before any delay is drawn.
func (d *Desk) Save(ctx context.Context, sess session.ID, dr Draft) (Customer, error) {
	if err := ctx.Err(); err != nil {
		return Customer{}, err
	}
	var wait time.Duration
	if !d.do(func(st *state) { wait = st.delay() }) {
		return Customer{}, ErrClosed
	}
	timer := d.clk.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return Customer{}, ctx.Err()
	case <-d.done:
		return Customer{}, ErrClosed
	}
	var c Customer
	var err error
	if !d.do(func(st *state) {
		ss := st.sess(sess)
		clean, ve := validate(ss.customers, dr)
		if ve != nil {
			err = ve
			return
		}
		c = Customer{ID: ss.nextID, Name: clean.Name, Email: clean.Email, Plan: clean.Plan, Seats: clean.seats, Saved: d.clk.Now()}
		ss.nextID++
		ss.customers = append(ss.customers, c)
		st.notify(sess)
	}) {
		return Customer{}, ErrClosed
	}
	return c, err
}

// cleanDraft is a validated draft with its seats parsed.
type cleanDraft struct {
	Draft
	seats int
}

// validate trims dr and checks it against the session's customers.
func validate(existing []Customer, dr Draft) (cleanDraft, *ValidationError) {
	dr.Name = strings.TrimSpace(dr.Name)
	dr.Email = strings.TrimSpace(dr.Email)
	dr.Seats = strings.TrimSpace(dr.Seats)
	var ve ValidationError
	switch {
	case dr.Name == "":
		ve.Errors = append(ve.Errors, FieldError{"name", "Enter a name."})
	case utf8.RuneCountInString(dr.Name) > maxName:
		ve.Errors = append(ve.Errors, FieldError{"name", "Keep the name under 80 characters."})
	}
	switch {
	case !validEmail(dr.Email):
		ve.Errors = append(ve.Errors, FieldError{"email", "Enter an email address like name@example.com."})
	case slices.ContainsFunc(existing, func(c Customer) bool { return strings.EqualFold(c.Email, dr.Email) }):
		ve.Errors = append(ve.Errors, FieldError{"email", "That email address is already saved."})
	}
	if !slices.Contains(Plans, dr.Plan) {
		ve.Errors = append(ve.Errors, FieldError{"plan", "Choose a plan."})
	}
	seats, err := strconv.Atoi(dr.Seats)
	if err != nil || seats < minSeats || seats > maxSeats {
		ve.Errors = append(ve.Errors, FieldError{"seats", "Enter a number of seats from 1 to 500."})
	}
	if len(ve.Errors) > 0 {
		return cleanDraft{}, &ve
	}
	return cleanDraft{Draft: dr, seats: seats}, nil
}

// validEmail reports whether s has one "@" with text on both sides and a
// dot after it, with text around the dot, and no spaces. It is the same rule
// as the users package's, kept here so that each domain package stands alone.
func validEmail(s string) bool {
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || strings.ContainsAny(s, " \t") || strings.Contains(domain, "@") {
		return false
	}
	dot := strings.LastIndex(domain, ".")
	return dot > 0 && dot < len(domain)-1
}

// List returns the session's customers, newest first, as a new slice. After
// Close it returns nil.
func (d *Desk) List(sess session.ID) []Customer {
	var out []Customer
	d.do(func(st *state) { out = newestFirst(st.customers(sess)) })
	return out
}

// newestFirst returns a reversed copy of cs.
func newestFirst(cs []Customer) []Customer {
	out := append([]Customer{}, cs...)
	slices.Reverse(out)
	return out
}

// Snapshot returns the session's state as a JSON-ready map: count and
// customers (the last 10 saved, newest first). After Close it returns nil.
func (d *Desk) Snapshot(sess session.ID) any {
	var out map[string]any
	d.do(func(st *state) {
		all := newestFirst(st.customers(sess))
		out = map[string]any{"count": len(all), "customers": all[:min(len(all), snapshotMax)]}
	})
	if out == nil {
		return nil
	}
	return out
}

// Watch returns a channel with a buffer of one that receives a value after
// every change to the session's customers, and a function that ends the watch
// and closes the channel. Changes in a burst merge into one pending value.
// The function is safe to call more than once and after Close. On a closed
// desk the channel is returned closed.
func (d *Desk) Watch(sess session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !d.do(func(st *state) {
		ch = make(chan struct{}, 1)
		id = st.nextWID
		st.nextWID++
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
			d.do(func(st *state) {
				delete(st.watches[sess], id)
				close(ch)
			})
		})
	}
}

// Reset drops the session's customers and restarts its IDs at 1, and signals
// its watchers.
func (d *Desk) Reset(sess session.ID) {
	d.do(func(st *state) {
		delete(st.sessions, sess)
		st.notify(sess)
	})
}

// Close stops the actor and closes every open Watch channel. It may be called
// more than once.
func (d *Desk) Close() {
	d.closeOnce.Do(func() { close(d.quit) })
	<-d.done
}
