package ds

import (
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
)

// New returns active search served at base, over the products of cat, for
// the Datastar column named column, which its log lines name. Both Datastar
// columns serve it: it reads a form's fields and answers HTML, so it needs
// nothing from the Datastar SDK.
//
//   - GET / renders the page, at the default size with an empty field.
//   - GET /search searches cat for the field q at the field size, or at the
//     default size when size is not one cat offers. It answers text/html:
//     the result's rows, then its status line, which Datastar morphs into
//     the elements with their ids.
func New(base string, cat *catalog.Catalog, column string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, column, Page(base, cat.Search("", catalog.DefaultSize)))
	})
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		size, _ := strconv.Atoi(q.Get("size")) // not a number: 0, which is no size offered
		render(w, r, column, Results(cat.Search(q.Get("q"), size)))
	})
	return mux
}

// render answers r with c as HTML. A failed write is logged with the
// column's name, unless the client has gone.
func render(w http.ResponseWriter, r *http.Request, column string, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("serversearch %s %s: %v", column, r.URL.Path, err)
	}
}
