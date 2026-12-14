package catalog

import (
	"reflect"
	"strings"
	"testing"
)

// testFold lowers A-Z and nothing else.
func testFold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// bruteTotal counts the products that hold the folded query in a field on
// its own.
func bruteTotal(c *Catalog, q string, size int) int {
	q = testFold(NormalizeQuery(q))
	if q == "" {
		return 0
	}
	n := 0
	for _, p := range c.products[:size] {
		for f := FieldSKU; f <= FieldCategory; f++ {
			if strings.Contains(testFold(p.Text(f)), q) {
				n++
				break
			}
		}
	}
	return n
}

func TestSearchQueries(t *testing.T) {
	c := shared()
	sku := c.products[5].SKU
	tests := []struct {
		name, q   string
		query     string // the normalized query, written out by hand
		wantTotal int    // -1: not fixed
	}{
		{"empty", "", "", 0},
		{"spaces", "   ", "", 0},
		{"upper", "WIDGET", "WIDGET", -1},
		{"spaced", "  widget  ", "widget", -1},
		{"é", "é", "é", 0},
		{"dotted capital I", "İ", "İ", 0},
		{"kelvin", "\u212a", "\u212a", 0},
		{"nbsp", "\u00a0wid", "\u00a0wid", 0},
		{"bom", "\ufeffwid", "\ufeffwid", 0},
		{"tab", "wid\tget", "widget", -1},
		{"controls and spaces", "\t  wid \x01 ", "wid", -1},
		{"astral", strings.Repeat("\U0001F600", 150), strings.Repeat("\U0001F600", 100), 0},
		{"control before the cut", strings.Repeat("a", 99) + "\x01bz", strings.Repeat("a", 99) + "b", -1},
		{"long", strings.Repeat("a", 150), strings.Repeat("a", 100), -1},
		{"sku", sku, sku, 1},
		{"a", "a", "a", -1},
		{"markup", `<b>&amp;"'`, `<b>&amp;"'`, 0},
		{"apostrophe", "'s", "'s", -1},
		{"none", "zzzz", "zzzz", 0},
		{"across fields", "widget\x1fx", "widgetx", 0},
	}
	for _, size := range Sizes {
		for _, tt := range tests {
			t.Run(FormatCount(size)+"/"+tt.name, func(t *testing.T) {
				r := c.Search(tt.q, size)
				if r.Size != size {
					t.Errorf("Size %d, want %d", r.Size, size)
				}
				if r.Query != tt.query {
					t.Errorf("Query %q, want %q", r.Query, tt.query)
				}
				if tt.wantTotal >= 0 && r.Total != tt.wantTotal {
					t.Errorf("Total %d, want %d", r.Total, tt.wantTotal)
				}
				if want := bruteTotal(c, tt.q, size); r.Total != want {
					t.Errorf("Total %d, brute force %d", r.Total, want)
				}
				if r.Total == 0 && len(r.Hits) != 0 {
					t.Errorf("%d hits with no total", len(r.Hits))
				}
				if len(r.Hits) != min(r.Total, Limit) {
					t.Errorf("%d hits for total %d", len(r.Hits), r.Total)
				}
				for _, h := range r.Hits {
					if got := testFold(h.Product.Text(h.Field)[h.Start:h.End]); got != testFold(r.Query) {
						t.Fatalf("hit marks %q for query %q", got, r.Query)
					}
				}
			})
		}
	}
	t.Run("case and spaces agree", func(t *testing.T) {
		want := c.Search("widget", DefaultSize)
		for _, q := range []string{"WIDGET", "  widget  ", "wid\tget", "\t  widget \x01 "} {
			got := c.Search(q, DefaultSize)
			got.Query = want.Query
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%q differs from widget", q)
			}
		}
	})
	t.Run("long query is its first 100", func(t *testing.T) {
		long := strings.Repeat("ab", 75)
		if !reflect.DeepEqual(c.Search(long, DefaultSize), c.Search(long[:100], DefaultSize)) {
			t.Error("150-character query differs from its first 100")
		}
	})
	t.Run("a gives 50 in catalog order", func(t *testing.T) {
		r := c.Search("a", DefaultSize)
		if len(r.Hits) != Limit {
			t.Fatalf("%d hits", len(r.Hits))
		}
		for i, h := range r.Hits {
			if i > 0 && h.Product.SKU <= r.Hits[i-1].Product.SKU {
				t.Fatalf("hit %d out of order", i)
			}
		}
	})
	t.Run("unknown size", func(t *testing.T) {
		if r := c.Search("widget", 7); r.Size != DefaultSize {
			t.Errorf("Size %d, want %d", r.Size, DefaultSize)
		}
	})
}

func TestSizesArePrefixes(t *testing.T) {
	c := shared()
	first := map[string]bool{}
	for _, p := range c.products[:Sizes[0]] {
		first[p.SKU] = true
	}
	for _, q := range []string{"a", "wi", "wid", "widget", "kit", "&", "'", "zzzz", "e"} {
		var last int
		for i, size := range Sizes {
			r := c.Search(q, size)
			if i > 0 && r.Total < last {
				t.Errorf("%q: total %d at %d is below %d at the smaller size", q, r.Total, size, last)
			}
			last = r.Total
			if i == 0 {
				for _, h := range r.Hits {
					if !first[h.Product.SKU] {
						t.Errorf("%q: hit %s outside the first %d", q, h.Product.SKU, size)
					}
				}
			}
		}
	}
}
