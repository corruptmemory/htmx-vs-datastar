// Package ssetest helps test handlers that answer with server-sent events:
// it serves a stream for a while and returns its events, parses a recorded
// stream, offers ResponseWriters on which no stream can start, on which a
// started stream fails at once and on which it fails after some writes, and
// checks that a handler logs a failed stream once.
package ssetest

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// Stream serves a request for path, with method and no body, from h and
// returns the events h sent. The request ends when h returns or once d has
// passed, whichever comes first; Stream then waits for h to return. The
// request's context derives from t's, and Stream is meant for a
// testing/synctest bubble, where d passes as soon as every goroutine in the
// bubble is waiting. Stream fails the test when h's answer is not a
// well-formed event stream.
func Stream(t testing.TB, h http.Handler, method, path string, d time.Duration) []sse.Event {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, method, path, nil))
	}()
	select {
	case <-done:
	case <-time.After(d):
		cancel()
		<-done
	}
	return Parse(t, rec.Body.Bytes())
}

// Parse returns the events in b, the body of an event stream, and fails the
// test when b is not a well-formed one.
func Parse(t testing.TB, b []byte) []sse.Event {
	t.Helper()
	events, err := sse.ParseAll(b)
	if err != nil {
		t.Fatalf("parse event stream: %v", err)
	}
	return events
}

// NoFlush is a ResponseWriter that cannot flush, so no event stream can
// start on it. Wrapping a recorder in it shows how a handler answers when
// its stream cannot start.
type NoFlush struct{ http.ResponseWriter }

// ErrBroken is the error a [FailWrite] answers every write with.
var ErrBroken = errors.New("ssetest: broken pipe")

// FailWrite is a ResponseWriter that flushes but fails every write with
// [ErrBroken], so a stream starts on it and then breaks, as one does when the
// client has gone away.
type FailWrite struct{ http.ResponseWriter }

// Write fails with [ErrBroken].
func (FailWrite) Write([]byte) (int, error) { return 0, ErrBroken }

// Unwrap returns the underlying ResponseWriter, which a
// [http.ResponseController] flushes.
func (f FailWrite) Unwrap() http.ResponseWriter { return f.ResponseWriter }

// FailAfter is a ResponseWriter that flushes, passes its first Writes writes
// through and fails every later write with [ErrBroken], so a stream sends
// that many events and then breaks, as one does when the client goes away
// partway through. Package sse's writer and datastar-go each send an event in
// one write. A FailAfter is for one goroutine.
type FailAfter struct {
	http.ResponseWriter
	// Writes is how many more writes pass through.
	Writes int
}

// Write passes p through while f.Writes is above zero, counting it down, and
// fails with [ErrBroken] once it is zero.
func (f *FailAfter) Write(p []byte) (int, error) {
	if f.Writes <= 0 {
		return 0, ErrBroken
	}
	f.Writes--
	return f.ResponseWriter.Write(p)
}

// Unwrap returns the underlying ResponseWriter, which a
// [http.ResponseController] flushes.
func (f *FailAfter) Unwrap() http.ResponseWriter { return f.ResponseWriter }

// CaptureLog points the standard logger at a buffer until t ends, then
// restores its output and flags. It returns the buffer. Tests that capture
// the standard logger must not run in parallel.
func CaptureLog(t testing.TB) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return &buf
}

// CheckStreamFailure checks how h reports a stream that breaks after it
// started, at its first event: it is [CheckStreamFailureAfter] with n of
// zero, whose writer fails every write as a [FailWrite] does.
func CheckStreamFailure(t *testing.T, h http.Handler, newRequest func(ctx context.Context) *http.Request, want ...string) {
	t.Helper()
	CheckStreamFailureAfter(t, h, 0, newRequest, want...)
}

// CheckStreamFailureAfter checks how h reports a stream that breaks once it
// has sent n events. It serves the request that newRequest makes twice, on a
// [FailAfter] that passes n writes. While the request's context is live, h
// must start an event stream, send n events, log exactly one line, which
// holds every string in want, and return within a minute. With the context
// canceled before the request, h must log nothing: the client has gone,
// which is not a failure. A stream whose events wait on timers needs a
// testing/synctest bubble, where time passes as soon as every goroutine in
// the bubble is waiting. It must not be used in parallel tests.
func CheckStreamFailureAfter(t *testing.T, h http.Handler, n int, newRequest func(ctx context.Context) *http.Request, want ...string) {
	t.Helper()
	buf := CaptureLog(t)

	rec := httptest.NewRecorder()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := newRequest(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(&FailAfter{ResponseWriter: rec, Writes: n}, r)
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		cancel()
		<-done
		t.Error("live context: the handler went on for a minute after its stream broke")
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("live context: Content-Type %q, want text/event-stream: no stream started", got)
	}
	if got := len(Parse(t, rec.Body.Bytes())); got != n {
		t.Errorf("live context: %d events sent before the break, want %d", got, n)
	}
	if lines := strings.Count(buf.String(), "\n"); lines != 1 {
		t.Errorf("live context: log has %d lines, want exactly 1: %q", lines, buf.String())
	}
	for _, w := range want {
		if !strings.Contains(buf.String(), w) {
			t.Errorf("live context: log %q lacks %q", buf.String(), w)
		}
	}

	buf.Reset()
	gone, cancelGone := context.WithCancel(t.Context())
	cancelGone()
	h.ServeHTTP(&FailAfter{ResponseWriter: httptest.NewRecorder(), Writes: n}, newRequest(gone))
	if buf.Len() != 0 {
		t.Errorf("canceled context: log %q, want none", buf.String())
	}
}

// EndsUnaided serves r from h in a goroutine of the testing/synctest bubble
// and waits until every goroutine in the bubble is blocked. It returns the
// recorder, and whether h had returned by then: a handler that waits for
// its request to end has not. The request is canceled before EndsUnaided
// returns, and h has returned by then in any case.
func EndsUnaided(t testing.TB, h http.Handler, r *http.Request) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, r.WithContext(ctx))
	}()
	synctest.Wait()
	select {
	case <-done:
		return rec, true
	default:
	}
	cancel()
	<-done
	return rec, false
}
