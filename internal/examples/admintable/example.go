// Package admintable is example 3 of the lab, the admin table: 500 made-up
// users to filter, sort and page, edit a row in place, delete, and activate
// or deactivate a selection, with the query in the address so that Back
// works, implemented in Datastar with and without its Go SDK, and in htmx 4.
package admintable

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "admintable"

// New returns the admin table, whose columns each keep their users in a
// store of their own, made with clk and seed. Its Close closes the stores.
// New panics when a column's embedded source files cannot be read, which
// only a broken build causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	stores := map[lab.Column]*users.Store{}
	for _, col := range lab.Columns {
		stores[col] = users.NewStore(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/users"}
	return lab.Example{
		Slug:   slug,
		Number: "3",
		Title:  "Admin table",
		Lede:   "Filter, sort and page 500 users, edit a row in place and act on a selection; the URL keeps up, so Back works.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), stores[lab.DSSDK]),
				State:   stores[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), stores[lab.DSRaw]),
				State:   stores[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), stores[lab.HTMX]),
				State:   stores[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}),
				Domain:  domain,
			},
		},
		Close: func() {
			for _, s := range stores {
				s.Close()
			}
		},
	}
}
