// Package scrolltabs is example 9 of the lab, infinite scroll and lazy
// tabs: four tabs of made-up products, one category each, whose panels load
// their first rows when first opened and their next rows as the user
// scrolls to their end, implemented in Datastar, with the Go SDK and with
// the standard library, and in htmx 4.
package scrolltabs

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "scrolltabs"

// New returns infinite scroll and lazy tabs, whose columns all page through
// cat, which is read-only and is each column's state. Which tab shows, and
// how far each panel has loaded, live in the browser alone. Its Close is
// nil: the catalog runs nothing. New panics when a column's embedded source
// files cannot be read, which only a broken build causes.
func New(cat *catalog.Catalog) lab.Example {
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/catalog"}
	return lab.Example{
		Slug:   slug,
		Number: "9",
		Title:  "Infinite scroll and lazy tabs",
		Lede:   "Four tabs of made-up products: each loads its first rows when first opened, and more as you scroll to its end.",
		Group:  lab.Probes,
		Notes:  notes,
		Timing: lab.NoTiming,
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
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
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
