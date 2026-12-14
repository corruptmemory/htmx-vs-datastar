package dssdk

import (
	"log"
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/ds"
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
//     n-th, as events: the rows appended to the category's rows, then its
//     count line and the line that asks for the rows after them, each
//     morphed by its id. Once the category's last row is shown, that line
//     is removed instead. A category without a tab is answered 404, and
//     an offset that is not a whole number from 0 to the category's total
//     400.
func New(base string, cat *catalog.Catalog) http.Handler {
	categories := cat.Categories()[:tabs]
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		panels := make([]ds.Panel, tabs)
		for i, c := range categories {
			panels[i].Category = c
		}
		panels[0].Products, panels[0].Total, _ = cat.Page(panels[0].Category, 0, pageSize)
		render(w, r, ds.Page(base, panels))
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
		sse := datastar.NewSSE(w, r)
		id, shown := ds.ID(category), offset+len(products)
		var err error
		if len(products) > 0 {
			err = sse.PatchElementTempl(ds.Rows(products), datastar.WithSelectorID(id+"-rows"), datastar.WithModeAppend())
		}
		if err == nil && shown < total {
			err = sse.PatchElementTempl(templ.Join(ds.Count(category, shown, total), ds.More(base, category, shown)))
		} else if err == nil {
			err = sse.PatchElementTempl(ds.Count(category, shown, total))
			if err == nil {
				err = sse.RemoveElementByID(id + "-more")
			}
		}
		logStream(r, err)
	})
	return mux
}

// render answers r with c as HTML. A failed write is logged, unless the
// client has gone.
func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil && r.Context().Err() == nil {
		log.Printf("scrolltabs ds-sdk %s: %v", r.URL.Path, err)
	}
}

// logStream logs err, a failure to write to r's event stream, unless err is
// nil or r's context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("scrolltabs ds-sdk %s: stream: %v", r.URL.Path, err)
	}
}
