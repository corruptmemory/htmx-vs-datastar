package lab

import (
	"net/http"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
)

// latency returns middleware that holds each request for the delay delayOf
// gives it, timed on clk, before calling the next handler. A delay of zero
// or less calls it at once. When the request ends during the wait, the next
// handler is never called. An event stream is delayed only at its start.
func latency(clk clock.Clock, delayOf func(*http.Request) time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if d := delayOf(r); d > 0 {
				t := clk.NewTimer(d)
				select {
				case <-t.C:
				case <-r.Context().Done():
					t.Stop()
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
