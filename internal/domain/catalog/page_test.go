package catalog

import (
	"slices"
	"testing"
)

func TestCategories(t *testing.T) {
	c := shared()
	got := c.Categories()
	if len(got) != 20 {
		t.Fatalf("%d categories, want 20: %q", len(got), got)
	}
	if want := []string{"Kitchen", "Garden", "Office", "Outdoor"}; !slices.Equal(got[:4], want) {
		t.Errorf("first four %q, want %q", got[:4], want)
	}
	seen := map[string]bool{}
	for _, p := range c.products {
		seen[p.Category] = true
	}
	for _, name := range got {
		if !seen[name] {
			t.Errorf("category %q holds no product", name)
		}
	}
	got[0] = "Changed"
	if again := c.Categories(); again[0] != "Kitchen" {
		t.Errorf("changing the returned slice changed the catalog's: first is %q", again[0])
	}
}

func TestPage(t *testing.T) {
	c := shared()
	var kitchen []Product // every Kitchen product, in catalog order
	for _, p := range c.products {
		if p.Category == "Kitchen" {
			kitchen = append(kitchen, p)
		}
	}
	total := len(kitchen)
	if total < 100 {
		t.Fatalf("only %d Kitchen products", total)
	}
	tests := []struct {
		name      string
		category  string
		offset, n int
		want      []Product
		total     int
		ok        bool
	}{
		{"first page", "Kitchen", 0, 25, kitchen[:25], total, true},
		{"second page", "Kitchen", 25, 25, kitchen[25:50], total, true},
		{"last ten", "Kitchen", total - 10, 25, kitchen[total-10:], total, true},
		{"at the end", "Kitchen", total, 25, nil, total, true},
		{"past the end", "Kitchen", total + 1, 25, nil, total, true},
		{"unknown category", "Nope", 0, 25, nil, 0, false},
		{"category case matters", "kitchen", 0, 25, nil, 0, false},
		{"negative offset", "Kitchen", -1, 25, nil, total, true},
		{"negative n", "Kitchen", 0, -1, nil, total, true},
		{"n of zero", "Kitchen", 0, 0, nil, total, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotTotal, ok := c.Page(tt.category, tt.offset, tt.n)
			if ok != tt.ok || gotTotal != tt.total {
				t.Fatalf("Page(%q, %d, %d): total %d, ok %v; want %d, %v", tt.category, tt.offset, tt.n, gotTotal, ok, tt.total, tt.ok)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("Page(%q, %d, %d): %d products, want %d", tt.category, tt.offset, tt.n, len(got), len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("product %d: %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}

	// The first two pages do not overlap, and each is in ascending catalog
	// order.
	first, _, _ := c.Page("Kitchen", 0, 25)
	second, _, _ := c.Page("Kitchen", 25, 25)
	for _, p := range first {
		if slices.Contains(second, p) {
			t.Errorf("%s is on both the first and the second page", p.SKU)
		}
	}
	page := append(first, second...)
	for i := 1; i < len(page); i++ {
		if page[i].SKU <= page[i-1].SKU {
			t.Errorf("%s follows %s: not in catalog order", page[i].SKU, page[i-1].SKU)
		}
	}

	// A returned page is a copy: changing it changes nothing in the catalog.
	got, _, _ := c.Page("Kitchen", 0, 1)
	got[0].Name = "Changed"
	if again, _, _ := c.Page("Kitchen", 0, 1); again[0] != kitchen[0] {
		t.Errorf("changing a page changed the catalog: %+v", again[0])
	}
}

func TestFirst(t *testing.T) {
	c := shared()
	tests := []struct {
		name string
		n    int
		want int
	}{
		{"eight", 8, 8},
		{"none", 0, 0},
		{"negative", -1, 0},
		{"all", DefaultSize, DefaultSize},
		{"more than all", 200000, DefaultSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.First(tt.n)
			if len(got) != tt.want {
				t.Fatalf("First(%d): %d products, want %d", tt.n, len(got), tt.want)
			}
			if !slices.Equal(got, c.products[:tt.want]) {
				t.Errorf("First(%d) is not the first %d products in catalog order", tt.n, tt.want)
			}
		})
	}
	got := c.First(8)
	want := got[0]
	got[0].Name = "Changed"
	if c.products[0] != want {
		t.Errorf("changing First's result changed the catalog: %+v", c.products[0])
	}
}
