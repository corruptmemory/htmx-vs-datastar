// Package todomvc is example 11, TodoMVC: the TodoMVC app spec in full, a
// todo list with editing, toggling, routes for all, active and completed
// todos, and the TodoMVC style sheet, with the todos kept on the server, a
// list per lab session and column.
package todomvc

import (
	_ "embed"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	shareddsraw "github.com/corruptmemory/htmx-vs-datastar/internal/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/hx"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

//go:embed notes.md
var notes string

// slug names the example in its URLs.
const slug = "todomvc"

// New returns TodoMVC, whose columns each keep their todos in a store of
// their own, a list per session. Its Close closes the stores. New panics
// when a column's embedded source files cannot be read, which only a broken
// build causes.
func New() lab.Example {
	stores := map[lab.Column]*todos.Store{}
	for _, col := range lab.Columns {
		stores[col] = todos.New()
	}
	base := func(col lab.Column) string { return "/x/" + slug + "/" + string(col) }

	const dir = "internal/examples/" + slug + "/"
	views := lab.Package{FS: ds.Files, Dir: dir + "ds"}
	dsrawLib := lab.Package{FS: shareddsraw.Files, Dir: "internal/dsraw", Shared: true}
	sseLib := lab.Package{FS: sse.Files, Dir: "internal/sse", Shared: true}
	domainDirs := []string{"internal/domain/todos"}
	return lab.Example{
		Slug:   slug,
		Number: "11",
		Title:  "TodoMVC",
		Lede:   "The TodoMVC app, in full: add, edit, complete and clear todos, with routes for all, active and completed ones, its todos kept on the server.",
		Group:  lab.Probes,
		Notes:  notes,
		Impls: map[lab.Column]lab.Impl{
			lab.DSSDK: {
				Handler: dssdk.New(base(lab.DSSDK), stores[lab.DSSDK]),
				State:   stores[lab.DSSDK],
				Sources: lab.MustSources(views, lab.Package{FS: dssdk.Files, Dir: dir + "dssdk"}),
				Domain:  domainDirs,
			},
			lab.DSRaw: {
				Handler: dsraw.New(base(lab.DSRaw), stores[lab.DSRaw]),
				State:   stores[lab.DSRaw],
				Sources: lab.MustSources(views, lab.Package{FS: dsraw.Files, Dir: dir + "dsraw"}, dsrawLib, sseLib),
				Domain:  domainDirs,
			},
			lab.HTMX: {
				Handler: hx.New(base(lab.HTMX), stores[lab.HTMX]),
				State:   stores[lab.HTMX],
				Sources: lab.MustSources(lab.Package{FS: hx.Files, Dir: dir + "hx"}, sseLib),
				Domain:  domainDirs,
			},
		},
		Close: func() {
			for _, s := range stores {
				s.Close()
			}
		},
	}
}
