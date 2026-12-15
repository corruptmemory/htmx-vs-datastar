// Package examples lists the lab's examples, each built from the
// dependencies every example shares.
package examples

import (
	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/busyform"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/chart"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/longjob"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

// Deps are what the examples are built from.
type Deps struct {
	// Clock is the time source of the examples' state.
	Clock clock.Clock
	// Seed seeds the examples' synthetic data, so a run can be repeated.
	Seed uint64
}

// All returns every example of the lab, in index order, built from d. The
// active-search and infinite-scroll examples share one product catalog, made
// from d's seed: it never changes, so no column's actions show in another's.
func All(d Deps) []lab.Example {
	cat := catalog.New(d.Seed)
	return []lab.Example{
		dashboard.New(d.Clock, d.Seed),
		longjob.New(d.Clock, d.Seed),
		admintable.New(d.Clock, d.Seed),
		chart.New(d.Clock, d.Seed),
		busyform.New(d.Clock, d.Seed),
		wizard.New(d.Clock, d.Seed),
		upload.New(d.Clock, d.Seed),
		serversearch.New(cat),
		browsersearch.New(cat),
		scrolltabs.New(cat),
		livelist.New(),
		todomvc.New(),
		firehose.New(d.Clock, d.Seed),
	}
}
