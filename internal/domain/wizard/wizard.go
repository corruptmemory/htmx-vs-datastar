// Package wizard is the desk behind the four-step setup wizard: per-session
// drafts, validation per step, a slow connection test and workspace creation.
package wizard

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Steps is the number of wizard steps: 1 account, 2 preferences, 3 connection,
// 4 review.
const Steps = 4

const (
	minDelay      = time.Second
	maxDelay      = 3 * time.Second
	minWorkspace  = 3
	maxWorkspace  = 40
	refusedPort   = 9
	defaultPort   = "5432"
	defaultZone   = "UTC"
	defaultTheme  = "system"
	invalidSuffix = ".invalid"
)

// TimeZones lists the time zones a workspace can use.
var TimeZones = []string{"UTC", "America/New_York", "America/Los_Angeles", "Europe/London",
	"Europe/Berlin", "Asia/Tokyo"}

// Themes lists the themes a workspace can use.
var Themes = []string{"system", "light", "dark"}

// Draft is a workspace as typed across the steps. Port stays text so that
// "abc" is a validation error.
type Draft struct {
	Workspace string `json:"workspace"`
	Email     string `json:"email"`
	TimeZone  string `json:"timeZone"`
	Theme     string `json:"theme"`
	Digest    bool   `json:"digest"`
	Host      string `json:"host"`
	Port      string `json:"port"`
}

// defaults returns the draft a session starts with.
func defaults() Draft {
	return Draft{TimeZone: defaultZone, Theme: defaultTheme, Digest: true, Port: defaultPort}
}

// FieldError is a message about one field of a [Draft].
type FieldError struct {
	Field, Message string
}

// ValidationError lists what is wrong with one step of a [Draft], in field
// order.
type ValidationError struct {
	Step   int
	Errors []FieldError
}

// Error names the step and joins the messages.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Errors))
	for i, fe := range e.Errors {
		parts[i] = fe.Field + ": " + fe.Message
	}
	return fmt.Sprintf("step %d: %s", e.Step, strings.Join(parts, "; "))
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

// Validate checks the fields of one step: 1 account, 2 preferences,
// 3 connection; step 4 has none. Workspace, email, host and port are trimmed
// first. It returns the errors in field order, or nil.
func Validate(step int, d Draft) []FieldError {
	var errs []FieldError
	add := func(field, msg string) { errs = append(errs, FieldError{field, msg}) }
	switch step {
	case 1:
		ws := strings.TrimSpace(d.Workspace)
		switch {
		case ws == "":
			add("workspace", "Enter a workspace name.")
		case !validWorkspace(ws):
			add("workspace", "Use 3 to 40 letters, digits, spaces or hyphens.")
		}
		if !validEmail(strings.TrimSpace(d.Email)) {
			add("email", "Enter an email address like name@example.com.")
		}
	case 2:
		if !slices.Contains(TimeZones, d.TimeZone) {
			add("timeZone", "Choose a time zone.")
		}
		if !slices.Contains(Themes, d.Theme) {
			add("theme", "Choose a theme.")
		}
	case 3:
		host := strings.TrimSpace(d.Host)
		switch {
		case host == "":
			add("host", "Enter a host name.")
		case strings.IndexFunc(host, unicode.IsSpace) >= 0:
			add("host", "Host names have no spaces.")
		}
		if _, ok := parsePort(d.Port); !ok {
			add("port", "Enter a port from 1 to 65535.")
		}
	}
	return errs
}

// validWorkspace reports whether ws is 3 to 40 runes of letters, digits,
// spaces and hyphens.
func validWorkspace(ws string) bool {
	n := utf8.RuneCountInString(ws)
	if n < minWorkspace || n > maxWorkspace {
		return false
	}
	return !strings.ContainsFunc(ws, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-'
	})
}

// parsePort parses a port as typed, trimmed, and reports whether it is from 1
// to 65535.
func parsePort(s string) (int, bool) {
	p, err := strconv.Atoi(strings.TrimSpace(s))
	return p, err == nil && p >= 1 && p <= 65535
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

// Check re-validates steps 1 to upTo-1 in order and returns the first that
// fails, or nil when they all pass.
func Check(upTo int, d Draft) *ValidationError {
	for step := 1; step < upTo; step++ {
		if errs := Validate(step, d); len(errs) > 0 {
			return &ValidationError{Step: step, Errors: errs}
		}
	}
	return nil
}

// Workspace is a created workspace.
type Workspace struct {
	Workspace string    `json:"workspace"`
	Email     string    `json:"email"`
	Created   time.Time `json:"created"`
}

var (
	// ErrNotTested reports a [Desk.Create] for a host and port that the
	// session has not tested successfully.
	ErrNotTested = errors.New("connection not tested")
	// ErrClosed reports a call on a closed [Desk].
	ErrClosed = errors.New("wizard desk closed")
)

// Desk holds the drafts, tested connections and workspaces of every session.
// One actor goroutine owns all state. Every method is safe for concurrent use
// and returns promptly after Close. Desk implements lab.Observable.
type Desk struct {
	reqs      chan func(*state)
	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	clk       clock.Clock
}

// sessState is one session's wizard state.
type sessState struct {
	draft      *Draft // nil when no draft is kept
	step       int
	tested     map[string]bool
	workspaces []Workspace
}

// state is owned by the actor goroutine.
type state struct {
	rng      *rand.Rand
	sessions map[session.ID]*sessState
	watches  map[session.ID]map[int]chan struct{}
	nextWID  int
}

// NewDesk starts a desk. Its connection-test delays come from seed, so the
// same seed gives the same delays in the same order.
func NewDesk(clk clock.Clock, seed uint64) *Desk {
	d := &Desk{
		reqs: make(chan func(*state)),
		quit: make(chan struct{}),
		done: make(chan struct{}),
		clk:  clk,
	}
	st := &state{
		rng:      rand.New(rand.NewPCG(seed, 0x77697a6172642121)),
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

// sess returns the session's state, creating it. Only writers call it.
func (st *state) sess(id session.ID) *sessState {
	ss, ok := st.sessions[id]
	if !ok {
		ss = &sessState{step: 1, tested: map[string]bool{}}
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

// delay draws a connection test's delay, uniform over [1 s, 3 s].
func (st *state) delay() time.Duration {
	return minDelay + time.Duration(st.rng.Int64N(int64(maxDelay-minDelay)+1))
}

// key is the remembered form of a host and port: the host trimmed and in
// lower case, as host names ignore case, and the port as its number, so that
// "05432" and "5432" are one port. A port that is not a number stays as
// typed, trimmed.
func key(host, port string) string {
	port = strings.TrimSpace(port)
	if p, err := strconv.Atoi(port); err == nil {
		port = strconv.Itoa(p)
	}
	return strings.ToLower(strings.TrimSpace(host)) + ":" + port
}

// Test tries host:port, both trimmed. It first validates step 3 for them and
// returns a *[ValidationError] with Step 3 at once, without waiting, when
// they fail. Otherwise it waits from 1 s to 3 s, drawn per test from the
// seed, on the desk's clock. A host ending ".invalid", in any case, then
// fails with "Could not reach <host>:<port>: no such host."; port 9 fails
// with "Could not reach <host>:<port>: connection refused."; anything else
// succeeds and is remembered for sess. Test returns ctx.Err() when ctx ends
// first and [ErrClosed] when the desk closes first; a ctx that has ended
// already is returned before any delay is drawn. A test is remembered by the
// host's lower case and the port's number.
func (d *Desk) Test(ctx context.Context, sess session.ID, host, port string) error {
	host, port = strings.TrimSpace(host), strings.TrimSpace(port)
	if errs := Validate(3, Draft{Host: host, Port: port}); len(errs) > 0 {
		return &ValidationError{Step: 3, Errors: errs}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var wait time.Duration
	if !d.do(func(st *state) { wait = st.delay() }) {
		return ErrClosed
	}
	timer := d.clk.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return ctx.Err()
	case <-d.done:
		return ErrClosed
	}
	p, _ := parsePort(port)
	switch {
	case strings.HasSuffix(strings.ToLower(host), invalidSuffix):
		return fmt.Errorf("Could not reach %s:%s: no such host.", host, port)
	case p == refusedPort:
		return fmt.Errorf("Could not reach %s:%s: connection refused.", host, port)
	}
	if !d.do(func(st *state) {
		st.sess(sess).tested[key(host, port)] = true
		st.notify(sess)
	}) {
		return ErrClosed
	}
	return nil
}

// Tested reports whether host:port has been tested successfully for sess,
// comparing the host trimmed and in lower case and the port by its number.
// It reports false after Close; HasTested tells a closed desk from an
// untested connection.
func (d *Desk) Tested(sess session.ID, host, port string) bool {
	ok, _ := d.HasTested(sess, host, port)
	return ok
}

// HasTested reports as Tested does, and returns [ErrClosed] after Close.
func (d *Desk) HasTested(sess session.ID, host, port string) (bool, error) {
	var ok bool
	if !d.do(func(st *state) {
		if ss := st.sessions[sess]; ss != nil {
			ok = ss.tested[key(host, port)]
		}
	}) {
		return false, ErrClosed
	}
	return ok, nil
}

// draftOf returns the session's draft, starting one from the defaults.
func (ss *sessState) draftOf() *Draft {
	if ss.draft == nil {
		dr := defaults()
		ss.draft = &dr
	}
	return ss.draft
}

// MergeStep copies the fields of step from fields into sess's draft, in one
// step of the desk, so that two requests that merge different steps keep both.
// The draft starts from the defaults when none is kept. A step without
// fields, 4 or 0, copies nothing. It returns the merged draft and the current
// step, and [ErrClosed] after Close.
func (d *Desk) MergeStep(sess session.ID, step int, fields Draft) (Draft, int, error) {
	var dr Draft
	var cur int
	if !d.do(func(st *state) {
		ss := st.sess(sess)
		p := ss.draftOf()
		switch step {
		case 1:
			p.Workspace, p.Email = fields.Workspace, fields.Email
		case 2:
			p.TimeZone, p.Theme, p.Digest = fields.TimeZone, fields.Theme, fields.Digest
		case 3:
			p.Host, p.Port = fields.Host, fields.Port
		}
		dr, cur = *p, ss.step
		st.notify(sess)
	}) {
		return Draft{}, 0, ErrClosed
	}
	return dr, cur, nil
}

// SetStep makes at the current step of sess's draft, which starts from the
// defaults when none is kept. It returns [ErrClosed] after Close.
func (d *Desk) SetStep(sess session.ID, at int) error {
	if !d.do(func(st *state) {
		ss := st.sess(sess)
		ss.draftOf()
		ss.step = at
		st.notify(sess)
	}) {
		return ErrClosed
	}
	return nil
}

// Draft returns sess's draft and current step: a draft with the defaults
// (time zone UTC, theme system, digest on, port 5432) and step 1 when none is
// kept, and after Close.
func (d *Desk) Draft(sess session.ID) (Draft, int) {
	dr, step := defaults(), 1
	d.do(func(st *state) {
		if ss := st.sessions[sess]; ss != nil && ss.draft != nil {
			dr, step = *ss.draft, ss.step
		}
	})
	return dr, step
}

// Create checks every step, then that host:port was tested for sess, and
// stores the workspace, created now, and drops the session's draft. It
// returns a *[ValidationError] for the first failing step, [ErrNotTested]
// when the connection was not tested, and [ErrClosed] after Close.
func (d *Desk) Create(sess session.ID, dr Draft) (Workspace, error) {
	if ve := Check(Steps, dr); ve != nil {
		return Workspace{}, ve
	}
	var w Workspace
	var err error
	if !d.do(func(st *state) {
		ss := st.sessions[sess]
		if ss == nil || !ss.tested[key(dr.Host, dr.Port)] {
			err = ErrNotTested
			return
		}
		w = Workspace{
			Workspace: strings.TrimSpace(dr.Workspace),
			Email:     strings.TrimSpace(dr.Email),
			Created:   d.clk.Now(),
		}
		ss.workspaces = append(ss.workspaces, w)
		ss.draft, ss.step = nil, 1
		st.notify(sess)
	}) {
		return Workspace{}, ErrClosed
	}
	return w, err
}

// Snapshot returns the session's state as a JSON-ready map: "tested" (the
// tested "host:port" keys, sorted), "workspaces", and "draft" and "step" only
// when a draft is kept. The map holds copies. After Close it returns nil.
func (d *Desk) Snapshot(sess session.ID) any {
	var out map[string]any
	d.do(func(st *state) {
		tested, workspaces := []string{}, []Workspace{}
		ss := st.sessions[sess]
		if ss != nil {
			for k := range ss.tested {
				tested = append(tested, k)
			}
			slices.Sort(tested)
			workspaces = append(workspaces, ss.workspaces...)
		}
		out = map[string]any{"tested": tested, "workspaces": workspaces}
		if ss != nil && ss.draft != nil {
			out["draft"], out["step"] = *ss.draft, ss.step
		}
	})
	if out == nil {
		return nil
	}
	return out
}

// Watch returns a channel with a buffer of one that receives a value after
// every change to the session's wizard state, and a function that ends the
// watch and closes the channel. Changes in a burst merge into one pending
// value. The function is safe to call more than once and after Close. On a
// closed desk the channel is returned closed.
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

// Reset drops the session's draft, tested connections and workspaces, and
// signals its watchers.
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
