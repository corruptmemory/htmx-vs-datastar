// Package handlers holds the app's HTTP handlers.
package handlers

import (
	"fmt"
	"net/http"
	"time"
)

// Ping returns a handler that answers with the current time, for a quick liveness check.
func Ping() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		now := time.Now().UTC().Format(time.RFC3339)
		_, _ = fmt.Fprintf(w, "<code>pong %s</code>", now)
	}
}
