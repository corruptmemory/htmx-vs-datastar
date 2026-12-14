// Package scrolltest holds what the tests of example 9's columns share: one
// catalog, made once, and the copy and rows a panel must show, read from the
// catalog rather than from any column's views.
package scrolltest

import (
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// Seed is the seed of the catalog the tests share.
const Seed = 1

// PageSize is the number of rows a load brings.
const PageSize = 25

// Tabs are the categories of the page's tabs, in order.
var Tabs = []string{"Kitchen", "Garden", "Office", "Outdoor"}

// Catalog returns the catalog the tests share, made from [Seed] on the first
// call.
var Catalog = sync.OnceValue(func() *catalog.Catalog { return catalog.New(Seed) })

// Total returns the number of products in category, 0 for an unknown one.
func Total(category string) int {
	_, total, _ := Catalog().Page(category, 0, 0)
	return total
}

// Status returns the count line of category once shown of its products are
// on the page.
func Status(category string, shown int) string {
	total := Total(category)
	if shown >= total {
		return "All " + catalog.FormatCount(total) + " " + category + " products shown."
	}
	return "Showing " + catalog.FormatCount(shown) + " of " + catalog.FormatCount(total) + " " + category + " products."
}

// Failed returns the line a panel of category shows when a load fails.
func Failed(category string) string {
	return "Could not load more " + category + " products."
}

// Rows returns the text of the cells of each row that shows products: SKU,
// name, brand, price and stock.
func Rows(products []catalog.Product) [][]string {
	var rows [][]string
	for _, p := range products {
		stock := "Out of stock"
		if p.Stock > 0 {
			stock = catalog.FormatCount(p.Stock) + " in stock"
		}
		rows = append(rows, []string{p.SKU, p.Name, p.Brand, catalog.FormatPrice(p.Price), stock})
	}
	return rows
}

// Page returns the products of category from offset, a load's worth.
func Page(category string, offset int) []catalog.Product {
	p, _, _ := Catalog().Page(category, offset, PageSize)
	return p
}

var (
	rowRE  = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellRE = regexp.MustCompile(`(?s)<td>(.*?)</td>`)
)

// ParseRows returns the text of the td cells of each tr element in s, which
// is HTML, that carries no attributes. Rows with attributes, such as a row
// that loads more, and rows without td cells, such as a heading's, are left
// out.
func ParseRows(s string) [][]string {
	var rows [][]string
	for _, m := range rowRE.FindAllStringSubmatch(s, -1) {
		var cells []string
		for _, c := range cellRE.FindAllStringSubmatch(m[1], -1) {
			cells = append(cells, html.UnescapeString(c[1]))
		}
		if cells != nil {
			rows = append(rows, cells)
		}
	}
	return rows
}

// EqualRows reports whether a and b hold the same cells.
func EqualRows(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

// ID returns the id stem of category's elements on the page: its name in
// lower case.
func ID(category string) string { return strings.ToLower(category) }

// Serve serves a GET of path from h and returns what it wrote.
func Serve(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

// Load is one load the page can ask for, with its name for a subtest.
type Load struct {
	Name     string
	Category string
	Offset   int
}

// Loads are the loads every column is tested with: a tab's first, a second
// page, the last rows of a category, and a load at its end, which shows no
// rows.
func Loads() []Load {
	total := Total("Kitchen")
	return []Load{
		{"Garden's first", "Garden", 0},
		{"Kitchen's second", "Kitchen", PageSize},
		{"Kitchen's last ten", "Kitchen", total - 10},
		{"Kitchen at its end", "Kitchen", total},
	}
}

// Path returns the path that asks for l.
func (l Load) Path() string { return "/rows/" + l.Category + "?offset=" + strconv.Itoa(l.Offset) }

// CheckHandMade serves h requests the page never sends and checks each
// status: 404 for a category without a tab or no category, 400 for an
// offset that is missing, not a whole number, negative or past the
// category's end, and 200 for an offset at its end. None is a 500.
func CheckHandMade(t *testing.T, h http.Handler) {
	t.Helper()
	total := strconv.Itoa(Total("Kitchen"))
	past := strconv.Itoa(Total("Kitchen") + 1)
	tests := []struct {
		name, path string
		status     int
	}{
		{"an unknown category", "/rows/Nope?offset=0", http.StatusNotFound},
		{"a category in lower case", "/rows/kitchen?offset=0", http.StatusNotFound},
		{"a category without a tab", "/rows/Travel?offset=0", http.StatusNotFound},
		{"no category", "/rows/?offset=0", http.StatusNotFound},
		{"a negative offset", "/rows/Kitchen?offset=-1", http.StatusBadRequest},
		{"an offset that is not a number", "/rows/Kitchen?offset=x", http.StatusBadRequest},
		{"an offset as a fraction", "/rows/Kitchen?offset=2.5", http.StatusBadRequest},
		{"an offset too large for an int", "/rows/Kitchen?offset=99999999999999999999", http.StatusBadRequest},
		{"an empty offset", "/rows/Kitchen?offset=", http.StatusBadRequest},
		{"no offset", "/rows/Kitchen", http.StatusBadRequest},
		{"an offset past the end", "/rows/Kitchen?offset=" + past, http.StatusBadRequest},
		{"an offset at the end", "/rows/Kitchen?offset=" + total, http.StatusOK},
		{"a path not served", "/nothing", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := Serve(h, tt.path)
			if rec.Code != tt.status {
				t.Errorf("GET %s = %d %.80q, want %d", tt.path, rec.Code, rec.Body.String(), tt.status)
			}
		})
	}
}

// DatastarAnswer is a Datastar answer to a load, read from its events.
type DatastarAnswer struct {
	// RowsTo is the selector of the element the rows were appended to, or
	// "" when nothing was appended.
	RowsTo string
	// Rows holds the elements appended.
	Rows string
	// Patched holds the elements patched by their ids.
	Patched string
	// Removed holds the selectors of the elements removed.
	Removed []string
}

// ParseDatastar reads rec, a Datastar answer to a load, failing t unless it
// is a 200 event stream of datastar-patch-elements events, each of which
// appends, removes, or patches elements by id.
func ParseDatastar(t *testing.T, rec *httptest.ResponseRecorder) DatastarAnswer {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || ct != "text/event-stream" {
		t.Fatalf("answer %d %q %.80q, want 200 text/event-stream", rec.Code, ct, rec.Body.String())
	}
	var a DatastarAnswer
	for _, e := range ssetest.Parse(t, rec.Body.Bytes()) {
		if e.Name != "datastar-patch-elements" {
			t.Fatalf("event %q, want only datastar-patch-elements", e.Name)
		}
		var selector, mode string
		var elements []string
		for _, line := range strings.Split(e.Data, "\n") {
			k, v, _ := strings.Cut(line, " ")
			switch k {
			case "selector":
				selector = v
			case "mode":
				mode = v
			case "elements":
				elements = append(elements, v)
			default:
				t.Fatalf("data line %q in event %q", line, e.Data)
			}
		}
		switch {
		case mode == "append" && a.RowsTo == "":
			a.RowsTo, a.Rows = selector, strings.Join(elements, "\n")
		case mode == "remove" && len(elements) == 0:
			a.Removed = append(a.Removed, selector)
		case mode == "" && selector == "":
			a.Patched += strings.Join(elements, "\n")
		default:
			t.Fatalf("event %q: want rows appended once, elements removed, or elements patched by id", e.Data)
		}
	}
	return a
}

// CheckDatastarPage serves h the page of the Datastar column at base and
// checks it: the four tabs in order, the first panel shown and the others
// hidden, Kitchen's first rows and count line, no rows in the other panels,
// each panel's line for a failed load and its Try again button, which shows
// the element that loads more again and asks for the rows after those shown,
// and each panel's element that loads more the first time it comes into
// view: Kitchen's from its 26th product, each other's from its first.
func CheckDatastarPage(t *testing.T, h http.Handler, base string) {
	t.Helper()
	rec := Serve(h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	raw := rec.Body.String()
	body := html.UnescapeString(raw)
	CheckTabs(t, raw)
	for i, cat := range Tabs {
		id := ID(cat)
		panel := regexp.MustCompile(`<div role="tabpanel" id="` + id + `-panel" aria-labelledby="` + id + `-tab"([^>]*)>`).FindStringSubmatch(body)
		if panel == nil {
			t.Errorf("%s: no tab panel labelled by its tab", cat)
			continue
		}
		if hidden := strings.Contains(panel[1], `style="display: none"`); hidden != (i > 0) {
			t.Errorf("%s: panel hidden %v, want %v: %s", cat, hidden, i > 0, panel[0])
		}
		offset := 0
		if i == 0 {
			offset = PageSize
		}
		CheckPanel(t, raw, cat, offset)
		if want := `<p id="` + id + `-more" class="scroll-more" data-on-intersect__once="@get('` + base + "/rows/" + cat + "?offset=" + strconv.Itoa(offset) + "'"; !strings.Contains(body, want) {
			t.Errorf("%s: no element asks once for %s", cat, want)
		}
		if want := `data-on:click="document.getElementById('` + id + `-more').hidden = false; @get('` + base + "/rows/" + cat + "?offset=' + document.getElementById('" + id + "-rows').rows.length"; !strings.Contains(body, want) {
			t.Errorf("%s: Try again does not show the element that loads more and ask for the rows after those shown, %s", cat, want)
		}
	}
}

// CheckDatastarLoads serves h each of [Loads] and checks its answer: the
// rows appended to the category's rows, the count line patched by its id,
// and either the element that loads more, patched to ask once for the next
// rows, or, at the end, that element removed.
func CheckDatastarLoads(t *testing.T, h http.Handler, base string) {
	t.Helper()
	for _, l := range Loads() {
		t.Run(l.Name, func(t *testing.T) {
			a := ParseDatastar(t, Serve(h, l.Path()))
			id, products := ID(l.Category), Page(l.Category, l.Offset)
			if got, want := ParseRows(a.Rows), Rows(products); !EqualRows(got, want) {
				t.Errorf("rows appended:\n%q\nwant\n%q", got, want)
			}
			if len(products) > 0 && a.RowsTo != "#"+id+"-rows" {
				t.Errorf("rows appended to %q, want #%s-rows", a.RowsTo, id)
			}
			if len(products) == 0 && a.RowsTo != "" {
				t.Errorf("rows appended to %q at the end, want nothing appended", a.RowsTo)
			}
			shown := l.Offset + len(products)
			patched := html.UnescapeString(a.Patched)
			if want := `<span id="` + id + `-count">` + Status(l.Category, shown) + `</span>`; !strings.Contains(patched, want) {
				t.Errorf("patched %q, want the count line %q", patched, want)
			}
			if shown < Total(l.Category) {
				want := `<p id="` + id + `-more" class="scroll-more" data-on-intersect__once="@get('` + base + `/rows/` + l.Category + `?offset=` + strconv.Itoa(shown) + `'`
				if !strings.Contains(patched, want) || len(a.Removed) != 0 {
					t.Errorf("patched %q and removed %q, want %s… and nothing removed", patched, a.Removed, want)
				}
				return
			}
			if strings.Contains(patched, "data-on-intersect") || len(a.Removed) != 1 || a.Removed[0] != "#"+id+"-more" {
				t.Errorf("at the end: patched %q and removed %q, want nothing that loads more and #%s-more removed", patched, a.Removed, id)
			}
		})
	}
}

// CheckTabs checks that page, as served, holds the four tabs, in order, each
// a button that controls its panel.
func CheckTabs(t *testing.T, page string) {
	t.Helper()
	body := html.UnescapeString(page)
	var got []string
	for _, m := range regexp.MustCompile(`<button type="button" role="tab" id="([a-z]+)-tab" aria-controls="([a-z]+)-panel"[^>]*>([^<]*)</button>`).FindAllStringSubmatch(body, -1) {
		if m[1] != m[2] || m[1] != ID(m[3]) {
			t.Errorf("tab %q has id %s-tab and controls %s-panel", m[3], m[1], m[2])
		}
		got = append(got, m[3])
	}
	if strings.Join(got, ",") != strings.Join(Tabs, ",") {
		t.Errorf("tabs %q, want %q", got, Tabs)
	}
}

// CheckPanel checks the panel of cat in page, as served: the first offset
// products of cat as its rows, the count line for them when there are any,
// the line for a failed load and the Try again buttons.
func CheckPanel(t *testing.T, page, cat string, offset int) {
	t.Helper()
	id := ID(cat)
	body := html.UnescapeString(page)
	m := regexp.MustCompile(`(?s)id="` + id + `-panel"(.*?)(?:role="tabpanel"|</main>)`).FindStringSubmatch(page)
	if m == nil {
		t.Errorf("%s: no panel", cat)
		return
	}
	var products []catalog.Product
	if offset > 0 {
		products, _, _ = Catalog().Page(cat, 0, offset)
	}
	if got, want := ParseRows(m[1]), Rows(products); !EqualRows(got, want) {
		t.Errorf("%s: rows\n%q\nwant\n%q", cat, got, want)
	}
	count := ""
	if offset > 0 {
		count = Status(cat, offset)
	}
	if want := `<span id="` + id + `-count">` + count + `</span>`; !strings.Contains(body, want) {
		t.Errorf("%s: no count line %q", cat, want)
	}
	if want := `<span class="scroll-failed">` + Failed(cat) + `</span>`; !strings.Contains(body, want) {
		t.Errorf("%s: no line %q", cat, want)
	}
	if n := strings.Count(body, ">Try again</button>"); n != len(Tabs) {
		t.Errorf("%d Try again buttons, want %d", n, len(Tabs))
	}
}
