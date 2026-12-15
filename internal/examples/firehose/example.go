// Package firehose is example 12 of the lab, the fire hose: a table of 50
// rows by 10 columns that the server updates at a chosen rate, from 1 to 60
// a second, and streams whole to the page, which morphs it in; the lab
// counts the frames each pane shows against the updates sent to it.
package firehose

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "firehose"

// New returns the fire hose, whose columns each keep their tables in a hose
// of their own, a table per session, ticking on clk and drawn from seed, so
// that every column starts from the same table and makes the same updates.
// Its Close closes the hoses. New panics when a column's embedded source
// files cannot be read, which only a broken build causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	hoses := map[lab.Column]*domain.Hose{}
	for _, col := range lab.Columns {
		hoses[col] = domain.New(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domainDirs := []string{"internal/domain/firehose"}
	return lab.Example{
		Slug:   slug,
		Number: "12",
		Title:  "Fire hose",
		Lede:   "A table of 50 rows by 10 columns that the server redraws at a chosen rate, 1 to 60 a second, and the frames each pane shows against the updates sent to it.",
		Group:  lab.Probes,
		Notes:  notes,
		Timing: lab.CountFrames,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), hoses[lab.DSSDK]),
				State:   hoses[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domainDirs,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), hoses[lab.DSRaw]),
				State:   hoses[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domainDirs,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), hoses[lab.HTMX]),
				State:   hoses[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, sseLib),
				Domain:  domainDirs,
			},
		},
		Close: func() {
			for _, h := range hoses {
				h.Close()
			}
		},
	}
}
