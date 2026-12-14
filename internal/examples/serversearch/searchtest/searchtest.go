// Package searchtest holds what the tests of example 8a's columns share: one
// catalog, made once, and the status line and rows a search must show, read
// from the catalog's result rather than from any column's views.
package searchtest

import (
	"html"
	"regexp"
	"strings"
	"sync"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
)

// Seed is the seed of the catalog the tests share.
const Seed = 1

// Catalog returns the catalog the tests share, made from [Seed] on the first
// call.
var Catalog = sync.OnceValue(func() *catalog.Catalog { return catalog.New(Seed) })

// Status returns the text of the status line for r: the prompt for an empty
// query, the count line for a query with matches, and the no-match line
// otherwise.
func Status(r catalog.Result) string {
	switch {
	case r.Query == "":
		return "Search " + catalog.FormatCount(r.Size) + " products by SKU, name, brand or category."
	case r.Total == 0:
		return "No products match “" + r.Query + "”."
	case r.Total == 1:
		return "1 match"
	case r.Total <= catalog.Limit:
		return catalog.FormatCount(r.Total) + " matches"
	default:
		return catalog.FormatCount(len(r.Hits)) + " of " + catalog.FormatCount(r.Total) + " matches"
	}
}

// Rows returns the cells of each row r shows, as HTML: SKU, name, brand,
// category, price and stock, each text escaped, with the match wrapped in a
// mark element.
func Rows(r catalog.Result) [][]string {
	var rows [][]string
	for _, h := range r.Hits {
		p := h.Product
		var cells []string
		for f := catalog.FieldSKU; f <= catalog.FieldCategory; f++ {
			t := p.Text(f)
			if f != h.Field {
				cells = append(cells, html.EscapeString(t))
				continue
			}
			cells = append(cells, html.EscapeString(t[:h.Start])+"<mark>"+html.EscapeString(t[h.Start:h.End])+"</mark>"+html.EscapeString(t[h.End:]))
		}
		stock := "Out of stock"
		if p.Stock > 0 {
			stock = catalog.FormatCount(p.Stock) + " in stock"
		}
		rows = append(rows, append(cells, html.EscapeString(catalog.FormatPrice(p.Price)), stock))
	}
	return rows
}

var (
	rowRE  = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellRE = regexp.MustCompile(`(?s)<td>(.*?)</td>`)
)

// ParseRows returns the cells of each tr element in s, as HTML. It fails to
// see a row or cell element that carries attributes, which no answer of 8a
// writes.
func ParseRows(s string) [][]string {
	var rows [][]string
	for _, m := range rowRE.FindAllStringSubmatch(s, -1) {
		var cells []string
		for _, c := range cellRE.FindAllStringSubmatch(m[1], -1) {
			cells = append(cells, c[1])
		}
		rows = append(rows, cells)
	}
	return rows
}

// AmpersandBrand returns a brand holding " & " and the five characters from
// the letter before the ampersand to the letter after it, which a search
// matches in that brand alone.
func AmpersandBrand() (brand, spelled string) {
	for _, h := range Catalog().Search("&", catalog.DefaultSize).Hits {
		if i := strings.Index(h.Product.Brand, " & "); i > 0 {
			return h.Product.Brand, h.Product.Brand[i-1 : i+4]
		}
	}
	return "", ""
}

// EqualRows reports whether a and b hold the same cells, row by row.
func EqualRows(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.Join(a[i], "\x00") != strings.Join(b[i], "\x00") || len(a[i]) != len(b[i]) {
			return false
		}
	}
	return true
}
