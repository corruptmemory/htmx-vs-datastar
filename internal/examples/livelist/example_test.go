package livelist

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/livelisttest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

var _ lab.Observable = (*domain.List)(nil)

// Two lab sessions, as two browsers have.
const (
	sessA = session.ID("0123456789abcdef0123456789abcdef")
	sessB = session.ID("fedcba9876543210fedcba9876543210")
)

// columns says how each column's page talks to its handler, which New
// serves at /x/livelist/<column>.
var columns = map[lab.Column]livelisttest.Column{
	lab.DSSDK: livelisttest.Datastar("ds-sdk", "/x/livelist/ds-sdk", nil),
	lab.DSRaw: livelisttest.Datastar("ds-raw", "/x/livelist/ds-raw", nil),
	lab.HTMX:  livelisttest.HTMX("/x/livelist/htmx", nil),
}

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/livelist/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		add        string   // what the page's add sends to
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil,
			`@post('/x/livelist/ds-sdk/add?user=Ada')`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"},
			`@post('/x/livelist/ds-raw/add?user=Ada')`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, []string{"internal/sse"},
			`hx-post="/x/livelist/htmx/add?user=Ada"`},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New()
		defer ex.Close()

		if ex.Slug != "livelist" || ex.Number != "10" || ex.Title != "Shared live list" || ex.Group != lab.Probes {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if ex.Timing != lab.NoTiming || !ex.OpenAsUser {
			t.Errorf("timing %q and open as user %v, want none and true", ex.Timing, ex.OpenAsUser)
		}
		if ex.Lede == "" {
			t.Error("no lede")
		}
		if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
			t.Errorf("notes without a Configuration or Findings section: %.200q", ex.Notes)
		}
		if ex.Close == nil {
			t.Error("no Close; the columns' lists run actors")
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
			if _, ok := impl.State.(*domain.List); !ok {
				t.Errorf("%s: state %T, want a *livelist.List", tt.col, impl.State)
			}
			if other, dup := states[impl.State]; dup {
				t.Errorf("%s shares its state with %s", tt.col, other)
			}
			states[impl.State] = tt.col
			if !slices.Equal(impl.Domain, []string{"internal/domain/livelist"}) {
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

// in returns r with sess as its lab session.
func in(sess session.ID, r *http.Request) *http.Request {
	return r.WithContext(session.With(r.Context(), sess))
}

// pageOf returns the list col's page shows to sess.
func pageOf(t *testing.T, ex lab.Example, col lab.Column, sess session.ID) livelisttest.List {
	t.Helper()
	rec := httptest.NewRecorder()
	ex.Impls[col].Handler.ServeHTTP(rec, in(sess, httptest.NewRequest("GET", "/", nil)))
	return livelisttest.Parse(t, rec.Body.String())
}

// TestSessionsShareOneListPerColumn adds an item from one session in each
// column: another session's page and state panel show it.
func TestSessionsShareOneListPerColumn(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New()
				defer ex.Close()
				impl := ex.Impls[col]
				rec := httptest.NewRecorder()
				impl.Handler.ServeHTTP(rec, in(sessA, columns[col].Add("Bea", "Milk")))
				if rec.Code != http.StatusOK {
					t.Fatalf("add from session A = %d %q, want 200", rec.Code, rec.Body.String())
				}
				want := livelisttest.With(0, livelisttest.Item{Text: "Milk", By: "Bea"})
				if got := pageOf(t, ex, col, sessB); !livelisttest.Equal(got, want) {
					t.Errorf("session B's page shows %+v, want %+v", got, want)
				}
				snap := impl.State.Snapshot(sessB)
				if got := livelisttest.Of(viewOf(t, snap)); !livelisttest.Equal(got, want) {
					t.Errorf("session B's state shows %+v, want %+v", got, want)
				}
			})
		})
	}
}

// viewOf returns the items and count of snap, a list's snapshot, which
// must also say that the list is shared by every session.
func viewOf(t *testing.T, snap any) domain.View {
	t.Helper()
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("snapshot %#v: %v", snap, err)
	}
	var s struct {
		Items     []domain.Item `json:"items"`
		Connected int           `json:"connected"`
		Scope     string        `json:"scope"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("snapshot %s: %v", b, err)
	}
	if s.Scope != "This list is shared by every session." {
		t.Errorf("snapshot scope %q", s.Scope)
	}
	return domain.View{Items: s.Items, Connected: s.Connected}
}

// TestResetIsForEveryone adds an item from one session in each column, then
// resets from another: the first session's page shows the three starting
// items again.
func TestResetIsForEveryone(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New()
				defer ex.Close()
				impl := ex.Impls[col]
				impl.Handler.ServeHTTP(httptest.NewRecorder(), in(sessA, columns[col].Add("Bea", "Milk")))
				impl.State.Reset(sessB)
				if got, want := pageOf(t, ex, col, sessA), livelisttest.With(0); !livelisttest.Equal(got, want) {
					t.Errorf("after session B's reset, session A's page shows %+v, want %+v", got, want)
				}
			})
		})
	}
}

// TestColumnsDoNotShareLists adds an item in each column in turn: only that
// column's page shows it.
func TestColumnsDoNotShareLists(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New()
				defer ex.Close()
				ex.Impls[col].Handler.ServeHTTP(httptest.NewRecorder(), in(sessA, columns[col].Add("Bea", "Milk")))
				for _, other := range lab.Columns {
					want := livelisttest.With(0)
					if other == col {
						want = livelisttest.With(0, livelisttest.Item{Text: "Milk", By: "Bea"})
					}
					if got := pageOf(t, ex, other, sessA); !livelisttest.Equal(got, want) {
						t.Errorf("%s's page shows %+v, want %+v", other, got, want)
					}
				}
			})
		})
	}
}
