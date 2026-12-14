// Package catalogfile serves the packed product catalog to the browser as
// files it may keep for good: each size's file is named for its size and the
// first 16 hex digits of its content's SHA-256, so a catalog that changes
// gets a new name, and no name ever serves another catalog.
package catalogfile

import (
	"log"
	"net/http"
	"strconv"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
)

// Pattern is the route [Handler] serves, under a pane's base.
const Pattern = "GET /catalog/{file}"

// URL returns the URL, under base, of cat's packed catalog of size:
// base/catalog/<size>-<hash>.json. It returns "" for a size cat does not
// offer.
func URL(base string, cat *catalog.Catalog, size int) string {
	p, ok := cat.Packed(size)
	if !ok {
		return ""
	}
	return base + "/catalog/" + name(size, p)
}

// Handler serves [Pattern]: the packed catalog whose name the file is, as
// application/json that a cache may keep for a year without asking again.
// Any other file name gives 404. The body is sent as it is; compressing it is
// left to whatever serves the handler. A failed write is logged, with label
// and the request's path, unless the client has gone.
func Handler(cat *catalog.Catalog, label string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := r.PathValue("file")
		for _, size := range catalog.Sizes {
			p, _ := cat.Packed(size)
			if file != name(size, p) {
				continue
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			if _, err := w.Write(p.Body); err != nil && r.Context().Err() == nil {
				log.Printf("%s %s: %v", label, r.URL.Path, err)
			}
			return
		}
		http.NotFound(w, r)
	})
}

// name returns the file name of p, the packed catalog of size.
func name(size int, p catalog.Packed) string {
	return strconv.Itoa(size) + "-" + p.Hash + ".json"
}
