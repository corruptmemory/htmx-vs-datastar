// Package dsraw serves the live dashboard in Datastar, with handlers written
// on the standard library and a small shared package of Datastar framing.
package dsraw

import (
	"log"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/ds"
)

// New returns the dashboard served at base, showing the cards of feed:
//
//   - GET / renders the page.
//   - GET /stream sends a patch of every card's current state, then a patch
//     of each card that feed updates, until the request ends or feed is
//     closed.
func New(base string, feed *metrics.Feed) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		templ.Handler(ds.Page(base, feed.Cards())).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		updates, stop := feed.Subscribe()
		defer stop()
		stream, err := dsraw.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Read after subscribing: an update in between arrives twice, and
		// morphing the same card again changes nothing.
		html, err := dsraw.RenderString(r.Context(), ds.Cards(feed.Cards()))
		if err != nil {
			logStream(r, err)
			return
		}
		if err := stream.PatchElements(html, dsraw.Patch{}); err != nil {
			logStream(r, err)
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
				html, err := dsraw.RenderString(r.Context(), ds.Card(c))
				if err != nil {
					logStream(r, err)
					return
				}
				// Patches the element with the card's id, morphing it.
				if err := stream.PatchElements(html, dsraw.Patch{}); err != nil {
					logStream(r, err)
					return
				}
			}
		}
	})
	return mux
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("dashboard ds-raw %s: stream: %v", r.URL.Path, err)
	}
}
