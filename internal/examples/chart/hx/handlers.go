// Package hx serves the chart in htmx 4, with handlers written on the
// standard library.
package hx

import (
	"errors"
	"net/http"
	"time"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
)

// New returns the chart served at base, over the figures in book.
//
//   - GET / renders the page, with the figures of the book's default range.
//   - GET /series reads the range from the parameters from and to. It
//     answers with the #series script of that range's figures and
//     #range-error emptied out of band, or, when the range must change, 422
//     with the reason alone, which the page puts inside #range-error.
//
// A closed book answers as an open one: its figures never change.
func New(base string, book *sales.Book) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		from, to := book.DefaultRange()
		s, err := book.Range(from, to)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		templ.Handler(Page(base, from.Format(time.DateOnly), to.Format(time.DateOnly), s)).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /series", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		from, to, err := book.ParseRange(q.Get("from"), q.Get("to"))
		var s sales.Series
		if err == nil {
			s, err = book.Range(from, to)
		}
		var re *sales.RangeError
		switch {
		case errors.As(err, &re):
			templ.Handler(Reason(re.Message), templ.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(w, r)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			templ.Handler(Series(s)).ServeHTTP(w, r)
		}
	})
	return mux
}
