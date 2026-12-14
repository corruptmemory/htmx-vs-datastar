package admintable

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

var _ lab.Observable = (*users.Store)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/admintable/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		rows       string   // what the page's table asks for
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil, `@get('/x/admintable/ds-sdk/rows', {filterSignals: {include: /^(q|role|sort|desc|page)$/}})`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"}, `@get('/x/admintable/ds-raw/rows', {filterSignals: {include: /^(q|role|sort|desc|page)$/}})`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, nil, `hx-get="/x/admintable/htmx/rows"`},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()

		if ex.Slug != "admintable" || ex.Number != "3" || ex.Title != "Admin table" || ex.Group != lab.AppPatterns {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if want := "Filter, sort and page 500 users, edit a row in place and act on a selection; the URL keeps up, so Back works."; ex.Lede != want {
			t.Errorf("lede %q, want %q", ex.Lede, want)
		}
		if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
			t.Errorf("notes without a Configuration or Findings section: %q", ex.Notes)
		}
		if len(ex.Impls) != len(lab.Columns) {
			t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
		}
		for _, tt := range tests {
			impl, ok := ex.Impls[tt.col]
			if !ok || impl.Handler == nil || impl.State == nil {
				t.Errorf("%s: missing, or without a handler or state", tt.col)
				continue
			}
			if !slices.Equal(impl.Domain, []string{"internal/domain/users"}) {
				t.Errorf("%s: domain %q", tt.col, impl.Domain)
			}
			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if body := strings.ReplaceAll(rec.Body.String(), "&#39;", "'"); !strings.Contains(body, tt.rows) {
				t.Errorf("%s: page does not ask for rows with %s", tt.col, tt.rows)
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

func TestColumnsHaveSeparateStores(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()
		const sess = session.ID("0123456789abcdef0123456789abcdef")
		r := httptest.NewRequest("DELETE", "/users/5", nil)
		rec := httptest.NewRecorder()
		ex.Impls[lab.DSSDK].Handler.ServeHTTP(rec, r.WithContext(session.With(r.Context(), sess)))
		if rec.Code != 200 {
			t.Fatalf("ds-sdk DELETE /users/5 = %d, want 200", rec.Code)
		}
		states := map[lab.Observable]lab.Column{}
		for _, col := range lab.Columns {
			st := ex.Impls[col].State
			if other, dup := states[st]; dup {
				t.Errorf("%s shares its store with %s", col, other)
			}
			states[st] = col
			snap, _ := st.Snapshot(sess).(map[string]any)
			want := users.DefaultCount
			if col == lab.DSSDK {
				want--
			}
			if snap["users"] != want {
				t.Errorf("%s: %v users, want %d", col, snap["users"], want)
			}
		}
	})
}
