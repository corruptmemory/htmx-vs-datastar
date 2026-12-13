package lab

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Prefs are one lab session's settings for every example's panes.
type Prefs struct {
	// LatencyMS is the delay added before each pane request is handled, in
	// milliseconds: one of [LatencyChoices].
	LatencyMS int `json:"latencyMs"`
	// Gzip reports whether pane responses are compressed.
	Gzip bool `json:"gzip"`
}

// LatencyChoices are the latencies a session may pick, in milliseconds.
var LatencyChoices = []int{0, 50, 200, 500}

// latencyChoiceList returns [LatencyChoices] as text: "0, 50, 200, 500".
func latencyChoiceList() string {
	choices := make([]string, len(LatencyChoices))
	for i, ms := range LatencyChoices {
		choices[i] = strconv.Itoa(ms)
	}
	return strings.Join(choices, ", ")
}

// latencyMessage returns the answer to a latency_ms outside
// [LatencyChoices].
func latencyMessage() string { return "latency_ms must be one of " + latencyChoiceList() }

// gzipMessage is the answer to a gzip field that is neither on nor off.
const gzipMessage = "gzip must be on or off"

// maxPrefsForm is the most memory a multipart prefs form may take.
const maxPrefsForm = 1 << 10

// prefsChange is a change to one session's Prefs: only the fields it sets
// change.
type prefsChange struct {
	setLatency bool
	latencyMS  int
	setGzip    bool
	gzip       bool
}

// apply returns p with c's fields set.
func (c prefsChange) apply(p Prefs) Prefs {
	if c.setLatency {
		p.LatencyMS = c.latencyMS
	}
	if c.setGzip {
		p.Gzip = c.gzip
	}
	return p
}

// readPrefsForm reads a prefs change from form, whose fields latency_ms and
// gzip are each optional. For a field present but invalid it returns the
// message to answer with instead.
func readPrefsForm(form url.Values) (prefsChange, string) {
	var c prefsChange
	if v, ok := form["latency_ms"]; ok {
		ms, err := strconv.Atoi(v[0])
		if err != nil || !slices.Contains(LatencyChoices, ms) {
			return prefsChange{}, latencyMessage()
		}
		c.setLatency, c.latencyMS = true, ms
	}
	if v, ok := form["gzip"]; ok {
		switch v[0] {
		case "on":
			c.setGzip, c.gzip = true, true
		case "off":
			c.setGzip, c.gzip = true, false
		default:
			return prefsChange{}, gzipMessage
		}
	}
	return c, ""
}

// getPrefs serves GET /lab/prefs: the session's Prefs as JSON.
func (l *Lab) getPrefs(w http.ResponseWriter, r *http.Request) {
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// An error here means the client has gone; there is no one to tell.
	_ = json.NewEncoder(w).Encode(l.prefs.get(sess))
}

// postPrefs serves POST /lab/prefs: it sets the session's latency_ms and
// gzip from the form fields present, and answers 204. When a field is
// invalid it answers 400 and changes nothing.
func (l *Lab) postPrefs(w http.ResponseWriter, r *http.Request) {
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	// ParseMultipartForm hides an error in a URL-encoded body behind
	// ErrNotMultipart, so that body is parsed first.
	err := r.ParseForm()
	if err == nil {
		err = r.ParseMultipartForm(maxPrefsForm)
	}
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
		return
	}
	c, msg := readPrefsForm(r.PostForm)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	l.prefs.change(sess, c)
	w.WriteHeader(http.StatusNoContent)
}

// prefsStore keeps each session's Prefs. Its state belongs to one
// goroutine; every method is safe to call from any goroutine.
type prefsStore struct {
	defaults Prefs
	cmds     chan prefsCmd
	quit     chan struct{} // closed by stop
	wg       sync.WaitGroup
}

type prefsTag int

const (
	prefsCmdGet prefsTag = iota
	prefsCmdChange
)

// prefsCmd is one request to the prefs goroutine. Each field is used by the
// commands named beside it.
type prefsCmd struct {
	tag    prefsTag
	sess   session.ID
	change prefsChange // prefsCmdChange
	reply  chan Prefs  // prefsCmdGet
}

// newPrefsStore starts a prefsStore whose sessions begin with defaults.
func newPrefsStore(defaults Prefs) *prefsStore {
	p := &prefsStore{defaults: defaults, cmds: make(chan prefsCmd), quit: make(chan struct{})}
	p.wg.Add(1)
	go p.run()
	return p
}

// run owns every session's Prefs. It exits as soon as stop is called,
// abandoning any command not yet taken.
func (p *prefsStore) run() {
	defer p.wg.Done()
	bySession := map[session.ID]Prefs{}
	current := func(sess session.ID) Prefs {
		if prefs, ok := bySession[sess]; ok {
			return prefs
		}
		return p.defaults
	}
	for {
		select {
		case <-p.quit:
			return
		case c := <-p.cmds:
			switch c.tag {
			case prefsCmdGet:
				c.reply <- current(c.sess)
			case prefsCmdChange:
				bySession[c.sess] = c.change.apply(current(c.sess))
			}
		}
	}
}

// send hands c to the prefs goroutine. It reports false, without blocking,
// once the store is stopped.
func (p *prefsStore) send(c prefsCmd) bool {
	select {
	case p.cmds <- c:
		return true
	case <-p.quit:
		return false
	}
}

// get returns the Prefs of sess: the defaults until it changes them, and
// after stop.
func (p *prefsStore) get(sess session.ID) Prefs {
	reply := make(chan Prefs, 1)
	if !p.send(prefsCmd{tag: prefsCmdGet, sess: sess, reply: reply}) {
		return p.defaults
	}
	return <-reply
}

// change applies c to the Prefs of sess. A get that follows it sees the
// change. After stop it does nothing.
func (p *prefsStore) change(sess session.ID, c prefsChange) {
	p.send(prefsCmd{tag: prefsCmdChange, sess: sess, change: c})
}

// stop tells the prefs goroutine to exit.
func (p *prefsStore) stop() {
	defer func() {
		if r := recover(); r != nil { // close of a closed channel
			log.Printf("lab: prefs stopped twice: %v", r)
		}
	}()
	close(p.quit)
}

// wait blocks until the prefs goroutine has exited.
func (p *prefsStore) wait() { p.wg.Wait() }
