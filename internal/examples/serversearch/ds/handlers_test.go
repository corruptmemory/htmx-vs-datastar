package ds

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/catalog"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/searchtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// base and column are where the tests serve the handler: the ds-sdk column.
const (
	base   = "/x/serversearch/ds-sdk"
	column = "ds-sdk"
)

func TestPage(t *testing.T) {
	rec := serve(New(base, searchtest.Catalog(), column), "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, s := range []string{
		`<form class="search-bar" data-indicator:_submitting data-on:submit="@get('` + base + `/search', {contentType: 'form'})">`,
		`<label>Search <input type="search" name="q" data-indicator:_typing data-on:input__debounce.200ms="@get('` + base + `/search', {contentType: 'form'})"></label>`,
		`<select name="size" data-indicator:_sizing data-on:change="@get('` + base + `/search', {contentType: 'form'})">`,
		`<span class="search-busy" style="display: none" data-show="$_typing || $_sizing || $_submitting">`,
		`<option value="1000">1,000</option><option value="10000">10,000</option><option value="100000" selected>100,000</option>`,
		`<p id="status" role="status">Search 100,000 products by SKU, name, brand or category.</p>`,
		`<tbody id="rows"></tbody>`,
	} {
		if !strings.Contains(body, s) {
			t.Errorf("page lacks %s", s)
		}
	}
}

func TestSearch(t *testing.T) {
	cat := searchtest.Catalog()
	sku := cat.Search("PN-", 1000).Hits[0].Product.SKU
	tests := []struct {
		name string
		q    string
		size int
		rows int // the rows the answer must hold
	}{
		{"matches", "wid", 1000, -1},
		{"one match", sku, 1000, 1},
		{"a few matches", sku[:len(sku)-2], 1000, -1},
		{"no match", "zzzz", 1000, 0},
		{"empty", "", 1000, 0},
		{"most of the catalog", "a", catalog.DefaultSize, catalog.Limit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := cat.Search(tt.q, tt.size)
			status, rows := ask(t, form(tt.q, strconv.Itoa(tt.size)))
			if w := html.EscapeString(searchtest.Status(want)); status != w {
				t.Errorf("status %q, want %q", status, w)
			}
			got := searchtest.ParseRows(rows)
			if tt.rows >= 0 && len(got) != tt.rows {
				t.Errorf("%d rows, want %d", len(got), tt.rows)
			}
			if w := searchtest.Rows(want); !equalRows(got, w) {
				t.Errorf("rows:\n%q\nwant\n%q", got, w)
			}
			if tt.name == "a few matches" && (want.Total < 2 || want.Total > catalog.Limit) {
				t.Errorf("%q matches %d products; the row needs 2 to %d", tt.q, want.Total, catalog.Limit)
			}
			if tt.rows > 0 && !strings.Contains(rows, "<mark>") {
				t.Error("no match is marked")
			}
		})
	}
}

func TestSearchEscapes(t *testing.T) {
	status, rows := ask(t, form(`<b>&amp;"'`, "1000"))
	if want := "No products match “&lt;b&gt;&amp;amp;&#34;&#39;”."; status != want {
		t.Errorf("status %q, want %q", status, want)
	}
	if rows != "" {
		t.Errorf("rows %q, want none", rows)
	}

	brand, spelled := searchtest.AmpersandBrand()
	if brand == "" {
		t.Fatal("no brand holds an ampersand")
	}
	_, rows = ask(t, form(strings.ToLower(spelled), strconv.Itoa(catalog.DefaultSize)))
	got := searchtest.ParseRows(rows)
	if len(got) == 0 {
		t.Fatalf("searching %q found no rows", spelled)
	}
	i := strings.Index(brand, spelled)
	want := html.EscapeString(brand[:i]) + "<mark>" + strings.ReplaceAll(spelled, "&", "&amp;") + "</mark>" + html.EscapeString(brand[i+len(spelled):])
	for _, cells := range got {
		if len(cells) != 6 || cells[2] != want {
			t.Fatalf("row %q, want the brand cell %q", cells, want)
		}
		if strings.Count(cells[2], "&") != 1 || strings.Count(cells[2], "&amp;") != 1 {
			t.Fatalf("brand cell %q, want one ampersand, written &amp;", cells[2])
		}
	}
}

func TestSearchHandMade(t *testing.T) {
	cat := searchtest.Catalog()
	prompt := searchtest.Status(cat.Search("", catalog.DefaultSize))
	long := strings.Repeat("z", 10000)
	tests := []struct {
		name   string
		query  string // the request's query string
		status string // the status line's text
	}{
		{"a size not offered", "q=&size=5000", prompt},
		{"a negative size", "q=&size=-1000", prompt},
		{"a size that is not a number", "q=&size=many", prompt},
		{"a size as a fraction", "q=&size=1000.5", prompt},
		{"no size", "q=", prompt},
		{"nothing", "", prompt},
		{"signals in place of fields", "datastar=" + url.QueryEscape(`{"q":"wid","size":1000}`), prompt},
		{"a long query", form(long, "1000"), "No products match “" + long[:catalog.MaxQuery] + "”."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, rows := ask(t, tt.query)
			if status != html.EscapeString(tt.status) || rows != "" {
				t.Errorf("status %.120q and rows %.80q, want %.120q and none", status, rows, tt.status)
			}
		})
	}
}

// TestWriteFailureLogged breaks the answer's write, for the page and a
// search, in each Datastar column: one log line names the example, the
// column the handler was given and the path, and none when the client has
// gone.
func TestWriteFailureLogged(t *testing.T) {
	cat := searchtest.Catalog()
	buf := ssetest.CaptureLog(t)
	for _, col := range []string{"ds-sdk", "ds-raw"} {
		h := New("/x/serversearch/"+col, cat, col)
		for _, path := range []string{"/", "/search?" + form("wid", "1000")} {
			buf.Reset()
			h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
			name := path
			if i := strings.IndexByte(name, '?'); i >= 0 {
				name = name[:i]
			}
			if n := strings.Count(buf.String(), "\n"); n != 1 || !strings.Contains(buf.String(), "serversearch "+col+" "+name+":") {
				t.Errorf("%s %s, live context: log %q, want one line naming serversearch %s %s", col, path, buf.String(), col, name)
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

// form returns the query string the page's form sends for the query q at
// size.
func form(q, size string) string {
	return url.Values{"q": {q}, "size": {size}}.Encode()
}

// answerRE matches an answer to a search: the rows' section, then the
// status line, each patched by its id.
var answerRE = regexp.MustCompile(`(?s)^<tbody id="rows">(.*)</tbody><p id="status" role="status">(.*)</p>$`)

// ask serves GET /search with the query string query, as the page's form
// sends it, and returns the status line's HTML and the rows' HTML.
func ask(t *testing.T, query string) (status, rows string) {
	t.Helper()
	return parse(t, serve(New(base, searchtest.Catalog(), column), "/search?"+query))
}

// parse returns the status line's HTML and the rows' HTML of rec, failing t
// unless it is a 200 text/html answer that patches both by id.
func parse(t *testing.T, rec *httptest.ResponseRecorder) (status, rows string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("answer %d %q %.80q, want 200 text/html", rec.Code, ct, rec.Body.String())
	}
	for _, h := range []string{"datastar-selector", "datastar-mode"} {
		if v := rec.Header().Get(h); v != "" {
			t.Errorf("answer sets %s %q, want elements patched by id", h, v)
		}
	}
	m := answerRE.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("answer %.200q is not the rows then the status line", rec.Body.String())
	}
	return m[2], m[1]
}

// equalRows reports whether a and b hold the same cells.
func equalRows(a, b [][]string) bool {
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

// serve serves a GET of path from h and returns what it wrote.
func serve(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}
