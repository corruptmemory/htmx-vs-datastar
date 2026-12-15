// Package lab is the core of the comparison lab: the registry of examples,
// each implemented once per [Column]; each lab session's [Prefs]; the index
// and the comparison pages; the page shells of the panes ([DatastarPage],
// [HTMXPage]); and the routes that serve every column under the wire
// inspector, added latency and a kill switch, reset an example, and stream
// an example's wire entries and server state to its comparison page.
//
// Every route reads the lab session from the request context
// ([session.From]) and answers 400 when there is none, so the router must
// run [session.Middleware] first.
package lab

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/a-h/templ"
	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/go-chi/chi/v5"
)

// Config holds the lab's settings.
type Config struct {
	// DefaultLatencyMS is the latency of a session that has not picked its
	// own, in milliseconds: one of [LatencyChoices].
	DefaultLatencyMS int
	// Gzip reports whether pane responses are compressed for a session that
	// has not chosen.
	Gzip bool
	// BodyLimit is the most bytes of a request or response body the wire
	// inspector records.
	BodyLimit int
}

// Lab serves the lab's pages, the examples' panes and the lab endpoints. Its
// methods are safe for concurrent use.
type Lab struct {
	cfg      Config
	clk      clock.Clock
	store    *inspect.Store
	examples []Example
	bySlug   map[string]Example
	notes    map[string]string // each example's notes as HTML, by slug
	prefs    *prefsStore
	kills    *killRegistry
	quit     chan struct{} // closed by Close; ends every lab stream
}

// New returns a lab serving examples, which records pane traffic in store
// and times latency and the lab stream on clk. It returns an error when
// cfg's default latency is not one of [LatencyChoices], when two examples
// share a slug, when an example's notes cannot be rendered, or when an
// example's slug is not lowercase letters, digits and hyphens, it lacks a
// column, a column's handler or its state, or it has a column that is not
// one of [Columns]. Call Close when done; the store stays open.
func New(cfg Config, clk clock.Clock, store *inspect.Store, examples []Example) (*Lab, error) {
	if !slices.Contains(LatencyChoices, cfg.DefaultLatencyMS) {
		return nil, fmt.Errorf("lab: default latency %d ms is not one of %s", cfg.DefaultLatencyMS, latencyChoiceList())
	}
	bySlug := map[string]Example{}
	notes := map[string]string{}
	for _, ex := range examples {
		if err := ex.validate(); err != nil {
			return nil, err
		}
		if _, dup := bySlug[ex.Slug]; dup {
			return nil, fmt.Errorf("lab: duplicate example slug %q", ex.Slug)
		}
		html, err := renderNotes(ex.Notes)
		if err != nil {
			return nil, fmt.Errorf("lab: example %q: %w", ex.Slug, err)
		}
		bySlug[ex.Slug] = ex
		notes[ex.Slug] = html
	}
	return &Lab{
		cfg:      cfg,
		clk:      clk,
		store:    store,
		examples: slices.Clone(examples),
		bySlug:   bySlug,
		notes:    notes,
		prefs:    newPrefsStore(Prefs{LatencyMS: cfg.DefaultLatencyMS, Gzip: cfg.Gzip}),
		kills:    newKillRegistry(),
		quit:     make(chan struct{}),
	}, nil
}

// Routes registers the lab's routes on r:
//
//   - GET /: the index of the examples.
//   - GET /x/{slug}: the example's comparison page, its controls set from
//     the session's Prefs.
//   - /x/{slug}/{column}/…, every method: the column's handler, which sees
//     the path after the column (/x/{slug}/{column}/stream reaches it as
//     /stream). The request is recorded by the wire inspector, compressed
//     when the session's Prefs ask for it, ended by a kill, and delayed by
//     the session's latency before the handler runs.
//     /x/{slug}/{column} without the trailing slash redirects (308) to it.
//   - GET /lab/stream/{slug}: the event stream that feeds the comparison
//     page's panels: a "state" event per column with its Snapshot, then the
//     session's kept wire entries as "wire" events and a "replayed" event
//     with the last one's Seq, then each new entry and state change as it
//     comes; a column's state events are at least 100ms apart.
//   - GET /lab/prefs: the session's Prefs as JSON.
//   - POST /lab/prefs: sets the session's Prefs from the form fields
//     latency_ms and gzip (on or off), each optional; 204, or 400 when a
//     field is invalid.
//   - POST /lab/reset/{slug}: resets every column's state for the session
//     and clears its wire entries; 204.
//   - POST /lab/kill/{slug}: ends the session's open pane requests in the
//     example; {"killed": n}.
//
// An unknown slug or column answers 404, and a request without a lab
// session 400.
func (l *Lab) Routes(r chi.Router) {
	for _, ex := range l.examples {
		for _, col := range Columns {
			r.Mount(panePath(ex.Slug, col), l.pane(ex.Slug, col, ex.Impls[col].Handler))
		}
	}
	r.Get("/", l.serveIndex)
	r.Get("/x/{slug}", l.serveCompare)
	r.Get("/lab/stream/{slug}", l.serveStream)
	r.Get("/lab/prefs", l.getPrefs)
	r.Post("/lab/prefs", l.postPrefs)
	r.Post("/lab/reset/{slug}", l.postReset)
	r.Post("/lab/kill/{slug}", l.postKill)
}

// Prefs returns the Prefs of sess: those it set, or the lab's defaults.
func (l *Lab) Prefs(sess session.ID) Prefs { return l.prefs.get(sess) }

// Close ends every lab stream, calls each example's Close once and stops
// the lab. Close is safe to call more than once; a later call logs that the
// lab was already closed and returns.
func (l *Lab) Close() {
	if !l.stop() {
		return
	}
	for _, ex := range l.examples {
		if ex.Close != nil {
			ex.Close()
		}
	}
	l.prefs.stop()
	l.kills.stop()
	l.prefs.wait()
	l.kills.wait()
}

// stop closes l.quit, which ends every lab stream. It reports false, and
// logs, when the lab was already closed.
func (l *Lab) stop() (first bool) {
	defer func() {
		if r := recover(); r != nil { // close of a closed channel
			log.Printf("lab: Lab closed twice: %v", r)
			first = false
		}
	}()
	close(l.quit)
	return true
}

// panePath returns the path under which column col of example slug is
// served.
func panePath(slug string, col Column) string { return "/x/" + slug + "/" + string(col) }

// pane returns the handler mounted at the path of one example column: the
// column's handler h behind the wire inspector, the kill switch, the
// session's latency and the removal of the column's path prefix, in that
// order from the outside in. The inspector sits outside the prefix removal,
// so it records the full path.
func (l *Lab) pane(slug string, col Column, h http.Handler) http.Handler {
	prefix := panePath(slug, col)
	chain := http.StripPrefix(prefix, h)
	chain = latency(l.clk, l.latencyOf)(chain)
	chain = l.kills.killSwitch(slug)(chain)
	chain = inspect.Capture(l.store, inspect.Options{
		Pane:      inspect.Pane{Example: slug, Column: string(col)},
		BodyLimit: l.cfg.BodyLimit,
		Gzip:      l.gzipOf,
	})(chain)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == prefix {
			target := prefix + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusPermanentRedirect)
			return
		}
		if _, ok := sessionOf(w, r); !ok {
			return
		}
		chain.ServeHTTP(w, r)
	})
}

// latencyOf returns the latency of the request's session.
func (l *Lab) latencyOf(r *http.Request) time.Duration {
	return time.Duration(l.prefs.get(session.From(r.Context())).LatencyMS) * time.Millisecond
}

// gzipOf reports whether the request's session has compression on.
func (l *Lab) gzipOf(r *http.Request) bool {
	return l.prefs.get(session.From(r.Context())).Gzip
}

// serveIndex serves GET /: the index of the examples.
func (l *Lab) serveIndex(w http.ResponseWriter, r *http.Request) {
	if _, ok := sessionOf(w, r); !ok {
		return
	}
	templ.Handler(Index(l.examples)).ServeHTTP(w, r)
}

// serveCompare serves GET /x/{slug}: the example's comparison page, with its
// latency and gzip controls set from the session's Prefs.
func (l *Lab) serveCompare(w http.ResponseWriter, r *http.Request) {
	ex, ok := l.exampleOf(w, r)
	if !ok {
		return
	}
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	templ.Handler(Compare(ex, l.Prefs(sess), l.notes[ex.Slug])).ServeHTTP(w, r)
}

// postReset serves POST /lab/reset/{slug}: it resets the session's state in
// every column of the example, clears the session's wire entries for it and
// answers 204.
func (l *Lab) postReset(w http.ResponseWriter, r *http.Request) {
	ex, ok := l.exampleOf(w, r)
	if !ok {
		return
	}
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	for _, col := range Columns {
		ex.Impls[col].State.Reset(sess)
	}
	l.store.Clear(sess, ex.Slug)
	w.WriteHeader(http.StatusNoContent)
}

// noSession is the answer to a request that carries no lab session.
const noSession = "no lab session"

// sessionOf returns the request's lab session. When there is none it
// answers 400 and reports false.
func sessionOf(w http.ResponseWriter, r *http.Request) (session.ID, bool) {
	sess := session.From(r.Context())
	if sess == "" {
		http.Error(w, noSession, http.StatusBadRequest)
		return "", false
	}
	return sess, true
}

// exampleOf returns the example named by the request's {slug}. When there is
// none it answers 404 and reports false.
func (l *Lab) exampleOf(w http.ResponseWriter, r *http.Request) (Example, bool) {
	ex, ok := l.bySlug[chi.URLParam(r, "slug")]
	if !ok {
		http.NotFound(w, r)
	}
	return ex, ok
}
