package dashboard

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*metrics.Feed)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/dashboard/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
	}{
		{lab.DSSDK, []string{dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil},
		{lab.DSRaw, []string{dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"}},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, []string{"internal/sse"}},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()

		if ex.Slug != "dashboard" || ex.Number != "1" || ex.Title != "Live dashboard" || ex.Group != lab.AppPatterns {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if ex.Lede == "" || !strings.Contains(ex.Notes, "## Findings") {
			t.Errorf("lede %q; notes without a Findings section: %q", ex.Lede, ex.Notes)
		}
		if len(ex.Impls) != len(lab.Columns) {
			t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
		}
		states := map[lab.Observable]lab.Column{}
		for _, tt := range tests {
			impl, ok := ex.Impls[tt.col]
			if !ok || impl.Handler == nil || impl.State == nil {
				t.Errorf("%s: missing, or without a handler or state", tt.col)
				continue
			}
			if other, dup := states[impl.State]; dup {
				t.Errorf("%s shares its state with %s", tt.col, other)
			}
			states[impl.State] = tt.col

			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if want := "/x/dashboard/" + string(tt.col) + "/stream"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("%s: page does not open %s", tt.col, want)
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
