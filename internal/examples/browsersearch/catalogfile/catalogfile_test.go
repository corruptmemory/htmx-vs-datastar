package catalogfile

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/browsersearch/catalogfiletest"
)

// TestURL checks each size's URL against the name worked out from the
// catalog, its form <size>-<16 lowercase hex digits>.json, and "" for every
// size the catalog does not offer.
func TestURL(t *testing.T) {
	cat := catalogfiletest.Catalog()
	const base = "/x/browsersearch/htmx"
	name := regexp.MustCompile(`/catalog/[1-9][0-9]*-[0-9a-f]{16}\.json$`)
	tests := []struct {
		name string
		base string
		size int
		want string
	}{
		{"1,000", base, 1000, base + catalogfiletest.Path(t, cat, 1000)},
		{"10,000", base, 10000, base + catalogfiletest.Path(t, cat, 10000)},
		{"100,000", base, 100000, base + catalogfiletest.Path(t, cat, 100000)},
		{"an empty base", "", 1000, catalogfiletest.Path(t, cat, 1000)},
		{"a size not offered", base, 7, ""},
		{"zero", base, 0, ""},
		{"a negative size", base, -1000, ""},
		{"one more than the largest", base, 100001, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := URL(tt.base, cat, tt.size)
			if got != tt.want {
				t.Errorf("URL(%q, cat, %d) = %q, want %q", tt.base, tt.size, got, tt.want)
			}
			if got != "" && !name.MatchString(got) {
				t.Errorf("URL(%q, cat, %d) = %q, not of the form …/catalog/<size>-<16 hex>.json", tt.base, tt.size, got)
			}
		})
	}
}

// TestHandler checks Handler, routed at Pattern, against the shared table of
// catalog file names, and that every URL it names, under an empty base, is
// one it serves.
func TestHandler(t *testing.T) {
	cat := catalogfiletest.Catalog()
	mux := http.NewServeMux()
	mux.Handle(Pattern, Handler(cat, "catalogfile test"))
	catalogfiletest.CheckURLs(t, mux, cat)
	for _, size := range catalog.Sizes {
		if rec := catalogfiletest.Serve(mux, URL("", cat, size)); rec.Code != http.StatusOK {
			t.Errorf("GET URL(\"\", cat, %d) = %d, want 200", size, rec.Code)
		}
	}
}
