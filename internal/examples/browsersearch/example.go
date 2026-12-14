// Package browsersearch is example 8b of the lab, active search in the
// browser: the catalog of example 8a downloaded once at the chosen size,
// packed by column, and searched in JavaScript at every keystroke, with no
// request per keystroke. One shared script, catalog-search.js, loads,
// searches and draws the results; each column wires it to the page in its
// library's way: in Datastar, whose two columns share one handler that needs
// no SDK, and in htmx 4.
package browsersearch

import (
	_ "embed"
	"io/fs"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfile"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/web/assets"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "browsersearch"

// New returns active search in the browser, whose columns all serve cat,
// which is read-only and is each column's state. Both Datastar columns are
// served by the one handler of package ds, since neither needs the SDK. Its
// Close is nil: the catalog runs nothing. New panics when a column's embedded
// source files cannot be read, which only a broken build causes.
func New(cat *catalog.Catalog) lab.Example {
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	scripts, err := fs.Sub(assets.StaticFS, "static/examples/"+slug)
	if err != nil {
		panic(err)
	}
	const dir = "internal/examples/" + slug + "/"
	datastar := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	files := lab.Package{FS: catalogfile.Files, Dir: dir + "catalogfile", Shared: true}
	search := lab.Package{FS: scripts, Dir: "internal/web/assets/static/examples/" + slug, Shared: true}
	domain := []string{"internal/domain/catalog"}
	return lab.Example{
		Slug:   slug,
		Number: "8b",
		Title:  "Active search, in the browser",
		Lede:   "The same catalog downloaded once, packed by column, and searched in the browser at every keystroke.",
		Group:  lab.Probes,
		Notes:  notes,
		Timing: lab.UntilNextFrame,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: ds.New(base(lab.DSSDK), cat, string(lab.DSSDK)),
				State:   cat,
				Sources: lab.MustSources(datastar, files, search),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: ds.New(base(lab.DSRaw), cat, string(lab.DSRaw)),
				State:   cat,
				Sources: lab.MustSources(datastar, files, search),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), cat),
				State:   cat,
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, files, search),
				Domain:  domain,
			},
		},
	}
}
