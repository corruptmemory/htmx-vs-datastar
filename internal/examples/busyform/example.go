// Package busyform is example 5 of the lab, busy buttons and form errors: a
// form whose save takes one to three seconds on the server and can fail
// validation, whose button shows it is busy and takes no second press, and
// whose errors sit beside their fields, implemented in Datastar with and
// without its Go SDK, and in htmx 4.
package busyform

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "busyform"

// New returns the form, whose columns each save to a desk of their own,
// made with clk and seed. Its Close closes the desks. New panics when a
// column's embedded source files cannot be read, which only a broken build
// causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	desks := map[lab.Column]*customers.Desk{}
	for _, col := range lab.Columns {
		desks[col] = customers.NewDesk(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/customers"}
	return lab.Example{
		Slug:   slug,
		Number: "5",
		Title:  "Busy buttons and form errors",
		Lede:   "A save that takes a few seconds and can fail validation: the button shows it is busy, a second press does nothing, and errors sit beside their fields.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), desks[lab.DSSDK]),
				State:   desks[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), desks[lab.DSRaw]),
				State:   desks[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), desks[lab.HTMX]),
				State:   desks[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}),
				Domain:  domain,
			},
		},
		Close: func() {
			for _, d := range desks {
				d.Close()
			}
		},
	}
}
