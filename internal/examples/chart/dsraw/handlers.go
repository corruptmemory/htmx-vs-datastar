// Package dsraw serves the chart in Datastar, with handlers written on the
// standard library and a small shared package of Datastar framing.
package dsraw

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	"github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/ds"
)

// New returns the chart served at base, over the figures in book.
//
//   - GET / renders the page, with the figures of the book's default range
//     in its signals.
//   - GET /series reads the range from the signals from and to, which are
//     answered 400 when malformed. It answers application/json, which
//     Datastar patches into the signals: the figures of that range in
//     _series and an empty _error, or, when the range must change, the
//     reason in _error alone, which #range-error shows.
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
		templ.Handler(ds.Page(base, ds.PageSignals(from, to, s))).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /series", func(w http.ResponseWriter, r *http.Request) {
		var sig ds.Signals
		if err := dsraw.ReadSignals(r, &sig); err != nil {
			http.Error(w, "bad signals: "+err.Error(), http.StatusBadRequest)
			return
		}
		from, to, err := book.ParseRange(sig.From, sig.To)
		var s sales.Series
		if err == nil {
			s, err = book.Range(from, to)
		}
		var re *sales.RangeError
		if err != nil && !errors.As(err, &re) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		answer := ds.SeriesSignals(s)
		if re != nil {
			answer = ds.ErrorSignals(re.Message)
		}
		b, err := json.Marshal(answer)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(b); err != nil && r.Context().Err() == nil {
			log.Printf("chart ds-raw %s: %v", r.URL.Path, err)
		}
	})
	return mux
}
