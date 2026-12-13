// Package chart is example 4 of the lab, the chart with view toggles: made-up
// daily sales by channel in Chart.js, over the last 60 days at first, whose
// measure and channels switch in the browser without the server and whose
// date range asks the server for new figures, implemented in Datastar with
// and without its Go SDK, and in htmx 4.
package chart

import (
	_ "embed"
	"io/fs"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/web/assets"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "chart"

// New returns the chart, whose columns each draw from a book of their own,
// made with clk and seed. Its Close closes the books. New panics when a
// column's embedded source files cannot be read, which only a broken build
// causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	books := map[lab.Column]*sales.Book{}
	for _, col := range lab.Columns {
		books[col] = sales.NewBook(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	scripts, err := fs.Sub(assets.StaticFS, "static/examples/chart")
	if err != nil {
		panic(err)
	}
	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	salesChart := lab.Package{FS: scripts, Dir: "internal/web/assets/static/examples/chart", Shared: true}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/sales"}
	return lab.Example{
		Slug:   slug,
		Number: "4",
		Title:  "Chart with view toggles",
		Lede:   "Daily sales by channel: switch between units and dollars and hide series without the server; a new date range asks it.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), books[lab.DSSDK]),
				State:   books[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}, salesChart),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), books[lab.DSRaw]),
				State:   books[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib, salesChart),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), books[lab.HTMX]),
				State:   books[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, salesChart),
				Domain:  domain,
			},
		},
		Close: func() {
			for _, b := range books {
				b.Close()
			}
		},
	}
}
