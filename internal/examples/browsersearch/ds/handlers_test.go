package ds

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// base and column are where the tests serve the handler: the ds-sdk column.
const (
	base   = "/x/browsersearch/ds-sdk"
	column = "ds-sdk"
)

// testCatalog is the one catalog the tests read, made once.
var testCatalog = sync.OnceValue(func() *catalog.Catalog { return catalog.New(1) })

// catalogPath returns the path, under the column, of cat's packed catalog of
// size, made from its hash: /catalog/<size>-<hash>.json.
func catalogPath(t *testing.T, cat *catalog.Catalog, size int) string {
	t.Helper()
	p, ok := cat.Packed(size)
	if !ok {
		t.Fatalf("no packed catalog of %d", size)
	}
	return fmt.Sprintf("/catalog/%d-%s.json", size, p.Hash)
}

func TestPage(t *testing.T) {
	cat := testCatalog()
	rec := serve(New(base, cat, column), "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	want := []string{
		`<script defer src="/static/examples/browsersearch/catalog-search.js"></script>`,
		`<div class="search-bar"><label>Search <input type="search" data-bind:_q></label>`,
		`<select data-bind:_size>`,
		`<option value="1000" data-url="` + base + catalogPath(t, cat, 1000) + `">1,000</option>`,
		`<option value="10000" data-url="` + base + catalogPath(t, cat, 10000) + `">10,000</option>`,
		`<option value="100000" data-url="` + base + catalogPath(t, cat, 100000) + `" selected>100,000</option>`,
		`<p class="search-facts"><span id="catalog-facts">Loading 100,000 products…</span> <span id="search-time"></span></p>`,
		`<p id="status" role="status">Search 100,000 products by SKU, name, brand or category.</p>`,
		`<table class="search-results" data-effect="CatalogSearch.show($_q, $_size)">`,
		`<tbody id="rows"></tbody>`,
	}
	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
	if strings.Contains(body, "@get") || strings.Contains(body, "<form") {
		t.Error("page sends a request or holds a form; the search runs in the browser")
	}
}

// TestCatalogURLs checks that each size's catalog is served at the URL its
// hash names, kept for good, and that no other name under /catalog/ serves
// anything.
func TestCatalogURLs(t *testing.T) {
	cat := testCatalog()
	h := New(base, cat, column)
	for _, size := range catalog.Sizes {
		p, _ := cat.Packed(size)
		rec := serve(h, catalogPath(t, cat, size))
		if rec.Code != http.StatusOK {
			t.Errorf("size %d: status %d, want 200", size, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("size %d: Content-Type %q, want application/json", size, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
			t.Errorf("size %d: Cache-Control %q", size, cc)
		}
		if !bytes.Equal(rec.Body.Bytes(), p.Body) {
			t.Errorf("size %d: body of %d bytes is not the packed catalog's %d", size, rec.Body.Len(), len(p.Body))
		}
	}
	small, _ := cat.Packed(1000)
	big, _ := cat.Packed(100000)
	for _, path := range []string{
		"/catalog/1000-0000000000000000.json",       // a wrong hash
		"/catalog/7-" + small.Hash + ".json",        // a size not offered
		"/catalog/1000.json",                        // no hash
		"/catalog/1000-" + big.Hash + ".json",       // another size's hash
		"/catalog/100000-" + small.Hash + ".json",   // likewise, the other way
		"/catalog/1000-" + small.Hash,               // no extension
		"/catalog/1000-" + small.Hash[:8] + ".json", // a short hash
		"/catalog/1000-" + small.Hash + ".json/x",   // below a file
		"/catalog/",                              // no file
		"/catalog/01000-" + small.Hash + ".json", // the size spelled otherwise
		"/catalog/1000-" + strings.ToUpper(small.Hash) + ".json", // the hash spelled otherwise
	} {
		if rec := serve(h, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d %.60q, want 404", path, rec.Code, rec.Body.String())
		}
	}
}

// TestWriteFailureLogged checks that a failed write of the page or of a
// catalog is logged once, naming the example, the column and the path, and
// not at all when the client has gone, for both Datastar columns.
func TestWriteFailureLogged(t *testing.T) {
	cat := testCatalog()
	buf := ssetest.CaptureLog(t)
	for _, col := range []string{"ds-sdk", "ds-raw"} {
		h := New("/x/browsersearch/"+col, cat, col)
		for _, path := range []string{"/", catalogPath(t, cat, 1000)} {
			buf.Reset()
			h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
			if n := strings.Count(buf.String(), "\n"); n != 1 || !strings.Contains(buf.String(), "browsersearch "+col+" "+path+":") {
				t.Errorf("%s %s, live context: log %q, want one line naming browsersearch %s %s", col, path, buf.String(), col, path)
			}
			buf.Reset()
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(ctx, "GET", path, nil))
			if buf.Len() != 0 {
				t.Errorf("%s %s, canceled context: log %q, want none", col, path, buf.String())
			}
		}
	}
}

// serve serves a GET of path from h and returns what it wrote.
func serve(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}
