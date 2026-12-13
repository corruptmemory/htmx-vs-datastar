package busyform

import (
	"html"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

var _ lab.Observable = (*customers.Desk)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/busyform/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		save       string   // what the page's form posts to
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"},
			nil, `@post('/x/busyform/ds-sdk/save')`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"},
			[]string{"internal/dsraw", "internal/sse"}, `@post('/x/busyform/ds-raw/save')`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"},
			nil, `hx-post="/x/busyform/htmx/save"`},
	}
	ex := New(clock.System{}, 1)
	defer ex.Close()

	if ex.Slug != "busyform" || ex.Number != "5" || ex.Title != "Busy buttons and form errors" || ex.Group != lab.AppPatterns {
		t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
	}
	if want := "A save that takes a few seconds and can fail validation: the button shows it is busy, a second press does nothing, and errors sit beside their fields."; ex.Lede != want {
		t.Errorf("lede %q, want %q", ex.Lede, want)
	}
	if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
		t.Errorf("notes without a Configuration or Findings section: %q", ex.Notes)
	}
	if len(ex.Impls) != len(lab.Columns) {
		t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
	}
	desks := map[lab.Observable]lab.Column{}
	for _, tt := range tests {
		impl, ok := ex.Impls[tt.col]
		if !ok || impl.Handler == nil || impl.State == nil {
			t.Errorf("%s: missing, or without a handler or state", tt.col)
			continue
		}
		if other, dup := desks[impl.State]; dup {
			t.Errorf("%s shares its desk with %s", tt.col, other)
		}
		desks[impl.State] = tt.col
		if !slices.Equal(impl.Domain, []string{"internal/domain/customers"}) {
			t.Errorf("%s: domain %q", tt.col, impl.Domain)
		}
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		impl.Handler.ServeHTTP(rec, r.WithContext(session.With(r.Context(), sess)))
		if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.save) {
			t.Errorf("%s: page does not save with %s", tt.col, tt.save)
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
}
