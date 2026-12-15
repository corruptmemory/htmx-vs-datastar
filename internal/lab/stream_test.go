package lab

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// flushRecorder is a ResponseWriter for a stream under test. Each Flush hands
// the bytes written since the previous one to the test through flushes, so
// the test reads them in an order the race detector sees. A Flush waits while
// flushes is full. Write number stallAt, counting from 1, first waits for
// stall, as a write does when the client stops reading.
type flushRecorder struct {
	header  http.Header
	pending []byte
	flushes chan []byte
	writes  int
	stallAt int
	stall   time.Duration
}

func (f *flushRecorder) Header() http.Header { return f.header }

func (f *flushRecorder) WriteHeader(int) {}

func (f *flushRecorder) Write(p []byte) (int, error) {
	f.writes++
	if f.writes == f.stallAt {
		time.Sleep(f.stall)
	}
	f.pending = append(f.pending, p...)
	return len(p), nil
}

func (f *flushRecorder) Flush() {
	f.flushes <- f.pending
	f.pending = nil
}

// openedStream is a lab stream under test, served on its own goroutine.
type openedStream struct {
	rec   *flushRecorder
	end   context.CancelFunc // ends the request
	done  chan struct{}      // closed when the handler returns
	split sse.Splitter
}

// openStream starts GET /lab/stream/demo for sess, with room for buffer
// flushes the test has not read. The stream is ended, and its handler waited
// for, when the test ends.
func openStream(t *testing.T, tl *testLab, sess session.ID, buffer int) *openedStream {
	return startStream(t, tl, sess, &flushRecorder{header: http.Header{}, flushes: make(chan []byte, buffer)})
}

// startStream is openStream with the stream's writer given.
func startStream(t *testing.T, tl *testLab, sess session.ID, rec *flushRecorder) *openedStream {
	ctx, end := context.WithCancel(t.Context())
	s := &openedStream{rec: rec, end: end, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		tl.router.ServeHTTP(s.rec, newRequest(ctx, http.MethodGet, "/lab/stream/demo", nil, sess))
	}()
	t.Cleanup(func() {
		end()
		s.drain()
	})
	return s
}

// flushed returns the events completed by each flush since the last call, one
// slice per flush, without waiting. Call it after synctest.Wait.
func (s *openedStream) flushed() [][]sse.Event {
	var out [][]sse.Event
	for {
		select {
		case b := <-s.rec.flushes:
			out = append(out, s.split.Feed(b))
		default:
			return out
		}
	}
}

// events returns the events flushed since the last call, without waiting.
// Call it after synctest.Wait.
func (s *openedStream) events() []sse.Event {
	return slices.Concat(s.flushed()...)
}

// drain reads events until the handler returns, and returns them.
func (s *openedStream) drain() []sse.Event {
	var out []sse.Event
	for {
		select {
		case b := <-s.rec.flushes:
			out = append(out, s.split.Feed(b)...)
		case <-s.done:
			return append(out, s.events()...)
		}
	}
}

// stateOf is the data of a state event whose server state is a fakeState
// snapshot.
type stateOf struct {
	Column Column `json:"column"`
	Server struct {
		N int `json:"n"`
	} `json:"server"`
}

func decodeState(t *testing.T, ev sse.Event) stateOf {
	t.Helper()
	var s stateOf
	if err := json.Unmarshal([]byte(ev.Data), &s); err != nil {
		t.Fatalf("state event data %q: %v", ev.Data, err)
	}
	return s
}

func decodeWire(t *testing.T, ev sse.Event) inspect.Entry {
	t.Helper()
	var e inspect.Entry
	if err := json.Unmarshal([]byte(ev.Data), &e); err != nil {
		t.Fatalf("wire event data %q: %v", ev.Data, err)
	}
	return e
}

// addEntry stores an exchange entry for sess and column col of "demo".
func addEntry(tl *testLab, sess session.ID, col Column) {
	tl.store.Add(inspect.Entry{
		Session: sess,
		Pane:    inspect.Pane{Example: "demo", Column: string(col)},
		Kind:    inspect.KindExchange,
		Path:    "/x/demo/" + string(col) + "/",
	})
}

func TestLabStreamReplaysRecent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tl := newTestLab(t, Config{}, nil)
		addEntry(tl, sess1, DSRaw) // Seq 1
		addEntry(tl, sess2, DSSDK) // Seq 2, another session's
		addEntry(tl, sess1, HTMX)  // Seq 3
		addEntry(tl, sess1, DSSDK) // Seq 4

		s := openStream(t, tl, sess1, 1024)
		synctest.Wait()
		evs := s.events()
		if len(evs) != 7 {
			t.Fatalf("got %d events on connect, want 3 state, 3 wire and replayed", len(evs))
		}
		for i, col := range Columns {
			if evs[i].Name != "state" {
				t.Fatalf("event %d is %q, want state", i, evs[i].Name)
			}
			if got := decodeState(t, evs[i]); got.Column != col || got.Server.N != 0 {
				t.Errorf("state event %d = %+v, want column %s with its snapshot", i, got, col)
			}
		}
		wantWire := []struct {
			seq uint64
			col Column
		}{{1, DSRaw}, {3, HTMX}, {4, DSSDK}}
		for i, w := range wantWire {
			ev := evs[3+i]
			if ev.Name != "wire" {
				t.Fatalf("event %d is %q, want wire", 3+i, ev.Name)
			}
			if e := decodeWire(t, ev); e.Seq != w.seq || e.Pane.Column != string(w.col) {
				t.Errorf("wire event %d = seq %d, %s; want seq %d, %s", i, e.Seq, e.Pane.Column, w.seq, w.col)
			}
		}
		if ev := evs[6]; ev.Name != "replayed" || ev.Data != "4" {
			t.Errorf("event 6 = %+v, want replayed with data 4", ev)
		}

		addEntry(tl, sess1, HTMX) // Seq 5
		addEntry(tl, sess2, HTMX) // Seq 6, another session's
		synctest.Wait()
		evs = s.events()
		if len(evs) != 1 || evs[0].Name != "wire" || decodeWire(t, evs[0]).Seq != 5 {
			t.Errorf("live events = %+v, want one wire event with seq 5", evs)
		}
	})
}

func TestLabStreamReplayed(t *testing.T) {
	tests := []struct {
		name string
		kept []session.ID // the session of each entry added before the stream opens
		want string       // the replayed event's data
		wire int          // the wire events replayed
	}{
		{"nothing kept", nil, "0", 0},
		{"only another session's", []session.ID{sess2, sess2}, "0", 0},
		{"entries kept", []session.ID{sess1, sess2, sess1, sess2}, "3", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tl := newTestLab(t, Config{}, nil)
				for _, sess := range tt.kept {
					addEntry(tl, sess, HTMX)
				}
				s := openStream(t, tl, sess1, 1024)
				synctest.Wait()
				var names []string
				for _, ev := range s.events() {
					names = append(names, ev.Name)
					if ev.Name == "replayed" && ev.Data != tt.want {
						t.Errorf("replayed event data = %q, want %q", ev.Data, tt.want)
					}
				}
				want := []string{"state", "state", "state"}
				for range tt.wire {
					want = append(want, "wire")
				}
				want = append(want, "replayed")
				if !slices.Equal(names, want) {
					t.Fatalf("events on connect = %v, want %v", names, want)
				}

				addEntry(tl, sess1, DSRaw)
				synctest.Wait()
				evs := s.events()
				wantSeq := uint64(len(tt.kept) + 1)
				if len(evs) != 1 || evs[0].Name != "wire" || decodeWire(t, evs[0]).Seq != wantSeq {
					t.Errorf("live events = %+v, want one wire event with seq %d", evs, wantSeq)
				}
			})
		})
	}
}

func TestLabStreamThrottlesState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tl := newTestLab(t, Config{}, nil)
		start := time.Now()
		s := openStream(t, tl, sess1, 1024)
		synctest.Wait()

		// sent holds, per column, the snapshot each state event carried.
		sent := map[Column][]int{}
		collect := func() {
			synctest.Wait()
			for _, ev := range s.events() {
				if ev.Name == "state" {
					st := decodeState(t, ev)
					sent[st.Column] = append(sent[st.Column], st.Server.N)
				}
			}
		}
		check := func(when string, want []int) {
			t.Helper()
			collect()
			if got := sent[DSSDK]; !slices.Equal(got, want) {
				t.Errorf("%s: ds-sdk state events carried %v, want %v", when, got, want)
			}
		}

		sdk := tl.states[DSSDK]
		for i := range 10 { // at +0, +5ms, … +45ms
			if i > 0 {
				time.Sleep(5 * time.Millisecond)
			}
			sdk.change()
		}
		time.Sleep(99*time.Millisecond - time.Since(start))
		check("at +99ms", []int{0})
		time.Sleep(time.Millisecond)
		check("at +100ms", []int{0, 10})
		time.Sleep(50 * time.Millisecond)
		check("at +150ms", []int{0, 10})

		time.Sleep(300*time.Millisecond - time.Since(start))
		sdk.change()
		check("on a change at +300ms", []int{0, 10, 11})

		for _, col := range []Column{DSRaw, HTMX} {
			if got := sent[col]; !slices.Equal(got, []int{0}) {
				t.Errorf("%s state events carried %v, want only the one on connect", col, got)
			}
		}
	})
}

func TestLabStreamEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(tl *testLab, s *openedStream)
	}{
		{"request ends", func(_ *testLab, s *openedStream) { s.end() }},
		{"lab closes", func(tl *testLab, _ *openedStream) { tl.lab.Close() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tl := newTestLab(t, Config{}, nil)
				s := openStream(t, tl, sess1, 1024)
				synctest.Wait()
				for _, col := range Columns {
					if n := tl.states[col].watches(); n != 1 {
						t.Fatalf("%s has %d watches while the stream is open, want 1", col, n)
					}
				}
				tt.end(tl, s)
				synctest.Wait()
				select {
				case <-s.done:
				default:
					t.Fatalf("the stream is still open")
				}
				for _, col := range Columns {
					if n := tl.states[col].watches(); n != 0 {
						t.Errorf("%s has %d watches after the stream ended, want 0", col, n)
					}
				}
			})
		})
	}
}

func TestLabStreamEndsWhenDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tl := newTestLab(t, Config{}, nil)
		// Room for the header flush, the three state events and the replayed
		// event: the stream's next flush waits for the test, as a slow
		// browser would make it.
		s := openStream(t, tl, sess1, 5)
		synctest.Wait()
		addEntry(tl, sess1, HTMX)
		synctest.Wait() // the stream holds entry 1, waiting to flush it
		// The first SubscriberBuffer fill the subscriber's buffer; the next
		// drops it.
		for range inspect.SubscriberBuffer + 1 {
			addEntry(tl, sess1, HTMX)
		}
		synctest.Wait() // the store has handled the last Add, not only taken it
		evs := s.drain()
		wire := 0
		for _, ev := range evs {
			if ev.Name == "wire" {
				wire++
			}
		}
		if want := inspect.SubscriberBuffer + 1; wire != want {
			t.Errorf("stream sent %d wire events before it ended, want %d", wire, want)
		}
		for _, col := range Columns {
			if n := tl.states[col].watches(); n != 0 {
				t.Errorf("%s has %d watches after the stream ended, want 0", col, n)
			}
		}
	})
}

// TestLabStreamKeepsUp adds 1,000 entries at 180 a second, three panes at 60
// each, to a lab stream one of whose writes waits 2 s. The entries that come
// meanwhile fit the subscriber's buffer, so the stream is not dropped, and
// they go out together once the write is done.
func TestLabStreamKeepsUp(t *testing.T) {
	const (
		total = 1000
		rate  = 180 // entries a second
		stall = 2 * time.Second
	)
	tests := []struct {
		name    string
		stallAt int
	}{
		// The first state event: the entries that come meanwhile are
		// replayed.
		{"first write", 1},
		// The first wire event, after the three state events and the
		// replayed event of an empty replay: they wait on the subscriber's
		// channel.
		{"first live write", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tl := newTestLabKeeping(t, Config{}, nil, total)
				s := startStream(t, tl, sess1, &flushRecorder{
					header:  http.Header{},
					flushes: make(chan []byte, 2*total),
					stallAt: tt.stallAt,
					stall:   stall,
				})
				synctest.Wait()
				for i := range total {
					addEntry(tl, sess1, Columns[i%len(Columns)])
					time.Sleep(time.Second / rate)
				}
				synctest.Wait()
				select {
				case <-s.done:
					t.Fatal("the stream ended before the test did")
				default:
				}
				var seqs []uint64
				most := 0 // the most wire events in one flush
				for _, evs := range s.flushed() {
					n := 0
					for _, ev := range evs {
						if ev.Name == "wire" {
							seqs = append(seqs, decodeWire(t, ev).Seq)
							n++
						}
					}
					most = max(most, n)
				}
				want := make([]uint64, total)
				for i := range want {
					want[i] = uint64(i + 1)
				}
				if !slices.Equal(seqs, want) {
					t.Errorf("client got %d wire events, Seq %v…; want Seq 1 to %d in order", len(seqs), seqs[:min(len(seqs), 10)], total)
				}
				if waited := int(stall.Seconds() * rate); most < waited {
					t.Errorf("at most %d wire events came in one flush; want the %d that waited in one", most, waited)
				}
			})
		})
	}
}
