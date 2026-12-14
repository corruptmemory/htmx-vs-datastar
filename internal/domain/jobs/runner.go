package jobs

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	// updateBuffer is the capacity of an Updates channel.
	updateBuffer = 16
	// minStep and stepSpread give a step's length: minStep plus up to
	// stepSpread-1 milliseconds.
	minStep    = 150 * time.Millisecond
	stepSpread = 451
)

// Runner holds at most one current job for each session and steps every
// running job on timers. One actor goroutine owns all state and drives all
// jobs from one timer, armed only while a job runs. Every method is safe for
// concurrent use and returns promptly after Close.
type Runner struct {
	reqs      chan func(*runnerState)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// rec is a session's job with the state that steps it.
type rec struct {
	job Job
	num int
	rng *rand.Rand
	// stepErrs is the job's own copy of Spec.StepErrors.
	stepErrs map[int][]string
	due      time.Time // when the running job's current step ends
}

// runnerState is the state owned by the actor goroutine.
type runnerState struct {
	clk     clock.Clock
	seed    uint64
	recs    map[session.ID]*rec
	subs    map[session.ID]map[int]chan Job
	watches map[session.ID]map[int]chan struct{}
	nextID  int
	count   int
	timer   *time.Timer
}

// NewRunner starts a runner. The same seed and clock give the same step
// lengths for the same sequence of jobs.
func NewRunner(clk clock.Clock, seed uint64) *Runner {
	r := &Runner{
		reqs: make(chan func(*runnerState)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	st := &runnerState{
		clk:     clk,
		seed:    seed,
		recs:    map[session.ID]*rec{},
		subs:    map[session.ID]map[int]chan Job{},
		watches: map[session.ID]map[int]chan struct{}{},
	}
	go r.run(st)
	return r
}

// run is the actor loop.
func (r *Runner) run(st *runnerState) {
	defer close(r.done)
	defer func() {
		if st.timer != nil {
			st.timer.Stop()
		}
		for _, m := range st.subs {
			for _, ch := range m {
				close(ch)
			}
		}
		for _, m := range st.watches {
			for _, ch := range m {
				close(ch)
			}
		}
	}()
	for {
		var fire <-chan time.Time
		if st.timer != nil {
			fire = st.timer.C
		}
		select {
		case <-r.quit:
			return
		case fn := <-r.reqs:
			fn(st)
		case <-fire:
			st.stepDue()
		}
		st.arm()
	}
}

// arm sets the timer to the earliest step end among running jobs, and stops
// it when none runs.
func (st *runnerState) arm() {
	var next time.Time
	for _, rc := range st.recs {
		if rc.job.Finished() {
			continue
		}
		if next.IsZero() || rc.due.Before(next) {
			next = rc.due
		}
	}
	if next.IsZero() {
		if st.timer != nil {
			st.timer.Stop()
			st.timer = nil
		}
		return
	}
	d := next.Sub(st.clk.Now())
	if st.timer == nil {
		st.timer = st.clk.NewTimer(d)
	} else {
		st.timer.Reset(d)
	}
}

// stepDue completes the step of every running job whose step has ended, in
// job number order.
func (st *runnerState) stepDue() {
	now := st.clk.Now()
	var due []session.ID
	for sess, rc := range st.recs {
		if !rc.job.Finished() && !rc.due.After(now) {
			due = append(due, sess)
		}
	}
	slices.SortFunc(due, func(a, b session.ID) int { return st.recs[a].num - st.recs[b].num })
	for _, sess := range due {
		st.step(sess, st.recs[sess], now)
	}
}

// step completes the current step of rc.
func (st *runnerState) step(sess session.ID, rc *rec, now time.Time) {
	j := &rc.job
	k := j.Done + 1
	switch {
	case k == j.FailAt:
		j.Status = StatusFailed
		j.Ended = now
		j.Log = append(j.Log, fmt.Sprintf("step %d of %d failed: the made-up service refused the request", k, j.Steps))
	default:
		j.Done = k
		msgs := rc.stepErrs[k]
		j.Errors = append(j.Errors, msgs...)
		switch len(msgs) {
		case 0:
			j.Log = append(j.Log, fmt.Sprintf("step %d of %d done", k, j.Steps))
		case 1:
			j.Log = append(j.Log, fmt.Sprintf("step %d of %d done, 1 error", k, j.Steps))
		default:
			j.Log = append(j.Log, fmt.Sprintf("step %d of %d done, %d errors", k, j.Steps, len(msgs)))
		}
		if j.Done == j.Steps {
			j.Status = StatusSucceeded
			j.Ended = now
		} else {
			rc.due = now.Add(rc.stepLen())
		}
	}
	st.publish(sess, rc)
}

// stepLen draws the length of the next step.
func (rc *rec) stepLen() time.Duration {
	return minStep + time.Duration(rc.rng.IntN(stepSpread))*time.Millisecond
}

// publish sends a copy of rc's job to the session's subscribers and signals
// its watchers. A full subscriber channel loses its oldest copy first.
func (st *runnerState) publish(sess session.ID, rc *rec) {
	for _, ch := range st.subs[sess] {
		pub := copyJob(rc.job)
		select {
		case ch <- pub:
			continue
		default:
		}
		select {
		case <-ch:
		default:
		}
		ch <- pub // only the actor sends, so the slot just freed is ours
	}
	st.notify(sess)
}

// notify signals the session's watchers.
func (st *runnerState) notify(sess session.ID) {
	for _, ch := range st.watches[sess] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// cancel ends a running job as canceled and publishes it.
func (st *runnerState) cancel(sess session.ID, rc *rec) {
	j := &rc.job
	j.Status = StatusCanceled
	j.Ended = st.clk.Now()
	j.Log = append(j.Log, fmt.Sprintf("canceled at step %d of %d", j.Done, j.Steps))
	st.publish(sess, rc)
}

// copyJob returns j sharing no slice with it.
func copyJob(j Job) Job {
	j.Log = append([]string{}, j.Log...)
	j.Errors = slices.Clone(j.Errors)
	return j
}

// do runs fn on the actor and waits for it. It reports false only when fn
// never ran: once the actor has taken fn it runs it to the end, so the
// result of a step that ran always reaches the caller.
func (r *Runner) do(fn func(*runnerState)) bool {
	ran := make(chan struct{})
	req := func(st *runnerState) { fn(st); close(ran) }
	select {
	case r.reqs <- req:
	case <-r.done:
		return false
	}
	<-ran
	return true
}

// Start begins a job for sess and returns its first state. It fails with
// [ErrBusy] while the session's job runs, leaving that job unchanged, with an
// error naming the field when s is out of range (a StepErrors key outside
// 1 to Steps included), and with [ErrClosed] after
// Close. A finished job is replaced.
func (r *Runner) Start(sess session.ID, s Spec) (Job, error) {
	switch {
	case s.Steps < 1 || s.Steps > 100:
		return Job{}, fmt.Errorf("steps must be from 1 to 100, got %d", s.Steps)
	case s.FailAt < 0 || s.FailAt > s.Steps:
		return Job{}, fmt.Errorf("failAt must be from 0 to steps (%d), got %d", s.Steps, s.FailAt)
	}
	for _, k := range slices.Sorted(maps.Keys(s.StepErrors)) {
		if k < 1 || k > s.Steps {
			return Job{}, fmt.Errorf("stepErrors has step %d, outside 1 to %d", k, s.Steps)
		}
	}
	stepErrs := make(map[int][]string, len(s.StepErrors))
	for k, msgs := range s.StepErrors {
		stepErrs[k] = slices.Clone(msgs)
	}
	var out Job
	var err error
	if !r.do(func(st *runnerState) {
		if old, ok := st.recs[sess]; ok && !old.job.Finished() {
			out, err = copyJob(old.job), ErrBusy
			return
		}
		st.count++
		now := st.clk.Now()
		rc := &rec{
			num:      st.count,
			stepErrs: stepErrs,
			rng:      rand.New(rand.NewPCG(st.seed, uint64(st.count))),
			job: Job{
				ID:      ID(fmt.Sprintf("job-%d", st.count)),
				Steps:   s.Steps,
				FailAt:  s.FailAt,
				Name:    s.Name,
				Status:  StatusRunning,
				Log:     []string{},
				Started: now,
			},
		}
		rc.due = now.Add(rc.stepLen())
		st.recs[sess] = rc
		st.publish(sess, rc)
		out = copyJob(rc.job)
	}) {
		return Job{}, ErrClosed
	}
	return out, err
}

// Cancel ends the session's running job as canceled. A finished job comes
// back unchanged with a nil error. It fails with [ErrNoJob] when the session
// has no job and with [ErrClosed] after Close.
func (r *Runner) Cancel(sess session.ID) (Job, error) {
	var out Job
	var err error
	if !r.do(func(st *runnerState) {
		rc, ok := st.recs[sess]
		if !ok {
			err = ErrNoJob
			return
		}
		if !rc.job.Finished() {
			st.cancel(sess, rc)
		}
		out = copyJob(rc.job)
	}) {
		return Job{}, ErrClosed
	}
	return out, err
}

// Current returns a copy of the session's job. It reports false when the
// session has none, and after Close.
func (r *Runner) Current(sess session.ID) (Job, bool) {
	var out Job
	var ok bool
	if !r.do(func(st *runnerState) {
		if rc, found := st.recs[sess]; found {
			out, ok = copyJob(rc.job), true
		}
	}) {
		return Job{}, false
	}
	return out, ok
}

// Updates returns a channel of copies of the session's job, sent on start and
// after every step and status change, and a function that ends the
// subscription. The channel holds 16 copies; when it is full the oldest copy
// is dropped, so a reader always ends on the latest. A session without a job
// may subscribe and sees the next Start. The function closes the channel, and
// is safe to call more than once and after Close; Close closes every
// channel still open. On a closed runner the channel is returned closed.
func (r *Runner) Updates(sess session.ID) (<-chan Job, func()) {
	var ch chan Job
	var id int
	if !r.do(func(st *runnerState) {
		ch = make(chan Job, updateBuffer)
		id = st.nextID
		st.nextID++
		if st.subs[sess] == nil {
			st.subs[sess] = map[int]chan Job{}
		}
		st.subs[sess][id] = ch
	}) {
		return closedChan[Job](), func() {}
	}
	return ch, r.releaser(func(st *runnerState) {
		delete(st.subs[sess], id)
		close(ch)
	})
}

// Subscribers returns the number of open Updates subscriptions of sess: 0
// after Close.
func (r *Runner) Subscribers(sess session.ID) int {
	n := 0
	r.do(func(st *runnerState) { n = len(st.subs[sess]) })
	return n
}

// Snapshot returns a copy of the session's [Job], or nil when it has none.
func (r *Runner) Snapshot(sess session.ID) any {
	if j, ok := r.Current(sess); ok {
		return j
	}
	return nil
}

// Watch returns a channel with a buffer of one that receives a value after
// every change to the session's job, and a function that ends the watch and
// closes the channel. Changes in a burst merge into one pending value. The
// function is safe to call more than once and after Close. On a closed
// runner the channel is returned closed.
func (r *Runner) Watch(sess session.ID) (<-chan struct{}, func()) {
	var ch chan struct{}
	var id int
	if !r.do(func(st *runnerState) {
		ch = make(chan struct{}, 1)
		id = st.nextID
		st.nextID++
		if st.watches[sess] == nil {
			st.watches[sess] = map[int]chan struct{}{}
		}
		st.watches[sess][id] = ch
	}) {
		return closedChan[struct{}](), func() {}
	}
	return ch, r.releaser(func(st *runnerState) {
		delete(st.watches[sess], id)
		close(ch)
	})
}

// releaser returns an idempotent function that runs fn on the actor, doing
// nothing once the runner is closed (the actor has then closed the channel).
func (r *Runner) releaser(fn func(*runnerState)) func() {
	var once sync.Once
	return func() { once.Do(func() { r.do(fn) }) }
}

// closedChan returns a closed channel, for callers that arrive after Close.
func closedChan[T any]() chan T {
	ch := make(chan T)
	close(ch)
	return ch
}

// Reset cancels the session's running job, logging as [Runner.Cancel] does,
// and forgets the job: Current then reports false.
func (r *Runner) Reset(sess session.ID) {
	r.do(func(st *runnerState) {
		rc, ok := st.recs[sess]
		if !ok {
			return
		}
		if !rc.job.Finished() {
			st.cancel(sess, rc)
		}
		delete(st.recs, sess)
		st.notify(sess)
	})
}

// Close stops the runner's timer and actor and closes every open Updates and
// Watch channel. It may be called more than once.
func (r *Runner) Close() {
	r.closeOnce.Do(func() { close(r.quit) })
	<-r.done
}
