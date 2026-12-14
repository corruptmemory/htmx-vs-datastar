package catalog

import "slices"

// indexCategories returns, for each category, the indexes into products of
// the products in it, in catalog order.
func indexCategories(products []Product) map[string][]int {
	idx := make(map[string][]int, len(categories))
	for i, p := range products {
		idx[p.Category] = append(idx[p.Category], i)
	}
	return idx
}

// Categories returns the names of the catalog's categories, in catalog
// order: Kitchen, Garden, Office and Outdoor first. The slice is the
// caller's own.
func (c *Catalog) Categories() []string {
	return slices.Clone(categories)
}

// Page returns up to n products of category from the 100,000 catalog,
// starting at offset among that category's products, in catalog order, and
// total, the number of products in the category. ok is false, with no
// products, when the category is not one of [Catalog.Categories]. A
// negative offset or n, and an offset at or past total, give no products.
// The slice is the caller's own.
func (c *Catalog) Page(category string, offset, n int) (products []Product, total int, ok bool) {
	idx, ok := c.byCategory[category]
	if !ok {
		return nil, 0, false
	}
	total = len(idx)
	if offset < 0 || n <= 0 || offset >= total {
		return nil, total, true
	}
	end := min(total, offset+n)
	products = make([]Product, 0, end-offset)
	for _, i := range idx[offset:end] {
		products = append(products, c.products[i])
	}
	return products, total, true
}

// First returns the first n products in catalog order, with n clamped to 0
// through [DefaultSize]. The slice is the caller's own.
func (c *Catalog) First(n int) []Product {
	return slices.Clone(c.products[:max(0, min(n, DefaultSize))])
}
