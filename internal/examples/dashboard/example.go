// Package dashboard is example 1 of the lab, the live dashboard: metric cards
// that each refresh from one server stream per page, implemented in Datastar
// with and without its Go SDK, and in htmx 4.
package dashboard

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "dashboard"

// New returns the live dashboard, whose columns each show a metrics feed of
// their own, made with clk and seed. Its Close closes the feeds. New panics
// when a column's embedded source files cannot be read, which only a broken
// build causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	feeds := map[lab.Column]*metrics.Feed{}
	for _, col := range lab.Columns {
		feeds[col] = metrics.NewFeed(clk, seed, metrics.DefaultSpecs)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/metrics"}
	return lab.Example{
		Slug:   slug,
		Number: "1",
		Title:  "Live dashboard",
		Lede:   "Cards that each refresh from one server stream, and what happens when the stream drops.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), feeds[lab.DSSDK]),
				State:   feeds[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), feeds[lab.DSRaw]),
				State:   feeds[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), feeds[lab.HTMX]),
				State:   feeds[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, sseLib),
				Domain:  domain,
			},
		},
		Close: func() {
			for _, f := range feeds {
				f.Close()
			}
		},
	}
}
