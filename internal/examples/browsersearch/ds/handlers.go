package ds

import (
	"log"
	"net/http"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfile"
)

// New returns active search in the browser served at base, over the products
// of cat, for the Datastar column named column, which its log lines name.
// Both Datastar columns serve it: it reads no signal and sends no event, so
// it needs nothing from the Datastar SDK.
//
//   - GET / renders the page, which names each size's catalog URL.
//   - GET /catalog/{file} serves the packed catalog the file names
//     ([catalogfile.Handler]).
func New(base string, cat *catalog.Catalog, column string) http.Handler {
	label := "browsersearch " + column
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
