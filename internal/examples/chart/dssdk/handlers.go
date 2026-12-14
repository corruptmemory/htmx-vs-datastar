// Package dssdk serves the chart in Datastar, with handlers written on the
// Datastar Go SDK.
package dssdk

import (
	"errors"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/ds"
)

// New returns the chart served at base, over the figures in book.
//
//   - GET / renders the page, with the figures of the book's default range
//     in its signals.
//   - GET /series reads the range from the signals from and to, which are
//     answered 400 when malformed. It patches the figures of that range into
//     the signal _series and empties #range-error, or, when the range must
//     change, answers text/html, the reason alone, with datastar-selector
//     and datastar-mode headers that have Datastar put it inside
//     #range-error, and leaves the signals alone.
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
		if err := datastar.ReadSignals(r, &sig); err != nil {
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
		if re != nil {
			// One text/html body, not a stream: the reason alone, which
			// the headers have Datastar put inside #range-error.
			w.Header().Set("datastar-selector", "#range-error")
			w.Header().Set("datastar-mode", "inner")
			templ.Handler(ds.Reason(re.Message)).ServeHTTP(w, r)
			return
		}
		sse := datastar.NewSSE(w, r)
		err = sse.MarshalAndPatchSignals(ds.SeriesSignals(s))
		if err == nil {
			err = sse.PatchElementTempl(ds.RangeError(""))
		}
		logStream(r, err)
	})
	return mux
}

// logStream logs err, a failure to write to r's event stream, unless r's
// context is done: a client that has gone is no failure.
func logStream(r *http.Request, err error) {
	if err != nil && r.Context().Err() == nil {
		log.Printf("chart ds-sdk %s: stream: %v", r.URL.Path, err)
	}
}
