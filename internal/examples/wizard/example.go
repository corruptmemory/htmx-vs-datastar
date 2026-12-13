// Package wizard is example 6 of the lab, the setup wizard: four steps with
// Back and Next, validation at each step, a slow connection test, and what a
// reload keeps, implemented in Datastar with and without its Go SDK, which
// keep the draft in signals, and in htmx 4, which keeps it on the server.
package wizard

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "wizard"

// New returns the wizard, whose columns each work on a desk of their own,
// made with clk and seed. Its Close closes the desks. New panics when a
// column's embedded source files cannot be read, which only a broken build
// causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	desks := map[lab.Column]*domain.Desk{}
	for _, col := range lab.Columns {
		desks[col] = domain.NewDesk(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domainDirs := []string{"internal/domain/wizard"}
	return lab.Example{
		Slug:   slug,
		Number: "6",
		Title:  "Setup wizard",
		Lede:   "Four steps with Back and Next, a slow connection test, validation at each step, and what a reload keeps.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), desks[lab.DSSDK]),
				State:   desks[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domainDirs,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), desks[lab.DSRaw]),
				State:   desks[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domainDirs,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), desks[lab.HTMX]),
				State:   desks[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}),
				Domain:  domainDirs,
			},
		},
		Close: func() {
			for _, d := range desks {
				d.Close()
			}
		},
	}
}
