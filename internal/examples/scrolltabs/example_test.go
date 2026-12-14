package scrolltabs

import (
	"html"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/scrolltest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*catalog.Catalog)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/scrolltabs/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		load       string   // what the page's Kitchen panel asks for when its end shows
	}{
		{lab.DSSDK, []string{dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil,
			`@get('/x/scrolltabs/ds-sdk/rows/Kitchen?offset=25'`},
		{lab.DSRaw, []string{dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"},
			`@get('/x/scrolltabs/ds-raw/rows/Kitchen?offset=25'`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, nil,
			`hx-get="/x/scrolltabs/htmx/rows/Kitchen?offset=25"`},
	}
	cat := scrolltest.Catalog()
	ex := New(cat)

	if ex.Slug != "scrolltabs" || ex.Number != "9" || ex.Title != "Infinite scroll and lazy tabs" || ex.Group != lab.Probes {
		t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
	}
	if ex.Timing != lab.NoTiming {
		t.Errorf("timing %q, want none", ex.Timing)
	}
	if ex.Lede == "" {
		t.Error("no lede")
	}
	if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
		t.Errorf("notes without a Configuration or Findings section: %.200q", ex.Notes)
	}
	if ex.Close != nil {
		t.Error("Close is set; the catalog has nothing to stop")
	}
	if len(ex.Impls) != len(lab.Columns) {
		t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
	}
	for _, tt := range tests {
		impl, ok := ex.Impls[tt.col]
		if !ok || impl.Handler == nil {
			t.Errorf("%s: missing, or without a handler", tt.col)
			continue
		}
		// Every column reads the one catalog it was given, which is
		// read-only and shared.
		if got, ok := impl.State.(*catalog.Catalog); !ok || got != cat {
			t.Errorf("%s: state %T %p, want the catalog %p", tt.col, impl.State, impl.State, cat)
		}
		if !slices.Equal(impl.Domain, []string{"internal/domain/catalog"}) {
			t.Errorf("%s: domain %q", tt.col, impl.Domain)
		}
		rec := httptest.NewRecorder()
		impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.load) {
			t.Errorf("%s: page does not ask for %s", tt.col, tt.load)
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

	st := inspect.NewStore(10)
	defer st.Close()
	l, err := lab.New(lab.Config{}, clock.System{}, st, []lab.Example{ex})
	if err != nil {
		t.Fatalf("lab.New: %v", err)
	}
	l.Close()
}
