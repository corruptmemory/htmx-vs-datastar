package lab

import (
	"fmt"
	"net/http"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Observable is the server state of one example column, as the lab's state
// panel shows it. Every method is called from request goroutines and must be
// safe for concurrent use.
type Observable interface {
	// Snapshot returns the state of sess, as a value encoding/json can
	// encode.
	Snapshot(sess session.ID) any
	// Watch returns a channel that receives a value after the state of sess
	// changes, and a function that ends the watch. Notices may be merged: one
	// value can stand for several changes, so a receiver takes a new
	// Snapshot rather than counting values. The channel may be closed once
	// the state stops. The lab calls the function exactly once, possibly
	// after the example's Close, where it must do nothing.
	Watch(sess session.ID) (<-chan struct{}, func())
	// Reset returns the state of sess to its start.
	Reset(sess session.ID)
}

// Impl is one column of an example: the handler its pane is served by, the
// state it keeps, and the source files the source panel shows.
type Impl struct {
	// Handler serves the column's pane. It sees request paths relative to
	// the column: "/" for the page, "/stream" and so on.
	Handler http.Handler
	// State is the column's server state.
	State Observable
	// Sources are the column's source files: its own first, then shared
	// ones.
	Sources []Source
	// Domain holds the repository paths of the domain packages the column's
	// code uses, such as "internal/domain/metrics". The source panel names
	// them without counting their lines: every column of the example uses
	// the same ones.
	Domain []string
}

// Timing says what each pane of an example measures, if anything: a
// keystroke's time to its results drawn, or the frames the pane shows. The
// lab's static/lab/pane.js measures in the pane, and the comparison page
// shows each column's figures in a line under its pane.
//
// The keystroke modes, [UntilAnswered] and [UntilNextFrame], time a keystroke
// in a text field (a text or search input, or a textarea). A pane's clock
// starts at the keystroke's input event. It stops when a task posted from the
// first frame callback after the mode's moment runs, so a sample includes
// that frame's paint. A keystroke gives no sample when another comes before
// its clock stops, or when its clock has not stopped 5 s after it. The line
// shows each column's last sample, their median and number, and the
// keystrokes that gave none.
//
// [CountFrames] counts the frames a pane shows, against the updates the
// server sent it.
type Timing string

const (
	// NoTiming measures nothing.
	NoTiming Timing = ""
	// UntilAnswered times a keystroke until the requests it led to have
	// ended: at least one request has started since the keystroke, and
	// every request started since then has ended, as the pane's library
	// reports them. A keystroke that leads to no request gives no sample.
	UntilAnswered Timing = "answered"
	// UntilNextFrame times a keystroke until its handlers ran: the next
	// frame after the input event.
	UntilNextFrame Timing = "frame"
	// CountFrames counts frames shown: each animation frame that follows a
	// change to the text or nodes of the pane's page, from the page's load
	// on, counts as one. Attribute changes do not count, and neither do
	// changes inside the lab's #lab-signals element. The line under the
	// pane sets them against updates sent, the events of the pane's update
	// stream (GET <pane prefix>/updates) that the wire inspector recorded
	// live since the pane's page last loaded, and updates dropped, sent
	// minus shown, never below zero. Text or nodes that change for other
	// reasons, such as a status line, count too, so at low rates frames
	// shown can pass updates sent. The line says the figures are not
	// comparable when the pane or the comparison page was hidden, or the
	// lab stream reopened, since the last Reset.
	CountFrames Timing = "frames"
)

// known reports whether t is one of the [Timing] constants.
func (t Timing) known() bool {
	switch t {
	case NoTiming, UntilAnswered, UntilNextFrame, CountFrames:
		return true
	}
	return false
}

// Example is one example of the lab, implemented once per column.
type Example struct {
	// Slug names the example in its URLs, /x/{slug}: lowercase letters,
	// digits and hyphens.
	Slug string
	// Number is the example's number in the lab index, such as "1" or "8a".
	Number string
	// Title is the example's name.
	Title string
	// Lede is one sentence on what the example shows.
	Lede string
	// Group is the section of the lab index the example belongs to.
	Group Group
	// Notes is the example's notes.md, in Markdown.
	Notes string
	// Impls holds one implementation for each of [Columns], and no others.
	Impls map[Column]Impl
	// Timing, when set, has the comparison page show, under each pane, what
	// the pane measures: its keystroke timings, or the frames it shows
	// against the updates sent.
	Timing Timing
	// OpenAsUser, when set, gives each pane's header a link, "open as Bea",
	// that opens the column in a new window at its path with a user query
	// parameter: /x/<slug>/<column>/?user=Bea. Each use moves the link on to
	// the next name for that column, from Bea, Cy, Dee, Eli, Fay, Gus, Hal
	// and Ivy, then Bea again. The new window shares the browser's lab
	// session, so its requests show in the comparison page's wire panel and
	// its client state shows nowhere.
	OpenAsUser bool
	// Close, when not nil, stops whatever the example runs, such as its
	// columns' state actors. [Lab.Close] calls it once.
	Close func()
}

// validate reports the first thing wrong with ex: a slug that is not
// lowercase letters, digits and hyphens, a timing that is not one of the
// [Timing] constants, a column missing from Impls or not one of [Columns],
// or a column without a handler or state.
func (ex Example) validate() error {
	if !validSlug(ex.Slug) {
		return fmt.Errorf("lab: example slug %q is not lowercase letters, digits and hyphens", ex.Slug)
	}
	if !ex.Timing.known() {
		return fmt.Errorf("lab: example %q has an unknown timing %q", ex.Slug, ex.Timing)
	}
	for _, col := range Columns {
		impl, ok := ex.Impls[col]
		switch {
		case !ok:
			return fmt.Errorf("lab: example %q has no %s column", ex.Slug, col)
		case impl.Handler == nil:
			return fmt.Errorf("lab: example %q, column %s: no handler", ex.Slug, col)
		case impl.State == nil:
			return fmt.Errorf("lab: example %q, column %s: no state", ex.Slug, col)
		}
	}
	for col := range ex.Impls {
		if !col.known() {
			return fmt.Errorf("lab: example %q has an unknown column %q", ex.Slug, col)
		}
	}
	return nil
}

// validSlug reports whether s is a non-empty run of lowercase letters,
// digits and hyphens.
func validSlug(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}
