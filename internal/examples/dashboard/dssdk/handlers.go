// Package dssdk serves the live dashboard in Datastar, with handlers written
// on the Datastar Go SDK.
package dssdk

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/ds"
)

// New returns the dashboard served at base, showing the cards of feed:
//
//   - GET / renders the page.
//   - GET /stream sends a patch of every card's current state, then a patch
//     of each card that feed updates, until the request ends.
func New(base string, feed *metrics.Feed) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		templ.Handler(ds.Page(base, feed.Cards())).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		updates, stop := feed.Subscribe()
		defer stop()
		sse := datastar.NewSSE(w, r)
		// Read after subscribing: an update in between arrives twice, and
		// morphing the same card again changes nothing.
		if err := sse.PatchElementTempl(ds.Cards(feed.Cards())); err != nil {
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
				// Patches the element with the card's id, morphing it.
				if err := sse.PatchElementTempl(ds.Card(c)); err != nil {
					return
				}
			}
		}
	})
	return mux
}
