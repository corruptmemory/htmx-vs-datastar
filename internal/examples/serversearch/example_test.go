package serversearch

import (
	"html"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/searchtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*catalog.Catalog)(nil)

func TestExample(t *testing.T) {
	const dir = "internal/examples/serversearch/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		search     string   // what the page's search field asks for
	}{
		{lab.DSSDK, []string{dir + "ds/handlers.go", dir + "ds/views.templ"}, nil,
			`@get('/x/serversearch/ds-sdk/search', {contentType: 'form'})`},
		{lab.DSRaw, []string{dir + "ds/handlers.go", dir + "ds/views.templ"}, nil,
			`@get('/x/serversearch/ds-raw/search', {contentType: 'form'})`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, nil,
			`hx-get="/x/serversearch/htmx/search"`},
	}
	cat := searchtest.Catalog()
	ex := New(cat)

	if ex.Slug != "serversearch" || ex.Number != "8a" || ex.Title != "Active search, on the server" || ex.Group != lab.Probes {
		t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
	}
	if ex.Timing != lab.UntilAnswered {
		t.Errorf("timing %q, want %q: a keystroke is timed until its search is answered", ex.Timing, lab.UntilAnswered)
	}
	if want := "Search up to 100,000 made-up products as you type; the server finds the matches and answers with HTML."; ex.Lede != want {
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
		if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tt.search) {
			t.Errorf("%s: page does not ask for a search with %s", tt.col, tt.search)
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

	// Both Datastar columns are served by the one handler: the same request
	// gets the same answer from each, and each page differs from the other
	// only in the column's name.
	sdk, raw := ex.Impls[lab.DSSDK].Handler, ex.Impls[lab.DSRaw].Handler
	for _, path := range []string{"/", "/search?q=wid&size=1000", "/search?q=%3Cb%3E&size=10000", "/search?q=&size=5", "/search"} {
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
