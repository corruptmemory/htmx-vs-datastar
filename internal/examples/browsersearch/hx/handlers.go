// Package hx serves active search in the browser in htmx 4, with handlers
// written on the standard library.
package hx

import (
	"log"
	"net/http"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfile"
)

// label names the column in the handler's log lines.
const label = "browsersearch htmx"

// New returns active search in the browser served at base, over the products
// of cat.
//
//   - GET / renders the page, which names each size's catalog URL.
//   - GET /catalog/{file} serves the packed catalog the file names
//     ([catalogfile.Handler]).
func New(base string, cat *catalog.Catalog) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := Page(base, cat).Render(r.Context(), w); err != nil && r.Context().Err() == nil {
			log.Printf("%s %s: %v", label, r.URL.Path, err)
		}
	})
	mux.Handle(catalogfile.Pattern, catalogfile.Handler(cat, label))
	return mux
}
