package catalog

import "strings"

// Hit is a product a search matched. Bytes [Start, End) of field Field are
// the query's first occurrence in the product.
type Hit struct {
	Product    Product
	Field      Field
	Start, End int
}

// Result answers a search: Query is the normalized query, Size the size
// searched, Hits the first [Limit] matches in catalog order and Total every
// match (0 for an empty query).
type Result struct {
	Query string
	Size  int
	Hits  []Hit
	Total int
}

// NormalizeQuery removes the control characters U+0000 to U+001F and U+007F,
// trims spaces (U+0020, and only those) from both ends, keeps the first
// [MaxQuery] code points and trims spaces again. The case is kept.
func NormalizeQuery(q string) string {
	q = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, q)
	q = strings.Trim(q, " ")
	if i := cutPoint(q, MaxQuery); i < len(q) {
		q = strings.Trim(q[:i], " ")
	}
	return q
}

// cutPoint returns the byte offset after the first n code points of s, or
// len(s) when it has fewer.
func cutPoint(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}

// foldASCII lowers A to Z and nothing else.
func foldASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; 'A' <= c && c <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if c := b[i]; 'A' <= c && c <= 'Z' {
					b[i] = c + 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// Search finds the products of the first size products whose SKU, name,
// brand or category holds q, ignoring the case of A to Z. A size not in
// [Sizes] searches [DefaultSize]. No match spans two fields.
func (c *Catalog) Search(q string, size int) Result {
	if _, ok := c.Packed(size); !ok {
		size = DefaultSize
	}
	return search(c.products[:size], c.text[:size], q)
}

// search runs [Catalog.Search] over products and their search text.
func search(products []Product, texts []string, q string) Result {
	size := len(products)
	r := Result{Query: NormalizeQuery(q), Size: size}
	if r.Query == "" {
		return r
	}
	folded := foldASCII(r.Query)
	for i, text := range texts {
		at := strings.Index(text, folded)
		if at < 0 {
			continue
		}
		r.Total++
		if len(r.Hits) < Limit {
			field := Field(strings.Count(text[:at], "\x1f"))
			start := at - (strings.LastIndexByte(text[:at], '\x1f') + 1)
			r.Hits = append(r.Hits, Hit{Product: products[i], Field: field, Start: start, End: start + len(folded)})
		}
	}
	return r
}
