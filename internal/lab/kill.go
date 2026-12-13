package lab

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// ErrKilled is the cause of the context of a pane request ended by
// POST /lab/kill/{slug}. A handler can read it with [context.Cause].
var ErrKilled = errors.New("lab: killed from the comparison page")

// postKill serves POST /lab/kill/{slug}: it ends every open pane request of
// the session and example, and answers {"killed": n} with how many it ended.
// The lab stream is not a pane request and stays open.
func (l *Lab) postKill(w http.ResponseWriter, r *http.Request) {
	ex, ok := l.exampleOf(w, r)
	if !ok {
		return
	}
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	n := l.kills.kill(killKey{sess, ex.Slug})
	w.Header().Set("Content-Type", "application/json")
	// An error here means the client has gone; there is no one to tell.
	_ = json.NewEncoder(w).Encode(struct {
		Killed int `json:"killed"`
	}{n})
}

// killKey names the pane requests one kill ends: those of one session in
// one example.
type killKey struct {
	sess    session.ID
	example string
}

// killSwitch returns middleware that lets a kill of example end each
// request it serves. The next handler sees a context that a kill cancels
// with the cause [ErrKilled]. When the handler returns from a killed
// request, the middleware panics with [http.ErrAbortHandler], so the server
// resets the response as a dropped connection would.
func (k *killRegistry) killSwitch(example string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithCancelCause(r.Context())
			defer cancel(nil)
			key := killKey{session.From(r.Context()), example}
			id := k.register(key, cancel)
			defer k.unregister(key, id)
			next.ServeHTTP(w, r.WithContext(ctx))
			if errors.Is(context.Cause(ctx), ErrKilled) {
				panic(http.ErrAbortHandler)
			}
		})
	}
}

// killRegistry keeps the cancel function of every open pane request, by
// session and example. Its state belongs to one goroutine; every method is
// safe to call from any goroutine.
type killRegistry struct {
	cmds chan killCmd
	quit chan struct{} // closed by stop
	wg   sync.WaitGroup
}

type killTag int

const (
	killCmdRegister killTag = iota
	killCmdUnregister
	killCmdKill
)

// killCmd is one request to the registry's goroutine. Each field is used by
// the commands named beside it.
type killCmd struct {
	tag    killTag
	key    killKey
	cancel context.CancelCauseFunc // killCmdRegister
	id     uint64                  // killCmdUnregister
	ids    chan uint64             // killCmdRegister
	killed chan int                // killCmdKill
}

// newKillRegistry starts an empty killRegistry.
func newKillRegistry() *killRegistry {
	k := &killRegistry{cmds: make(chan killCmd), quit: make(chan struct{})}
	k.wg.Add(1)
	go k.run()
	return k
}

// run owns the open requests. It exits as soon as stop is called,
// abandoning any command not yet taken.
func (k *killRegistry) run() {
	defer k.wg.Done()
	var nextID uint64
	open := map[killKey]map[uint64]context.CancelCauseFunc{}
	for {
		select {
		case <-k.quit:
			return
		case c := <-k.cmds:
			switch c.tag {
			case killCmdRegister:
				nextID++
				if open[c.key] == nil {
					open[c.key] = map[uint64]context.CancelCauseFunc{}
				}
				open[c.key][nextID] = c.cancel
				c.ids <- nextID
			case killCmdUnregister:
				delete(open[c.key], c.id)
				if len(open[c.key]) == 0 {
					delete(open, c.key)
				}
			case killCmdKill:
				for _, cancel := range open[c.key] {
					cancel(ErrKilled)
				}
				c.killed <- len(open[c.key])
				delete(open, c.key)
			}
		}
	}
}

// send hands c to the registry's goroutine. It reports false, without
// blocking, once the registry is stopped.
func (k *killRegistry) send(c killCmd) bool {
	select {
	case k.cmds <- c:
		return true
	case <-k.quit:
		return false
	}
}

// register records cancel as ending an open request under key and returns
// the request's id. After stop it records nothing and returns 0.
func (k *killRegistry) register(key killKey, cancel context.CancelCauseFunc) uint64 {
	ids := make(chan uint64, 1)
	if !k.send(killCmd{tag: killCmdRegister, key: key, cancel: cancel, ids: ids}) {
		return 0
	}
	return <-ids
}

// unregister forgets the request id under key, if it is still recorded.
func (k *killRegistry) unregister(key killKey, id uint64) {
	k.send(killCmd{tag: killCmdUnregister, key: key, id: id})
}

// kill cancels every request recorded under key with the cause [ErrKilled],
// forgets them and returns how many there were. After stop it returns 0.
func (k *killRegistry) kill(key killKey) int {
	killed := make(chan int, 1)
	if !k.send(killCmd{tag: killCmdKill, key: key, killed: killed}) {
		return 0
	}
	return <-killed
}

// stop tells the registry's goroutine to exit.
func (k *killRegistry) stop() {
	defer func() {
		if r := recover(); r != nil { // close of a closed channel
			log.Printf("lab: kill registry stopped twice: %v", r)
		}
	}()
	close(k.quit)
}

// wait blocks until the registry's goroutine has exited.
func (k *killRegistry) wait() { k.wg.Wait() }
