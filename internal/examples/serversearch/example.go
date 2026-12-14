// Package serversearch is example 8a of the lab, active search on the
// server: a search field over up to 100,000 made-up products, whose matches
// the server finds as the user types and answers as HTML, implemented in
// Datastar with and without its Go SDK, and in htmx 4.
package serversearch

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "serversearch"

// New returns active search on the server, whose columns all search cat,
// which is read-only and is each column's state. Its Close is nil: the
// catalog runs nothing. New panics when a column's embedded source files
// cannot be read, which only a broken build causes.
func New(cat *catalog.Catalog) lab.Example {
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	domain := []string{"internal/domain/catalog"}
	return lab.Example{
		Slug:   slug,
		Number: "8a",
		Title:  "Active search, on the server",
		Lede:   "Search up to 100,000 made-up products as you type; the server finds the matches and answers with HTML.",
		Group:  lab.Probes,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), cat),
				State:   cat,
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), cat),
				State:   cat,
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}),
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
