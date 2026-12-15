package todomvc

import (
	"encoding/json"
	"html"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

var _ lab.Observable = (*todos.Store)(nil)

// columns says how each column's page talks to its handler, which New
// serves at /x/todomvc/<column>.
var columns = map[lab.Column]todomvctest.Column{
	lab.DSSDK: todomvctest.Datastar("ds-sdk", "/x/todomvc/ds-sdk", nil),
	lab.DSRaw: todomvctest.Datastar("ds-raw", "/x/todomvc/ds-raw", nil),
	lab.HTMX:  todomvctest.HTMX("/x/todomvc/htmx", nil),
}

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/todomvc/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		add        string   // what the page's add sends to
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil,
			`@post('/x/todomvc/ds-sdk/todos', {payload: {title: $_title}})`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"},
			`@post('/x/todomvc/ds-raw/todos', {payload: {title: $_title}})`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, []string{"internal/sse"},
			`hx-post="/x/todomvc/htmx/todos"`},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New()
		defer ex.Close()

		if ex.Slug != "todomvc" || ex.Number != "11" || ex.Title != "TodoMVC" || ex.Group != lab.Probes {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if ex.Timing != lab.NoTiming || ex.OpenAsUser {
			t.Errorf("timing %q and open as user %v, want none and false", ex.Timing, ex.OpenAsUser)
		}
		if ex.Lede == "" {
			t.Error("no lede")
		}
		if !strings.Contains(ex.Notes, "## Configuration") {
			t.Errorf("notes without a Configuration section: %.200q", ex.Notes)
		}
		if ex.Close == nil {
			t.Error("no Close; the columns' stores run actors")
		}
		if len(ex.Impls) != len(lab.Columns) {
			t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
		}
		states := map[lab.Observable]lab.Column{}
		for _, tt := range tests {
			impl, ok := ex.Impls[tt.col]
			if !ok || impl.Handler == nil {
				t.Errorf("%s: missing, or without a handler", tt.col)
				continue
			}
			if _, ok := impl.State.(*todos.Store); !ok {
				t.Errorf("%s: state %T, want a *todos.Store", tt.col, impl.State)
			}
			if other, dup := states[impl.State]; dup {
				t.Errorf("%s shares its state with %s", tt.col, other)
			}
			states[impl.State] = tt.col
			if !slices.Equal(impl.Domain, []string{"internal/domain/todos"}) {
				t.Errorf("%s: domain %q", tt.col, impl.Domain)
			}
			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.add) {
				t.Errorf("%s: page does not add with %s", tt.col, tt.add)
			}

			var own, sharedDirs []string
			for _, s := range impl.Sources {
				if !s.Shared {
					own = append(own, s.Path)
					continue
				}
				d := s.Path[:strings.LastIndex(s.Path, "/")]
				if !slices.Contains(sharedDirs, d) {
					sharedDirs = append(sharedDirs, d)
				}
			}
			if !slices.Equal(own, tt.own) {
				t.Errorf("%s: own sources %q, want %q", tt.col, own, tt.own)
			}
			if !slices.Equal(sharedDirs, tt.sharedDirs) {
				t.Errorf("%s: shared sources from %q, want %q", tt.col, sharedDirs, tt.sharedDirs)
			}
		}
	})
}

// snapshotOf returns the todos of snap, a store's snapshot.
func snapshotOf(t *testing.T, snap any) []todomvctest.Todo {
	t.Helper()
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("snapshot %#v: %v", snap, err)
	}
	var s struct {
		Todos []todos.Todo `json:"todos"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("snapshot %s: %v", b, err)
	}
	return todomvctest.Of(s.Todos)
}

// TestSessionsKeepTheirOwnTodos adds a todo from session A in each column:
// session A's page and state panel show it, and session B's show nothing.
func TestSessionsKeepTheirOwnTodos(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New()
				defer ex.Close()
				impl := ex.Impls[col]
				c := columns[col]
				c.Answer(t, todomvctest.Serve(impl.Handler, todomvctest.SessA, c.Add("Tea")), todomvctest.Done, true)
				for _, tt := range []struct {
					sess session.ID
					want []todomvctest.Todo
				}{
					{todomvctest.SessA, []todomvctest.Todo{{ID: 1, Title: "Tea"}}},
					{todomvctest.SessB, []todomvctest.Todo{}},
				} {
					if got := todomvctest.ParseApp(t, todomvctest.Page(t, impl.Handler, tt.sess)).Main.Todos; !todomvctest.Equal(got, tt.want) {
						t.Errorf("session %.4s…'s page shows %v, want %v", tt.sess, got, tt.want)
					}
					if got := snapshotOf(t, impl.State.Snapshot(tt.sess)); !todomvctest.Equal(got, tt.want) {
						t.Errorf("session %.4s…'s state shows %v, want %v", tt.sess, got, tt.want)
					}
				}
			})
		})
	}
}

// TestColumnsDoNotShareTodos adds a todo in each column in turn: only that
// column's page shows it.
func TestColumnsDoNotShareTodos(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New()
				defer ex.Close()
				c := columns[col]
				c.Answer(t, todomvctest.Serve(ex.Impls[col].Handler, todomvctest.SessA, c.Add("Tea")), todomvctest.Done, true)
				for _, other := range lab.Columns {
					want := []todomvctest.Todo{}
					if other == col {
						want = []todomvctest.Todo{{ID: 1, Title: "Tea"}}
					}
					if got := todomvctest.ParseApp(t, todomvctest.Page(t, ex.Impls[other].Handler, todomvctest.SessA)).Main.Todos; !todomvctest.Equal(got, want) {
						t.Errorf("%s's page shows %v, want %v", other, got, want)
					}
				}
			})
		})
	}
}
