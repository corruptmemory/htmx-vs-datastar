package serversearch

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/serversearch/searchtest"
)

// answer is the status, Content-Type, datastar-* headers and body of one
// response.
type answer struct {
	status      int
	contentType string
	headers     string
	body        string
}

// requests covers every kind of answer to /search, each as the query string
// of its request: matches, no match, the prompt, a size not offered, no
// fields, and signals in place of the fields.
var requests = []struct {
	name, query string
}{
	{"matches", "q=wid&size=1000"},
	{"most of the catalog", "q=a&size=100000"},
	{"no match", "q=" + url.QueryEscape(`<b>&amp;"'`) + "&size=1000"},
	{"empty", "q=&size=10000"},
	{"a size not offered", "q=wid&size=5"},
	{"no fields", ""},
	{"signals in place of fields", "datastar=" + url.QueryEscape(`{"q":"wid","size":1000}`)},
}

// serve answers a GET of path from h.
func serve(h http.Handler, path string) answer {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	var headers []string
	for k, v := range rec.Header() {
		if strings.HasPrefix(strings.ToLower(k), "datastar-") {
			headers = append(headers, k+": "+strings.Join(v, ","))
		}
	}
	return answer{rec.Code, rec.Header().Get("Content-Type"), strings.Join(headers, "\n"), rec.Body.String()}
}

// TestSDKAndRawAnswerAlike sends the same requests to both Datastar columns:
// every answer must have the same status, Content-Type, datastar-* headers
// and body, and the pages must differ only in the column's name.
func TestSDKAndRawAnswerAlike(t *testing.T) {
	cat := searchtest.Catalog()
	sdk := dssdk.New("/x/serversearch/ds-sdk", cat)
	raw := dsraw.New("/x/serversearch/ds-raw", cat)

	sp, rp := serve(sdk, "/"), serve(raw, "/")
	if sp.status != http.StatusOK || sp.status != rp.status || sp.contentType != rp.contentType ||
		strings.ReplaceAll(rp.body, "ds-raw", "ds-sdk") != sp.body {
		t.Errorf("pages differ beyond the column name:\nds-sdk %d %s\nds-raw %d %s", sp.status, sp.body, rp.status, rp.body)
	}
	for _, r := range requests {
		s, w := serve(sdk, "/search?"+r.query), serve(raw, "/search?"+r.query)
		if s != w {
			t.Errorf("%s: ds-sdk %d %q %q %.200q\nds-raw %d %q %q %.200q", r.name,
				s.status, s.contentType, s.headers, s.body, w.status, w.contentType, w.headers, w.body)
		}
		if s.status != http.StatusOK || !strings.HasPrefix(s.contentType, "text/html") {
			t.Errorf("%s: ds-sdk answered %d %q, want 200 text/html", r.name, s.status, s.contentType)
		}
	}
}
