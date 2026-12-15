package lab

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// stateInterval is the least time between two state events for one column.
const stateInterval = 100 * time.Millisecond

// stateData is the data of a state event.
type stateData struct {
	Column Column `json:"column"`
	Server any    `json:"server"`
}

// serveStream serves GET /lab/stream/{slug}, the event stream that feeds a
// comparison page's wire and state panels for the session.
//
// On connect it sends a "state" event for each column, in [Columns] order,
// then the replay: a "wire" event for each wire entry the store keeps for
// the session and example, oldest first, and a "replayed" event, whose data
// is the Seq of the last entry replayed, or 0 when none was. Then, live, it
// sends a wire event for each new entry and a state event when a column's
// state changes; every wire event after the replayed one is live, and its
// entry's Seq is above the replayed one's. A wire event's data is an
// [inspect.Entry] as JSON; a state event's is
// {"column": "<column>", "server": <the column's Snapshot>}. A column's state
// events are at least 100ms apart: a change that comes sooner waits for the
// interval to pass, and its event carries the snapshot taken when it is
// sent.
//
// The replay, its replayed event included, goes in one write, and so do the
// live entries waiting when the stream turns to them, so a stream that falls
// behind catches up in one flush. The stream ends when the request ends,
// when the store drops it for falling [inspect.SubscriberBuffer] entries
// behind, or when the lab closes; the browser's EventSource then reconnects
// and gets the replay again. On return it ends its watches and its
// subscription.
func (l *Lab) serveStream(w http.ResponseWriter, r *http.Request) {
	ex, ok := l.exampleOf(w, r)
	if !ok {
		return
	}
	sess, ok := sessionOf(w, r)
	if !ok {
		return
	}
	// Subscribing before Recent, and watching before Snapshot, leaves no
	// gap between what is replayed and what follows live.
	entries, unsubscribe := l.store.Subscribe(sess, ex.Slug)
	defer unsubscribe()
	watch := watchColumns(r.Context(), ex, sess)
	defer watch.release()
	sw, err := sse.NewWriter(w, r)
	if err != nil {
		http.Error(w, "cannot stream: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s := &labStream{lab: l, ex: ex, sess: sess, sw: sw, cols: make([]columnThrottle, len(Columns))}
	s.run(r.Context(), entries, watch.changed)
}

// labStream is one open lab stream.
type labStream struct {
	lab  *Lab
	ex   Example
	sess session.ID
	sw   *sse.Writer
	cols []columnThrottle // by index in Columns
}

// columnThrottle is when one column's last state event went, and whether a
// change waits for the interval to pass.
type columnThrottle struct {
	sent    time.Time
	pending bool
}

// run sends the stream until ctx ends, entries closes, the lab closes or a
// send fails.
func (s *labStream) run(ctx context.Context, entries <-chan inspect.Entry, changed <-chan int) {
	for i := range Columns {
		if s.sendState(i) != nil {
			return
		}
	}
	last, ok := s.sendReplay()
	if !ok {
		return
	}
	due := s.lab.clk.NewTimer(stateInterval) // fires when a pending column falls due
	due.Stop()
	defer due.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-s.lab.quit:
			return
		case e, ok := <-entries:
			if !ok {
				return
			}
			// Entries already replayed are left out.
			batch, open := waiting(e, entries)
			batch = slices.DeleteFunc(batch, func(e inspect.Entry) bool { return e.Seq <= last })
			if err = s.sendWire(batch); err == nil && !open {
				return
			}
		case i := <-changed:
			err = s.changed(i)
			s.arm(due)
		case <-due.C:
			err = s.sendDue()
			s.arm(due)
		}
		if err != nil {
			return
		}
	}
}

// sendReplay sends the replay in one write: a wire event for each entry the
// store keeps for the session and example, then the replayed event. It
// returns the Seq of the last entry replayed, 0 when none was, and false
// when the send failed.
func (s *labStream) sendReplay() (last uint64, ok bool) {
	replay := s.lab.store.Recent(s.sess, s.ex.Slug)
	if len(replay) > 0 {
		last = replay[len(replay)-1].Seq
	}
	events, err := wireEvents(s.ex.Slug, replay)
	if err != nil {
		return 0, false
	}
	events = append(events, sse.Event{Name: "replayed", Data: strconv.FormatUint(last, 10)})
	return last, s.sw.Send(events...) == nil
}

// changed handles a change to column i's state: its state event goes now
// when the column's last one is at least stateInterval old, and otherwise
// waits until it is.
func (s *labStream) changed(i int) error {
	c := &s.cols[i]
	if c.pending {
		return nil
	}
	if s.lab.clk.Now().Sub(c.sent) >= stateInterval {
		return s.sendState(i)
	}
	c.pending = true
	return nil
}

// sendDue sends the state event of each pending column whose interval has
// passed.
func (s *labStream) sendDue() error {
	now := s.lab.clk.Now()
	for i, c := range s.cols {
		if c.pending && now.Sub(c.sent) >= stateInterval {
			if err := s.sendState(i); err != nil {
				return err
			}
		}
	}
	return nil
}

// arm sets due to fire when the first pending column falls due, or stops it
// when no column is pending.
func (s *labStream) arm(due *time.Timer) {
	var next time.Time
	for _, c := range s.cols {
		if at := c.sent.Add(stateInterval); c.pending && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	if next.IsZero() {
		due.Stop()
		return
	}
	due.Reset(next.Sub(s.lab.clk.Now()))
}

// sendState sends a state event with column i's snapshot, taken now.
func (s *labStream) sendState(i int) error {
	col := Columns[i]
	data, err := json.Marshal(stateData{Column: col, Server: s.ex.Impls[col].State.Snapshot(s.sess)})
	if err != nil {
		log.Printf("lab: state of %s/%s: %v", s.ex.Slug, col, err)
		return err
	}
	s.cols[i] = columnThrottle{sent: s.lab.clk.Now()}
	return s.sw.Send(sse.Event{Name: "state", Data: string(data)})
}

// sendWire sends a wire event for each entry of batch, in one write. It
// sends nothing for an empty batch.
func (s *labStream) sendWire(batch []inspect.Entry) error {
	if len(batch) == 0 {
		return nil
	}
	events, err := wireEvents(s.ex.Slug, batch)
	if err != nil {
		return err
	}
	return s.sw.Send(events...)
}

// wireEvents returns a wire event for each entry of batch, entries of
// example slug. It logs an entry that cannot be encoded, and returns its
// error.
func wireEvents(slug string, batch []inspect.Entry) ([]sse.Event, error) {
	events := make([]sse.Event, len(batch))
	for i, e := range batch {
		data, err := json.Marshal(e)
		if err != nil {
			log.Printf("lab: wire entry %d of %s: %v", e.Seq, slug, err)
			return nil, err
		}
		events[i] = sse.Event{Name: "wire", Data: string(data)}
	}
	return events, nil
}

// waiting returns e and every entry waiting behind it on entries, in order,
// and false when entries has closed.
func waiting(e inspect.Entry, entries <-chan inspect.Entry) ([]inspect.Entry, bool) {
	batch := []inspect.Entry{e}
	for {
		select {
		case e, ok := <-entries:
			if !ok {
				return batch, false
			}
			batch = append(batch, e)
		default:
			return batch, true
		}
	}
}

// columnWatch merges the change notices of every column of an example, for
// one session, into one channel.
type columnWatch struct {
	changed chan int // receives the index in Columns of a changed column
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stops   []func()
}

// watchColumns watches the state of sess in every column of ex until ctx
// ends or release is called.
func watchColumns(ctx context.Context, ex Example, sess session.ID) *columnWatch {
	ctx, cancel := context.WithCancel(ctx)
	w := &columnWatch{changed: make(chan int), cancel: cancel}
	for i, col := range Columns {
		notices, stop := ex.Impls[col].State.Watch(sess)
		w.stops = append(w.stops, stop)
		w.wg.Go(func() { forwardChanges(ctx, i, notices, w.changed) })
	}
	return w
}

// release stops forwarding, waits for the goroutines that forward, and ends
// each column's watch.
func (w *columnWatch) release() {
	w.cancel()
	w.wg.Wait()
	for _, stop := range w.stops {
		stop()
	}
}

// forwardChanges sends i to changed for each notice on notices, until ctx
// ends or notices closes.
func forwardChanges(ctx context.Context, i int, notices <-chan struct{}, changed chan<- int) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-notices:
			if !ok {
				return
			}
			select {
			case changed <- i:
			case <-ctx.Done():
				return
			}
		}
	}
}
