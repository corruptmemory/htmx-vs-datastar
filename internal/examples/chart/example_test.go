package chart

import (
	"html"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*sales.Book)(nil)

// fixedClock is a clock.Clock whose Now is a fixed time.
type fixedClock struct{ clock.System }

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC) }

// salesChart is the repository path of the drawing script every column
// shares.
const salesChart = "internal/web/assets/static/examples/chart/sales-chart.js"

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/chart/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		series     string   // what the page's range form asks for
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"},
			[]string{"internal/web/assets/static/examples/chart"}, `@get('/x/chart/ds-sdk/series')`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"},
			[]string{"internal/dsraw", "internal/sse", "internal/web/assets/static/examples/chart"}, `@get('/x/chart/ds-raw/series')`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"},
			[]string{"internal/web/assets/static/examples/chart"}, `hx-get="/x/chart/htmx/series"`},
	}
	ex := New(fixedClock{}, 1)
	defer ex.Close()

	if ex.Slug != "chart" || ex.Number != "4" || ex.Title != "Chart with view toggles" || ex.Group != lab.AppPatterns {
		t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
	}
	if want := "Daily sales by channel: switch between units and dollars and hide series without the server; a new date range asks it."; ex.Lede != want {
		t.Errorf("lede %q, want %q", ex.Lede, want)
	}
	if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
		t.Errorf("notes without a Configuration or Findings section: %q", ex.Notes)
	}
	if len(ex.Impls) != len(lab.Columns) {
		t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
	}
	books := map[lab.Observable]lab.Column{}
	for _, tt := range tests {
		impl, ok := ex.Impls[tt.col]
		if !ok || impl.Handler == nil || impl.State == nil {
			t.Errorf("%s: missing, or without a handler or state", tt.col)
			continue
		}
		if other, dup := books[impl.State]; dup {
			t.Errorf("%s shares its book with %s", tt.col, other)
		}
		books[impl.State] = tt.col
		if !slices.Equal(impl.Domain, []string{"internal/domain/sales"}) {
			t.Errorf("%s: domain %q", tt.col, impl.Domain)
		}
		rec := httptest.NewRecorder()
		impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.series) {
			t.Errorf("%s: page does not ask for a range with %s", tt.col, tt.series)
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

func TestSharedScriptCountedOnce(t *testing.T) {
	ex := New(fixedClock{}, 1)
	defer ex.Close()
	for _, col := range lab.Columns {
		var found []lab.Source
		for _, s := range ex.Impls[col].Sources {
			if s.Path == salesChart {
				found = append(found, s)
			}
		}
		if len(found) != 1 {
			t.Errorf("%s lists %s %d times, want once", col, salesChart, len(found))
			continue
		}
		if s := found[0]; !s.Shared || s.Kind != lab.SourceJS || !strings.Contains(s.Text, "SalesChart") || s.Lines == 0 {
			t.Errorf("%s: %s shared %t, kind %q, %d lines; want a shared JavaScript file", col, s.Path, s.Shared, s.Kind, s.Lines)
		}
	}
}
