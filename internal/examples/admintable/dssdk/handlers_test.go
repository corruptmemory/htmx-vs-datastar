package dssdk

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// replaceUsers begins the event that replaces the table, without a morph.
const replaceUsers = "mode replace\nelements <section id=\"users\""

const (
	base = "/x/admintable/ds-sdk"
	sess = session.ID("0123456789abcdef0123456789abcdef")
	gone = "That user no longer exists."
)

func TestPageFromURL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		rec := serve(New(base, store), request(t.Context(), "GET", "/?sort=email&desc=1&page=2", ""))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		body := html.UnescapeString(rec.Body.String())
		want, err := store.List(sess, users.Query{Sort: users.SortEmail, Desc: true, Page: 2})
		if err != nil {
			t.Fatal(err)
		}
		inOrder(t, body, want.Users)
		for _, s := range []string{`"sort":"email"`, `"desc":true`, `"page":2`, `"selected":{}`, "Page 2 of 25",
			`data-on:popstate__window="@get('` + base + `/rows?back=1&' + location.search.slice(1), {filterSignals: {include: /^$/}})"`} {
			if !strings.Contains(body, s) {
				t.Errorf("page lacks %s", s)
			}
		}
		filter, section := strings.Index(body, `<div class="users-filters">`), strings.Index(body, `<section id="users"`)
		if filter < 0 || section < 0 || filter > section {
			t.Errorf("filter bar at %d, section at %d: want the filter bar before the section", filter, section)
		}
	})
}

// TestPageNormalizesURL opens the page at hand-edited or stale URLs, which
// must show the normalized query, never an error.
func TestPageNormalizesURL(t *testing.T) {
	long := strings.Repeat("a", 500)
	tests := []struct {
		name    string
		target  string
		want    users.Query
		present []string
	}{
		{"page, sort and role out of range", "/?page=999&sort=bogus&role=nobody", users.Query{Page: 25},
			[]string{"Page 25 of 25", `"sort":"name"`, `"role":""`, `"page":25`}},
		{"desc not a flag", "/?desc=maybe", users.Query{}, []string{`"desc":false`, "Page 1 of 25"}},
		{"q too long", "/?q=" + long, users.Query{Q: long[:users.MaxQuery]}, []string{`"q":"` + long[:users.MaxQuery] + `"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				rec := serve(New(base, store), request(t.Context(), "GET", tt.target, ""))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s = %d, want 200", tt.target, rec.Code)
				}
				body := html.UnescapeString(rec.Body.String())
				want, err := store.List(sess, tt.want)
				if err != nil {
					t.Fatal(err)
				}
				inOrder(t, body, want.Users)
				for _, s := range tt.present {
					if !strings.Contains(body, s) {
						t.Errorf("page lacks %s", s)
					}
				}
			})
		})
	}
}

func TestRowsPushesCanonicalURL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		events := stream(t, New(base, store), "GET", "/rows?datastar="+url.QueryEscape(`{"q":"ada","page":1}`), "")
		if len(events) != 3 {
			t.Fatalf("got %d events, want 3: %+v", len(events), events)
		}
		p, err := store.List(sess, users.Query{Q: "ada"})
		if err != nil {
			t.Fatal(err)
		}
		if e := events[0]; e.Name != "datastar-patch-signals" || e.Data != `signals {"desc":false,"edit":null,"page":1,"role":"","selected":null,"sort":"name"}` {
			t.Errorf("event 0: %q %q, want the query's signals without q, no selection and no edit signals", e.Name, e.Data)
		}
		if e := events[1]; e.Name != "datastar-patch-elements" || !strings.HasPrefix(e.Data, replaceUsers) {
			t.Errorf("event 1: %q %.60q, want #users replaced", e.Name, e.Data)
		}
		want := "selector body\nmode append\n" +
			`elements <script data-effect="el.remove()">history.pushState({}, "", "` + base + `/?q=ada")</script>`
		if e := events[2]; e.Name != "datastar-patch-elements" || e.Data != want {
			t.Errorf("event 2: %q %q, want %q", e.Name, e.Data, want)
		}
		inOrder(t, html.UnescapeString(events[1].Data), p.Users)
		for _, s := range []string{`users-filters`, `id="q"`, `id="role"`} {
			if strings.Contains(events[1].Data, s) {
				t.Errorf("the patch of #users has %s; the filter bar stays outside it", s)
			}
		}
	})
}

func TestRowsBackDoesNotPush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		// Back sends no signals: the query is the address's.
		events := stream(t, New(base, store), "GET", "/rows?back=1&sort=role&datastar="+url.QueryEscape(`{}`), "")
		if len(events) != 2 {
			t.Fatalf("got %d events, want 2: %+v", len(events), events)
		}
		if want := `signals {"desc":false,"edit":null,"page":1,"q":"","role":"","selected":null,"sort":"role"}`; events[0].Data != want {
			t.Errorf("signals %q, want %q", events[0].Data, want)
		}
		for _, e := range events {
			if strings.Contains(e.Data, "pushState") {
				t.Errorf("a Back request pushed: %q", e.Data)
			}
		}
	})
}

func TestRowsBadSignals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		rec := serve(New(base, store), request(t.Context(), "GET", "/rows?datastar=%7Bq:", ""))
		if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), "bad signals") {
			t.Errorf("GET /rows with bad signals = %d %q, want 400 bad signals", rec.Code, rec.Body.String())
		}
	})
}

// TestTableClearsTicksMadeInFlight ticks two boxes after the request has
// left, as a user does while a table request is in flight, then applies the
// answer's signal patches as the browser does. No key may stay in the
// selection, the table must be replaced, so that its boxes bind afresh,
// unticked, and a bulk action sent next must find nothing selected.
func TestTableClearsTicksMadeInFlight(t *testing.T) {
	tests := []struct {
		name    string
		page    int  // the page the request asks for
		carried bool // whether the request carried page 1's boxes, unticked
	}{
		{"next page", 2, true},
		{"same page", 1, true},
		{"boxes not carried", 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				h := New(base, store)
				p1, err := store.List(sess, users.Query{Page: 1})
				if err != nil {
					t.Fatal(err)
				}
				selected := map[string]any{}
				for _, u := range p1.Users {
					selected[key(u)] = false
				}
				browser := map[string]any{"page": 1, "selected": selected}
				sent := map[string]any{"page": tt.page}
				if tt.carried {
					sent["selected"] = maps.Clone(selected)
				}
				body, _ := json.Marshal(sent)
				selected[key(p1.Users[0])], selected[key(p1.Users[1])] = true, true

				for _, e := range stream(t, h, "GET", "/rows?datastar="+url.QueryEscape(string(body)), "") {
					if e.Name == "datastar-patch-elements" && strings.HasPrefix(e.Data, "elements <section") {
						t.Errorf("the table was morphed, which keeps its boxes and their ticks: %.60q", e.Data)
					}
					if e.Name != "datastar-patch-signals" {
						continue
					}
					var patch map[string]any
					if err := json.Unmarshal([]byte(strings.TrimPrefix(e.Data, "signals ")), &patch); err != nil {
						t.Fatal(err)
					}
					mergePatch(browser, patch)
				}
				if after, ok := browser["selected"]; ok {
					t.Errorf("after the patch the selection is %v, want it removed", after)
				}

				before := []users.User{p1.Users[0], p1.Users[1]}
				signals, _ := json.Marshal(browser)
				events := stream(t, h, "POST", "/bulk/deactivate", string(signals))
				if len(events) != 2 || !strings.Contains(events[1].Data, "Select at least one user.") {
					t.Errorf("bulk after the patch: %+v, want #users with Select at least one user.", events)
				}
				for _, u := range before {
					if got, _ := store.Get(sess, u.ID); got.Active != u.Active {
						t.Errorf("user %d active %v after the bulk action, want %v", u.ID, got.Active, u.Active)
					}
				}
			})
		})
	}
}

func TestEditSaveCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		h := New(base, store)
		u, err := store.Get(sess, 5)
		if err != nil {
			t.Fatal(err)
		}

		events := stream(t, h, "GET", "/users/5/edit", "")
		if len(events) != 2 {
			t.Fatalf("edit: got %d events, want 2: %+v", len(events), events)
		}
		edit, _ := json.Marshal(map[string]any{"edit": map[string]any{"u5": struct {
			Name  string `json:"name"`
			Email string `json:"email"`
			Role  string `json:"role"`
		}{u.Name, u.Email, string(u.Role)}}})
		if events[0].Name != "datastar-patch-signals" || events[0].Data != "signals "+string(edit) {
			t.Errorf("edit: event 0 %q %q, want signals %s", events[0].Name, events[0].Data, edit)
		}
		row := html.UnescapeString(events[1].Data)
		for _, s := range []string{`elements <tr id="user-5"`, `data-bind="edit.u5.name"`, `data-bind="edit.u5.email"`, `data-bind="edit.u5.role"`,
			`data-on:click="@put('` + base + `/users/5')"`, `data-on:click="@get('` + base + `/users/5')"`} {
			if !strings.Contains(row, s) {
				t.Errorf("edit row lacks %s", s)
			}
		}
		// The first field takes focus once patched in.
		focusOn(t, "edit row", row, `<input data-bind="edit.u5.name" aria-label="Name" data-init="el.focus()">`)

		// User 7's row is open for editing too; its signals are its own.
		other := `"u7":{"name":"Other Name","email":"other@example.com","role":"admin"}`
		// A failed save answers the edit row as HTML, which Datastar morphs
		// into the row with its id.
		row = html.UnescapeString(htmlAnswer(t, serve(h, request(t.Context(), "PUT", "/users/5", `{"edit":{"u5":{"name":"","email":"x","role":"viewer"},`+other+`}}`))))
		if !strings.HasPrefix(row, `<tr id="user-5"`) {
			t.Errorf("bad save: %.80q, want the edit row", row)
		}
		for _, s := range []string{"Enter a name.", "Enter an email address like name@example.com.", `data-bind="edit.u5.name"`} {
			if !strings.Contains(row, s) {
				t.Errorf("bad save: row lacks %s", s)
			}
		}
		if n := strings.Count(row, `aria-invalid="true"`); n != 2 {
			t.Errorf("bad save: %d fields marked invalid, want 2", n)
		}
		// Only an edit row that opens focuses its first field.
		if strings.Contains(row, "data-init") {
			t.Errorf("bad save: row has data-init: %q", row)
		}
		if got, _ := store.Get(sess, 5); got != u {
			t.Errorf("bad save changed the user to %+v", got)
		}

		u7, _ := store.Get(sess, 7)
		events = stream(t, h, "PUT", "/users/5", `{"edit":{"u5":{"name":"Ada Quill","email":"ada.quill@example.com","role":"admin"},`+other+`}}`)
		if len(events) != 2 {
			t.Fatalf("good save: got %d events, want 2: %+v", len(events), events)
		}
		row = html.UnescapeString(events[0].Data)
		if !strings.Contains(row, `elements <tr id="user-5"`) || !strings.Contains(row, "Ada Quill") || strings.Contains(row, "data-bind") && strings.Contains(row, "edit.") {
			t.Errorf("good save: %q, want the display row with the new name", row)
		}
		if want := `signals {"edit":{"u5":null}}`; events[1].Data != want {
			t.Errorf("good save: event 1 %q, want %q", events[1].Data, want)
		}
		focusOn(t, "good save", row, editButton)
		if got, _ := store.Get(sess, 5); got.Name != "Ada Quill" || got.Email != "ada.quill@example.com" || got.Role != users.RoleAdmin {
			t.Errorf("after the save: %+v", got)
		}
		if got, _ := store.Get(sess, 7); got != u7 {
			t.Errorf("saving user 5 changed user 7 to %+v", got)
		}

		events = stream(t, h, "GET", "/users/5", "")
		if len(events) != 2 || !strings.Contains(events[0].Data, `elements <tr id="user-5"`) || strings.Contains(events[0].Data, "edit.u5") ||
			events[1].Data != `signals {"edit":{"u5":null}}` {
			t.Fatalf("cancel: %+v, want the display row, then user 5's edit signals removed", events)
		}
		focusOn(t, "cancel", html.UnescapeString(events[0].Data), editButton)
	})
}

// TestTableClosesEditRows checks that a patch of the table, which shows no
// edit row, removes the edit signals, though GET /rows carries the query's
// signals alone and so never says whether a row is open.
func TestTableClosesEditRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		events := stream(t, New(base, store), "GET", "/rows?datastar="+url.QueryEscape(`{"q":"","role":"","sort":"name","desc":false,"page":1}`), "")
		if len(events) != 3 {
			t.Fatalf("got %d events, want 3: %+v", len(events), events)
		}
		if want := `signals {"desc":false,"edit":null,"page":1,"role":"","selected":null,"sort":"name"}`; events[0].Data != want {
			t.Errorf("signals %q, want %q", events[0].Data, want)
		}
	})
}

func TestDelete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		u, _ := store.Get(sess, 5)
		events := stream(t, New(base, store), "DELETE", "/users/5?datastar="+url.QueryEscape(`{"sort":"email","page":3}`), "")
		if len(events) != 2 {
			t.Fatalf("got %d events, want 2: %+v", len(events), events)
		}
		section := html.UnescapeString(events[1].Data)
		if !strings.HasPrefix(section, replaceUsers) || !strings.Contains(section, "Deleted "+u.Name+".") {
			t.Errorf("got %.80q, want #users with Deleted %s.", section, u.Name)
		}
		if !strings.Contains(section, "Page 3 of 25") {
			t.Error("the section left page 3")
		}
		if _, err := store.Get(sess, 5); err != users.ErrNotFound {
			t.Errorf("after the delete: Get = %v, want ErrNotFound", err)
		}
	})
}

// TestGoneUser sends each request about a user to one deleted first, as a
// second tab would; each answers with the table and a message.
func TestGoneUser(t *testing.T) {
	tests := []struct {
		method, path, body string
	}{
		{"GET", "/users/5/edit", ""},
		{"GET", "/users/5", ""},
		{"PUT", "/users/5", `{"edit":{"u5":{"name":"Ada Quill","email":"ada.quill@example.com","role":"admin"}}}`},
		{"DELETE", "/users/5", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				if _, err := store.Delete(sess, 5); err != nil {
					t.Fatal(err)
				}
				events := stream(t, New(base, store), tt.method, tt.path, tt.body)
				if len(events) != 2 {
					t.Fatalf("got %d events, want 2: %+v", len(events), events)
				}
				if events[0].Name != "datastar-patch-signals" {
					t.Errorf("event 0 is %q, want the signals", events[0].Name)
				}
				if d := events[1].Data; !strings.HasPrefix(d, replaceUsers) || !strings.Contains(d, gone) {
					t.Errorf("got %.80q, want #users with %q", d, gone)
				}
			})
		})
	}
}

func TestBulk(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		selected string
		code     int
		msg      string
		inactive []int
	}{
		{"deactivate two", "/bulk/deactivate", `{"u3":true,"u7":true,"u9":false}`, 200, "Deactivated 2 users.", []int{3, 7}},
		{"activate one", "/bulk/activate", `{"u3":true}`, 200, "Activated 0 users.", nil},
		{"none selected", "/bulk/deactivate", `{"u3":false}`, 200, "Select at least one user.", nil},
		{"unknown action", "/bulk/promote", `{"u3":true}`, 404, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				defer store.Close()
				if _, err := store.SetActive(sess, []int{3, 7, 9}, true); err != nil {
					t.Fatal(err)
				}
				rec := serve(New(base, store), request(t.Context(), "POST", tt.path, `{"selected":`+tt.selected+`}`))
				if rec.Code != tt.code {
					t.Fatalf("POST %s = %d, want %d", tt.path, rec.Code, tt.code)
				}
				if tt.code == 200 {
					events := ssetest.Parse(t, rec.Body.Bytes())
					if len(events) != 2 || !strings.Contains(events[1].Data, tt.msg) {
						t.Errorf("got %+v, want #users with %q", events, tt.msg)
					}
				}
				for _, id := range []int{3, 7, 9} {
					u, _ := store.Get(sess, id)
					if want := !slices.Contains(tt.inactive, id); u.Active != want {
						t.Errorf("user %d active %v, want %v", id, u.Active, want)
					}
				}
			})
		})
	}
}

func TestStoreClosed(t *testing.T) {
	tests := []struct {
		method, path, body string
	}{
		{"GET", "/", ""},
		{"GET", "/rows", ""},
		{"GET", "/users/5/edit", ""},
		{"GET", "/users/5", ""},
		{"PUT", "/users/5", `{"edit":{"u5":{"name":"A","email":"a@example.com","role":"admin"}}}`},
		{"DELETE", "/users/5", ""},
		{"POST", "/bulk/activate", `{"selected":{"u3":true}}`},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := users.NewStore(clock.System{}, 1)
				store.Close()
				if rec := serve(New(base, store), request(t.Context(), tt.method, tt.path, tt.body)); rec.Code != http.StatusServiceUnavailable {
					t.Errorf("%s %s on a closed store = %d, want 503", tt.method, tt.path, rec.Code)
				}
			})
		})
	}
}

// TestStreamSetupFailure pins the SDK's answer to a response that cannot
// stream: datastar.NewSSE panics, which chi's Recoverer in cmd/app turns
// into a 500 and a logged stack trace.
func TestStreamSetupFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		defer func() {
			if recover() == nil {
				t.Error("GET /rows on a writer that cannot flush did not panic")
			}
		}()
		New(base, store).ServeHTTP(ssetest.NoFlush{ResponseWriter: httptest.NewRecorder()}, request(t.Context(), "GET", "/rows", ""))
	})
}

// editButton is the Edit button of user 5's display row, which takes focus
// once patched in: as a new element, or as a morphed one that gains the
// attribute.
const editButton = `<button data-on:click="@get('` + base + `/users/5/edit')" data-init="el.focus()">Edit</button>`

// focusOn fails t unless row, the answer named what, holds tag and focuses
// nothing else.
func focusOn(t *testing.T, what, row, tag string) {
	t.Helper()
	if !strings.Contains(row, tag) {
		t.Errorf("%s: row lacks %s: %q", what, tag, row)
	}
	if n := strings.Count(row, "data-init"); n != 1 {
		t.Errorf("%s: data-init appears %d times, want once", what, n)
	}
}

// inOrder fails t unless body holds a row for each of us, in order, or,
// when us is empty, says that no users match.
func inOrder(t *testing.T, body string, us []users.User) {
	t.Helper()
	if len(us) == 0 && !strings.Contains(body, "No users match.") {
		t.Error("no rows, and no message saying so")
	}
	last := -1
	for _, u := range us {
		i := strings.Index(body, `<tr id="user-`+strconv.Itoa(u.ID)+`"`)
		if i < 0 {
			t.Errorf("no row for user %d", u.ID)
			continue
		}
		if i < last {
			t.Errorf("user %d is out of order", u.ID)
		}
		last = i
	}
	if n := strings.Count(body, `<tr id="user-`); n != len(us) {
		t.Errorf("%d rows, want %d", n, len(us))
	}
}

// key returns u's key in the selected signal.
func key(u users.User) string { return "u" + strconv.Itoa(u.ID) }

// mergePatch applies patch to dst as the browser applies a
// datastar-patch-signals event: a JSON merge patch, in which null removes a
// key.
func mergePatch(dst, patch map[string]any) {
	for k, v := range patch {
		switch v := v.(type) {
		case nil:
			delete(dst, k)
		case map[string]any:
			sub, ok := dst[k].(map[string]any)
			if !ok {
				sub = map[string]any{}
				dst[k] = sub
			}
			mergePatch(sub, v)
		default:
			dst[k] = v
		}
	}
}

// htmlAnswer returns the body of rec, failing t unless it is a 200
// text/html answer with no datastar-mode header, which Datastar patches as
// elements, each by its id in the default mode.
func htmlAnswer(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type %q, want text/html", ct)
	}
	if mode := rec.Header().Get("datastar-mode"); mode != "" {
		t.Errorf("datastar-mode %q, want none: the default mode", mode)
	}
	return rec.Body.String()
}

// stream serves a request in the test's session from h and returns the
// events it sent.
func stream(t *testing.T, h http.Handler, method, path, body string) []sse.Event {
	t.Helper()
	rec := serve(h, request(t.Context(), method, path, body))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s = %d %q, want 200", method, path, rec.Code, rec.Body.String())
	}
	return ssetest.Parse(t, rec.Body.Bytes())
}

// request returns a request for path in the test's session, carrying body
// when it is not empty, with ctx as its context.
func request(ctx context.Context, method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	return httptest.NewRequest(method, path, r).WithContext(session.With(ctx, sess))
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
