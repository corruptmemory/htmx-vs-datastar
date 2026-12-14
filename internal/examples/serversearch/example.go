// Package serversearch is example 8a of the lab, active search on the
// server: a search field over up to 100,000 made-up products, whose matches
// the server finds as the user types and answers as HTML, implemented in
// Datastar, whose two columns share one handler that needs no SDK, and in
// htmx 4.
package serversearch

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "serversearch"

// New returns active search on the server, whose columns all search cat,
// which is read-only and is each column's state. Both Datastar columns are
// served by the one handler of package ds, since neither needs the SDK. Its
// Close is nil: the catalog runs nothing. New panics when a column's
// embedded source files cannot be read, which only a broken build causes.
func New(cat *catalog.Catalog) lab.Example {
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	datastar := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	domain := []string{"internal/domain/catalog"}
	return lab.Example{
		Slug:   slug,
		Number: "8a",
		Title:  "Active search, on the server",
		Lede:   "Search up to 100,000 made-up products as you type; the server finds the matches and answers with HTML.",
		Group:  lab.Probes,
		Notes:  notes,
		Timing: lab.UntilAnswered,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: ds.New(base(lab.DSSDK), cat, string(lab.DSSDK)),
				State:   cat,
				Sources: lab.MustSources(datastar),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: ds.New(base(lab.DSRaw), cat, string(lab.DSRaw)),
				State:   cat,
				Sources: lab.MustSources(datastar),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), cat),
				State:   cat,
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}),
				Domain:  domain,
			},
		},
	}
}
