// Package livelist is example 10, a shared live list: a short list that
// every session and window of a column shares, where anyone can add an
// item, tick one off or delete one, and every open pane sees each change
// over its stream, with a count of the panes connected.
package livelist

import (
	_ "embed"

	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "livelist"

// New returns the shared live list, whose columns each serve a list of
// their own, shared by every session. Its Close closes the lists. New
// panics when a column's embedded source files cannot be read, which only a
// broken build causes.
func New() lab.Example {
	lists := map[lab.Column]*domain.List{}
	for _, col := range lab.Columns {
		lists[col] = domain.New()
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domainDirs := []string{"internal/domain/livelist"}
	return lab.Example{
		Slug:       slug,
		Number:     "10",
		Title:      "Shared live list",
		Lede:       "One list that everyone shares: anyone can add an item, tick one off or delete one, and every open window sees each change as it happens, with a count of who is connected.",
		Group:      lab.Probes,
		Notes:      notes,
		OpenAsUser: true,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), lists[lab.DSSDK]),
				State:   lists[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domainDirs,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), lists[lab.DSRaw]),
				State:   lists[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domainDirs,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), lists[lab.HTMX]),
				State:   lists[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, sseLib),
				Domain:  domainDirs,
			},
		},
		Close: func() {
			for _, l := range lists {
				l.Close()
			}
		},
	}
}
