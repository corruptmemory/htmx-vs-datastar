// Package upload is example 7 of the lab, upload then process: a page
// uploads a made-up customer CSV, the server checks it and processes it as
// a long job that reports bad rows without stopping, and the page watches
// the job to its end, implemented in Datastar with and without its Go SDK,
// and in htmx 4.
package upload

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "upload"

// New returns the upload example, whose columns each run jobs on a runner
// of their own, made with clk and seed, and make sample files from seed.
// Its Close closes the runners. New panics when a column's embedded source
// files cannot be read, which only a broken build causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	runners := map[lab.Column]*jobs.Runner{}
	for _, col := range lab.Columns {
		runners[col] = jobs.NewRunner(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domain := []string{"internal/domain/jobs", "internal/domain/uploads"}
	return lab.Example{
		Slug:   slug,
		Number: "7",
		Title:  "Upload, then process",
		Lede:   "Upload a generated CSV, then watch it processed as a job that reports bad rows without stopping.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), runners[lab.DSSDK], seed),
				State:   runners[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domain,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), runners[lab.DSRaw], seed),
				State:   runners[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domain,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), runners[lab.HTMX], seed),
				State:   runners[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, sseLib),
				Domain:  domain,
			},
		},
		Close: func() {
			for _, r := range runners {
				r.Close()
			}
		},
	}
}
