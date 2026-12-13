package admintable

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/admintable/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// step is one request of the sequence both Datastar columns answer.
type step struct {
	name, method, path, body string
}

// q returns path with signals as its datastar query parameter.
func q(path, signals string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "datastar=" + url.QueryEscape(signals)
}

// steps covers every route: a filter, Back, an edit that fails and then
// saves, a cancel, a delete, a bulk action and a request for a user
// already gone.
var steps = []step{
	{"rows", "GET", q("/rows", `{"q":"ada","role":"","sort":"email","desc":true,"page":1,"selected":{"u3":true}}`), ""},
	{"back", "GET", q("/rows?back=1&q=ada&page=2", `{"q":"ada","page":1,"selected":{}}`), ""},
	{"edit", "GET", q("/users/5/edit", `{"page":1}`), ""},
	{"put bad", "PUT", "/users/5", `{"edit":{"u5":{"name":"","email":"x","role":"viewer"}}}`},
	{"put good", "PUT", "/users/5", `{"edit":{"u5":{"name":"Ada Quill","email":"ada.quill@example.com","role":"admin"}}}`},
	{"cancel", "GET", "/users/5", ""},
	{"delete", "DELETE", q("/users/5", `{"sort":"email","page":3,"selected":{"u9":true}}`), ""},
	{"bulk", "POST", "/bulk/deactivate", `{"page":1,"selected":{"u3":true,"u7":true,"u9":false}}`},
	{"gone", "GET", "/users/5/edit", ""},
}

// served is what one column's handler sent: the page, then the answer to
// each step.
type served struct {
	page  string
	steps []answer
}

// answer is the status, Content-Type and body of one response.
type answer struct {
	status      int
	contentType string
	body        []byte
}

// serve runs the steps in one session against a handler newHandler builds
// over a fresh store seeded with seed, in a bubble of its own, so each
// column's store sees the same fake time.
func serve(t *testing.T, seed uint64, newHandler func(*users.Store) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, seed)
		defer store.Close()
		h := newHandler(store)
		ctx := session.With(t.Context(), "0123456789abcdef0123456789abcdef")
		do := func(method, path, body string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body)))
			return rec
		}
		out.page = do("GET", "/?sort=email&page=2", "").Body.String()
		for _, s := range steps {
			rec := do(s.method, s.path, s.body)
			if rec.Code != http.StatusOK {
				t.Errorf("%s: %s %s = %d %q", s.name, s.method, s.path, rec.Code, rec.Body.String())
			}
			out.steps = append(out.steps, answer{rec.Code, rec.Header().Get("Content-Type"), rec.Body.Bytes()})
		}
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the steps against both Datastar
// columns: every answer must have the same status and Content-Type, a
// stream the same events and any other answer the same body, once the
// column's name is set aside.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	const seed = 7
	sdk := serve(t, seed, func(s *users.Store) http.Handler { return dssdk.New("/x/admintable/ds-sdk", s) })
	raw := serve(t, seed, func(s *users.Store) http.Handler { return dsraw.New("/x/admintable/ds-raw", s) })

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	for i, s := range steps {
		sa, ra := sdk.steps[i], raw.steps[i]
		if sa.status != ra.status || sa.contentType != ra.contentType {
			t.Errorf("%s: ds-sdk %d %q, ds-raw %d %q", s.name, sa.status, sa.contentType, ra.status, ra.contentType)
			continue
		}
		if !strings.HasPrefix(sa.contentType, "text/event-stream") {
			if got := strings.ReplaceAll(string(ra.body), "ds-raw", "ds-sdk"); got != string(sa.body) {
				t.Errorf("%s: bodies differ beyond the column name:\nds-sdk %s\nds-raw %s", s.name, sa.body, ra.body)
			}
			continue
		}
		se := ssetest.Parse(t, sa.body)
		re := ssetest.Parse(t, ra.body)
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", s.name)
		}
		for j := range re {
			re[j].Data = strings.ReplaceAll(re[j].Data, "ds-raw", "ds-sdk")
		}
		if !reflect.DeepEqual(se, re) {
			t.Errorf("%s: events differ beyond the column name:\nds-sdk %+v\nds-raw %+v", s.name, se, re)
		}
	}
	// A failed save answers HTML; the filter pushes its URL; Back does not.
	if ct := sdk.steps[3].contentType; !strings.HasPrefix(ct, "text/html") {
		t.Errorf("put bad answered %q, want text/html", ct)
	}
	if rows := ssetest.Parse(t, sdk.steps[0].body); len(rows) != 3 || !strings.Contains(rows[2].Data, `history.pushState({}, "", "/x/admintable/ds-sdk/?desc=1&q=ada&sort=email")`) {
		t.Errorf("rows sent %+v, want a pushState of the canonical URL last", rows)
	}
	if back := ssetest.Parse(t, sdk.steps[1].body); len(back) != 2 || !strings.Contains(back[0].Data, `"page":2,"q":"ada"`) {
		t.Errorf("back sent %+v, want the table and the address's query, q included, as signals", back)
	}
}
