// Package hx serves the live dashboard in htmx 4, with handlers written on
// the standard library and a small shared server-sent events writer.
package hx

import (
	"net/http"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// New returns the dashboard served at base, showing the cards of feed:
//
//   - GET / renders the page.
//   - GET /stream sends a message with every card's current state, then a
//     message for each card that feed updates, until the request ends.
func New(base string, feed *metrics.Feed) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		templ.Handler(Page(base, feed.Cards())).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		updates, stop := feed.Subscribe()
		defer stop()
		stream, err := sse.NewWriter(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Read after subscribing: an update in between arrives twice, and
		// morphing the same card again changes nothing.
		var snapshot strings.Builder
		if err := Updates(feed.Cards()).Render(r.Context(), &snapshot); err != nil {
			return
		}
		if err := stream.Send(sse.Event{Data: snapshot.String()}); err != nil {
			return
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case c, ok := <-updates:
				if !ok {
					return
				}
				var html strings.Builder
				if err := Update(c).Render(r.Context(), &html); err != nil {
					return
				}
				// An unnamed message is swapped: htmx takes the card out
				// of band and morphs it into the card with its id.
				if err := stream.Send(sse.Event{Data: html.String()}); err != nil {
					return
				}
			}
		}
	})
	return mux
}
