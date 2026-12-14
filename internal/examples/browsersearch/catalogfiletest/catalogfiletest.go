// Package catalogfiletest holds what the tests of example 8b's handlers and
// of package catalogfile share: one catalog, made once, the path each size's
// catalog file is served at, worked out from the catalog rather than from
// catalogfile, and the table of file names that must not serve a catalog.
package catalogfiletest

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
)

// Seed is the seed of the catalog the tests share.
const Seed = 1

// Catalog returns the catalog the tests share, made from [Seed] on the first
// call.
var Catalog = sync.OnceValue(func() *catalog.Catalog { return catalog.New(Seed) })

// Path returns the path, under a pane's base, of cat's packed catalog of
// size: /catalog/<size>-<hash>.json, with the hash of cat.Packed(size). It
// fails t at once for a size cat does not offer.
func Path(t testing.TB, cat *catalog.Catalog, size int) string {
	t.Helper()
	p, ok := cat.Packed(size)
	if !ok {
		t.Fatalf("no packed catalog of %d", size)
	}
	return fmt.Sprintf("/catalog/%d-%s.json", size, p.Hash)
}

// Serve serves a GET of path from h and returns what it wrote.
func Serve(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

// A Miss is a path under a pane's base that names no catalog file, and why.
type Miss struct {
	Why  string
	Path string
}

// Misses returns the paths under a pane's base that must give 404 for cat:
// names that are near a catalog's file name but are not one, among them a
// size's name with another size's hash, which must never serve a catalog
// that a browser would then keep for a year.
func Misses(cat *catalog.Catalog) []Miss {
	small, _ := cat.Packed(1000)
	big, _ := cat.Packed(100000)
	return []Miss{
		{"a wrong hash", "/catalog/1000-0000000000000000.json"},
		{"a size not offered", "/catalog/7-" + small.Hash + ".json"},
		{"no hash", "/catalog/1000.json"},
		{"another size's hash", "/catalog/1000-" + big.Hash + ".json"},
		{"another size's hash, the other way", "/catalog/100000-" + small.Hash + ".json"},
		{"no extension", "/catalog/1000-" + small.Hash},
		{"a short hash", "/catalog/1000-" + small.Hash[:8] + ".json"},
		{"below a file", "/catalog/1000-" + small.Hash + ".json/x"},
		{"no file", "/catalog/"},
		{"the size spelled otherwise", "/catalog/01000-" + small.Hash + ".json"},
		{"the hash spelled otherwise", "/catalog/1000-" + strings.ToUpper(small.Hash) + ".json"},
	}
}

// CheckURLs checks h, which serves cat's catalog files under a pane's base,
// against the shared table: each size's [Path] gives 200, application/json,
// a year's immutable caching and the packed catalog's body, and each of
// [Misses] gives 404.
func CheckURLs(t *testing.T, h http.Handler, cat *catalog.Catalog) {
	t.Helper()
	for _, size := range catalog.Sizes {
		t.Run(catalog.FormatCount(size), func(t *testing.T) {
			p, _ := cat.Packed(size)
			rec := Serve(h, Path(t, cat, size))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, want 200", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type %q, want application/json", ct)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
				t.Errorf("Cache-Control %q, want public, max-age=31536000, immutable", cc)
			}
			if !bytes.Equal(rec.Body.Bytes(), p.Body) {
				t.Errorf("body of %d bytes is not the packed catalog's %d", rec.Body.Len(), len(p.Body))
			}
		})
	}
	for _, m := range Misses(cat) {
		t.Run(m.Why, func(t *testing.T) {
			if rec := Serve(h, m.Path); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s = %d %.60q, want 404", m.Path, rec.Code, rec.Body.String())
			}
		})
	}
}
