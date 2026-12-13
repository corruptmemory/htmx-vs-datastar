// Package ssetest helps test handlers that answer with server-sent events:
// it serves a stream for a while and returns its events, parses a recorded
// stream, and offers a ResponseWriter on which no stream can start.
package ssetest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
