package hx

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfiletest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

const base = "/x/browsersearch/htmx"

func TestPage(t *testing.T) {
	cat := catalogfiletest.Catalog()
	rec := catalogfiletest.Serve(New(base, cat), "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	want := []string{
		`<script defer src="/static/examples/browsersearch/catalog-search.js"></script>`,
		`<div class="search-bar" hx-on="load, input -> CatalogSearch.show(find('input').value, find('select').value)"><label>Search <input type="search"></label>`,
		`<select>`,
		`<option value="1000" data-url="` + base + catalogfiletest.Path(t, cat, 1000) + `">1,000</option>`,
		`<option value="10000" data-url="` + base + catalogfiletest.Path(t, cat, 10000) + `">10,000</option>`,
		`<option value="100000" data-url="` + base + catalogfiletest.Path(t, cat, 100000) + `" selected>100,000</option>`,
		`<p class="search-facts"><span id="catalog-facts">Loading 100,000 products…</span> <span id="search-time"></span></p>`,
		`<p id="status" role="status">Search 100,000 products by SKU, name, brand or category.</p>`,
		`<table class="search-results"><thead>`,
		`<tbody id="rows"></tbody>`,
	}
	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
	if strings.Contains(body, "hx-get") || strings.Contains(body, "<form") {
		t.Error("page sends a request or holds a form; the search runs in the browser")
	}
}

// TestCatalogURLs checks the handler against the shared table of catalog
// file names: each size's file is served at the URL its hash names, kept for
// good, and no other name under /catalog/ serves anything.
func TestCatalogURLs(t *testing.T) {
	cat := catalogfiletest.Catalog()
	catalogfiletest.CheckURLs(t, New(base, cat), cat)
}

// TestWriteFailureLogged checks that a failed write of the page or of a
// catalog is logged once, naming the example, the column and the path, and
// not at all when the client has gone.
func TestWriteFailureLogged(t *testing.T) {
	cat := catalogfiletest.Catalog()
	buf := ssetest.CaptureLog(t)
	h := New(base, cat)
	for _, path := range []string{"/", catalogfiletest.Path(t, cat, 1000)} {
		buf.Reset()
		h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if n := strings.Count(buf.String(), "\n"); n != 1 || !strings.Contains(buf.String(), "browsersearch htmx "+path+":") {
			t.Errorf("%s, live context: log %q, want one line naming browsersearch htmx %s", path, buf.String(), path)
		}
		buf.Reset()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(ctx, "GET", path, nil))
		if buf.Len() != 0 {
			t.Errorf("%s, canceled context: log %q, want none", path, buf.String())
		}
	}
}
