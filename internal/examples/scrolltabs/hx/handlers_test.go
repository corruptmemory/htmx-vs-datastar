package hx

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/scrolltest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// base is where the tests serve the handler.
const base = "/x/scrolltabs/htmx"

func TestPage(t *testing.T) {
	rec := scrolltest.Serve(New(base, scrolltest.Catalog()), "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	scrolltest.CheckTabs(t, rec.Body.String())
	for i, cat := range scrolltest.Tabs {
		id := scrolltest.ID(cat)
		selected, tabindex := "false", "-1"
		if i == 0 {
			selected, tabindex = "true", "0"
		}
		tab := `<button type="button" role="tab" id="` + id + `-tab" aria-controls="` + id + `-panel" aria-selected="` + selected + `" tabindex="` + tabindex + `">` + cat + `</button>`
		if !strings.Contains(body, tab) {
			t.Errorf("%s: no tab %s", cat, tab)
		}
		panel := regexp.MustCompile(`<div role="tabpanel" id="` + id + `-panel" aria-labelledby="` + id + `-tab"([^>]*)>`).FindStringSubmatch(body)
		if panel == nil {
			t.Errorf("%s: no tab panel labelled by its tab", cat)
			continue
		}
		if hidden := regexp.MustCompile(`\shidden(\s|$|=)`).MatchString(panel[1]); hidden != (i > 0) {
			t.Errorf("%s: panel hidden %v, want %v: %s", cat, hidden, i > 0, panel[0])
		}
		offset := 0
		if i == 0 {
			offset = scrolltest.PageSize
		}
		scrolltest.CheckPanel(t, rec.Body.String(), cat, offset)
		if want := `<tr class="scroll-more" hx-get="` + base + "/rows/" + cat + "?offset=" + strconv.Itoa(offset) + `" hx-trigger="revealed" hx-swap="outerHTML">`; !strings.Contains(body, want) {
			t.Errorf("%s: no row asks once for its rows, %s", cat, want)
		}
	}
}

// TestTryAgain checks that each panel's Try again shows the row that loads
// more again, so the failure line and the button give way to "Loading
// more…" while the load is open, and sends that row's own request.
func TestTryAgain(t *testing.T) {
	rec := scrolltest.Serve(New(base, scrolltest.Catalog()), "/")
	want := `<button type="button" class="button" hx-on:click="let m = this.closest('[role=tabpanel]').querySelector('.scroll-more'); m.hidden = false; htmx.ajax('GET', m.getAttribute('hx-get'), {source: m})">Try again</button>`
	if n := strings.Count(html.UnescapeString(rec.Body.String()), want); n != len(scrolltest.Tabs) {
		t.Errorf("%d Try again buttons %s, want %d", n, want, len(scrolltest.Tabs))
	}
}

func TestLoads(t *testing.T) {
	h := New(base, scrolltest.Catalog())
	for _, l := range scrolltest.Loads() {
		t.Run(l.Name, func(t *testing.T) {
			rec := scrolltest.Serve(h, l.Path())
			if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
				t.Fatalf("answer %d %q %.80q, want 200 text/html", rec.Code, ct, rec.Body.String())
			}
			body := html.UnescapeString(rec.Body.String())
			products := scrolltest.Page(l.Category, l.Offset)
			if got, want := scrolltest.ParseRows(rec.Body.String()), scrolltest.Rows(products); !scrolltest.EqualRows(got, want) {
				t.Errorf("rows:\n%q\nwant\n%q", got, want)
			}
			shown := l.Offset + len(products)
			id := scrolltest.ID(l.Category)
			if want := `<span id="` + id + `-count" hx-swap-oob="true">` + scrolltest.Status(l.Category, shown) + `</span>`; !strings.Contains(body, want) {
				t.Errorf("answer %q, want the count line out of band, %q", body, want)
			}
			more := `hx-get="` + base + "/rows/" + l.Category + "?offset=" + strconv.Itoa(shown) + `"`
			if shown < scrolltest.Total(l.Category) {
				if !strings.Contains(body, more) || strings.Count(body, "hx-get=") != 1 {
					t.Errorf("answer %q, want one element that asks for %s", body, more)
				}
			} else if strings.Contains(body, "hx-get=") {
				t.Errorf("answer at the end %q, want nothing that loads more", body)
			}
		})
	}
}

func TestHandMade(t *testing.T) {
	scrolltest.CheckHandMade(t, New(base, scrolltest.Catalog()))
}

// TestWriteFailureLogged breaks the answer's write, for the page and a
// load: one log line names the example, the column and the path, and none
// when the client has gone.
func TestWriteFailureLogged(t *testing.T) {
	buf := ssetest.CaptureLog(t)
	h := New(base, scrolltest.Catalog())
	for _, path := range []string{"/", "/rows/Kitchen?offset=25"} {
		name, _, _ := strings.Cut(path, "?")
		buf.Reset()
		h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if got := buf.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "scrolltabs htmx "+name+":") {
			t.Errorf("%s, live context: log %q, want one line naming scrolltabs htmx %s", path, got, name)
		}
		buf.Reset()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, httptest.NewRequestWithContext(ctx, "GET", path, nil))
		if buf.Len() != 0 {
			t.Errorf("%s, canceled context: log %q, want none", path, buf.String())
		}
	}
}
