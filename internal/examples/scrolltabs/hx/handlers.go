package hx

import (
	"log"
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
)

// tabs is the number of tabs, one for each of the catalog's first
// categories.
const tabs = 4

// pageSize is the number of rows a load brings.
const pageSize = 25

// New returns infinite scroll and lazy tabs served at base, over the
// products of cat.
//
//   - GET / renders the page: a tab for each of cat's first four
//     categories, the first selected and showing its first rows.
//   - GET /rows/{category}?offset=n answers the category's rows from the
//     n-th, as HTML that takes the place of the row that asked: the rows,
//     the row that asks for the rows after them unless the category's last
//     row is among them, and the count line, out of band. A category
//     without a tab is answered 404, and an offset that is not a whole
//     number from 0 to the category's total 400.
func New(base string, cat *catalog.Catalog) http.Handler {
	categories := cat.Categories()[:tabs]
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		panels := make([]Panel, tabs)
		for i, c := range categories {
			panels[i].Category = c
		}
		panels[0].Products, panels[0].Total, _ = cat.Page(panels[0].Category, 0, pageSize)
		render(w, r, Page(base, panels))
	})
	mux.HandleFunc("GET /rows/{category}", func(w http.ResponseWriter, r *http.Request) {
		category := r.PathValue("category")
		if !slices.Contains(categories, category) {
			http.Error(w, "no such tab", http.StatusNotFound)
			return
		}
		offset, bad := strconv.Atoi(r.URL.Query().Get("offset"))
		products, total, _ := cat.Page(category, offset, pageSize)
		if bad != nil || offset < 0 || offset > total {
			http.Error(w, "offset must be a whole number from 0 to "+strconv.Itoa(total), http.StatusBadRequest)
			return
		}
		render(w, r, Rows(base, category, offset, products, total))
	})
	return mux
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("scrolltabs htmx %s: %v", r.URL.Path, err)
	}
}
