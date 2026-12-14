package browsersearch

import (
	"html"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfiletest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*catalog.Catalog)(nil)

func TestExample(t *testing.T) {
	const (
		dir         = "internal/examples/browsersearch/"
		script      = "internal/web/assets/static/examples/browsersearch/catalog-search.js"
		catalogFile = dir + "catalogfile"
	)
	shared := []string{catalogFile, "internal/web/assets/static/examples/browsersearch"}
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		wiring     string   // how the page calls the shared search
	}{
		{lab.DSSDK, []string{dir + "ds/handlers.go", dir + "ds/views.templ"}, shared,
			`data-effect="CatalogSearch.show($_q, $_size)"`},
		{lab.DSRaw, []string{dir + "ds/handlers.go", dir + "ds/views.templ"}, shared,
			`data-effect="CatalogSearch.show($_q, $_size)"`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, shared,
			`hx-on="load, input -> CatalogSearch.show(`},
	}
	cat := catalogfiletest.Catalog()
	ex := New(cat)

	if ex.Slug != "browsersearch" || ex.Number != "8b" || ex.Title != "Active search, in the browser" || ex.Group != lab.Probes {
		t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
	}
	if ex.Timing != lab.UntilNextFrame {
		t.Errorf("timing %q, want %q: a keystroke is timed until the frame after its handlers ran", ex.Timing, lab.UntilNextFrame)
	}
	if want := "The same catalog downloaded once, packed by column, and searched in the browser at every keystroke."; ex.Lede != want {
		t.Errorf("lede %q, want %q", ex.Lede, want)
	}
	if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
		t.Errorf("notes without a Configuration or Findings section: %q", ex.Notes)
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
		// Every column reads the one catalog it was given.
		if got, ok := impl.State.(*catalog.Catalog); !ok || got != cat {
			t.Errorf("%s: state %T %p, want the catalog %p", tt.col, impl.State, impl.State, cat)
		}
		if !slices.Equal(impl.Domain, []string{"internal/domain/catalog"}) {
			t.Errorf("%s: domain %q", tt.col, impl.Domain)
		}
		rec := httptest.NewRecorder()
		impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.wiring) {
			t.Errorf("%s: page does not call the search with %s", tt.col, tt.wiring)
		}

		var own, sharedDirs []string
		var hasScript bool
		for _, s := range impl.Sources {
			if !s.Shared {
				own = append(own, s.Path)
				continue
			}
			hasScript = hasScript || s.Path == script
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
		if !hasScript {
			t.Errorf("%s: %s is not among its shared sources", tt.col, script)
		}
	}

	// Both Datastar columns are served by the one handler: the same request
	// gets the same answer from each, and each page differs from the other
	// only in the column's name.
	sdk, raw := ex.Impls[lab.DSSDK].Handler, ex.Impls[lab.DSRaw].Handler
	for _, path := range []string{"/", catalogfiletest.Path(t, cat, 1000)} {
		s, r := httptest.NewRecorder(), httptest.NewRecorder()
		sdk.ServeHTTP(s, httptest.NewRequest("GET", path, nil))
		raw.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		if s.Code != http.StatusOK || r.Code != s.Code || r.Header().Get("Content-Type") != s.Header().Get("Content-Type") ||
			strings.ReplaceAll(r.Body.String(), "ds-raw", "ds-sdk") != s.Body.String() {
			t.Errorf("GET %s: ds-sdk %d %q %.120q, ds-raw %d %q %.120q, want the same answer", path,
				s.Code, s.Header().Get("Content-Type"), s.Body.String(), r.Code, r.Header().Get("Content-Type"), r.Body.String())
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
