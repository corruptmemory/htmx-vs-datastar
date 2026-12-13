// Package longjob is example 2 of the lab, the long job: a job of made-up
// steps that a page starts, watches to the end, cancels or sees fail, and
// picks up again after a reload, implemented in Datastar with and without
// its Go SDK, and in htmx 4.
package longjob

import (
	_ "embed"
	"io/fs"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "longjob"

// New returns the long job, whose columns each run jobs on a runner of
// their own, made with clk and seed. Its Close closes the runners. New
// panics when a column's embedded source files cannot be read, which only a
// broken build causes.
func New(clk clock.Clock, seed uint64) lab.Example {
	runners := map[lab.Column]*jobs.Runner{}
	for _, col := range lab.Columns {
		runners[col] = jobs.NewRunner(clk, seed)
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := pkgSources{ds.Files, dir + "ds", false}
	dsrawLib := pkgSources{shareddsraw.Files, "internal/dsraw", true}
	sseLib := pkgSources{sse.Files, "internal/sse", true}
	return lab.Example{
		Slug:   slug,
		Number: "2",
		Title:  "Long job",
		Lede:   "Start a job, watch its progress, cancel it or let it fail; reload and pick it up again.",
		Group:  lab.AppPatterns,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), runners[lab.DSSDK]),
				State:   runners[lab.DSSDK],
				Sources: loadSources(views, pkgSources{dssdk.Files, dir + "dssdk", false}),
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), runners[lab.DSRaw]),
				State:   runners[lab.DSRaw],
				Sources: loadSources(views, pkgSources{dsraw.Files, dir + "dsraw", false}, dsrawLib, sseLib),
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), runners[lab.HTMX]),
				State:   runners[lab.HTMX],
				Sources: loadSources(pkgSources{hx.Files, dir + "hx", false}, sseLib),
			},
		},
		Close: func() {
			for _, r := range runners {
				r.Close()
			}
		},
	}
}

// pkgSources names the embedded source files of one package: its files,
// its directory in the repository, and whether other examples share it.
type pkgSources struct {
	files  fs.FS
	dir    string
	shared bool
}

// loadSources returns the source files of pkgs, in order. It panics when
// one cannot be read: the files are embedded, so only a broken build fails.
func loadSources(pkgs ...pkgSources) []lab.Source {
	var out []lab.Source
	for _, p := range pkgs {
		srcs, err := lab.LoadSources(p.files, p.dir, p.shared)
		if err != nil {
			panic(err)
		}
		out = append(out, srcs...)
	}
	return out
}
