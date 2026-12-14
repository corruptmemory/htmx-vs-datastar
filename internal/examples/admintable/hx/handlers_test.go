package hx

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	base = "/x/admintable/htmx"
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
		for _, s := range []string{"<html", "Page 2 of 25", `<form id="filters"`,
			`<input type="hidden" name="desc" value="1">`, `<input type="hidden" name="page" value="2">`, `<input type="hidden" name="sort" value="email">`} {
			if !strings.Contains(body, s) {
				t.Errorf("page lacks %s", s)
			}
		}
		form, section := strings.Index(body, `<form id="filters"`), strings.Index(body, `<section id="users"`)
		if form < 0 || section < 0 || form > section || strings.Index(body, "</form>") > section {
			t.Errorf("filter form at %d, section at %d: want the form whole before the section", form, section)
		}
	})
}

// TestRowsLeavesFilterAlone checks that a table the filter asks for does not
// hold the filter's fields, so that the swap leaves alone what the user goes
// on typing, while the section still holds the query the row actions send.
func TestRowsLeavesFilterAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		rec := serve(New(base, store), request(t.Context(), "GET", "/rows?q=ada&role=&sort=email&page=1", ""))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /rows = %d, want 200", rec.Code)
		}
		body := html.UnescapeString(rec.Body.String())
		for _, s := range []string{`id="filters"`, `id="q"`, `id="role"`} {
			if strings.Contains(body, s) {
				t.Errorf("section has %s", s)
			}
		}
		if want := `<div id="query" hidden><input type="hidden" name="sort" value="email"></div>`; !strings.Contains(body, want) {
			t.Errorf("section lacks %s", want)
		}
		// The rows' actions inherit the fields they send from the body.
		if want := `<tbody hx-include:inherited="#filters, #query">`; !strings.Contains(body, want) {
			t.Errorf("section lacks %s", want)
		}
		if n := strings.Count(body, "hx-include="); n != 2 {
			t.Errorf("%d hx-include attributes, want 2: the bulk buttons'", n)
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
		absent  []string
	}{
		{"page, sort and role out of range", "/?page=999&sort=bogus&role=nobody", users.Query{Page: 25},
			[]string{"Page 25 of 25", `<input type="hidden" name="page" value="25">`}, []string{`name="sort"`, `value="nobody"`}},
		{"desc not a flag", "/?desc=maybe", users.Query{}, []string{"Page 1 of 25"}, []string{`name="desc"`}},
		{"q too long", "/?q=" + long, users.Query{Q: long[:users.MaxQuery]},
			[]string{`name="q" maxlength="100" value="` + long[:users.MaxQuery] + `"`}, []string{long[:users.MaxQuery+1]}},
		{"q padded", "/?q=%20ada%20", users.Query{Q: "ada"}, []string{`value="ada"`}, []string{`value=" ada "`}},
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
				for _, s := range tt.absent {
					if strings.Contains(body, s) {
						t.Errorf("page has %s", s)
					}
				}
			})
		})
	}
}

// links matches a link of the section: its href, then its hx-get.
var links = regexp.MustCompile(`<a href="([^"]*)" hx-get="([^"]*)"`)

func TestRowsHXPushURL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		rec := serve(New(base, store), request(t.Context(), "GET", "/rows?q=ada", ""))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /rows = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("HX-Push-Url"); got != base+"/?q=ada" {
			t.Errorf("HX-Push-Url %q, want %q", got, base+"/?q=ada")
		}
		body := html.UnescapeString(rec.Body.String())
		if !strings.HasPrefix(body, `<section id="users"`) || strings.Contains(body, "<html") {
			t.Errorf("body %.80q, want the section alone", body)
		}
		found := links.FindAllStringSubmatch(body, -1)
		// Four sort headers and Next; "ada" matches fewer than two pages
		// only if Previous and Next are both missing, which the seed rules
		// out.
		if len(found) < 5 {
			t.Fatalf("%d links, want at least 5: %q", len(found), found)
		}
		for _, m := range found {
			href, get := m[1], m[2]
			hq, ok1 := strings.CutPrefix(href, base+"/")
			gq, ok2 := strings.CutPrefix(get, base+"/rows")
			if !ok1 || !ok2 || hq != gq || !strings.Contains(hq, "q=ada") {
				t.Errorf("link href %q, hx-get %q: want %s/ and %s/rows with the same query, holding q=ada", href, get, base, base)
			}
		}
		if want := `href="` + base + `/?q=ada&sort=email"`; !strings.Contains(body, want) {
			t.Errorf("section lacks the email sort link %s", want)
		}
	})
}

func TestHistoryRestoreIsFullPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		r := request(t.Context(), "GET", "/?page=2", "")
		r.Header.Set("HX-Request", "true")
		r.Header.Set("HX-History-Restore-Request", "true")
		rec := serve(New(base, store), r)
		body := html.UnescapeString(rec.Body.String())
		if rec.Code != http.StatusOK || !strings.Contains(body, "<html") || !strings.Contains(body, "Page 2 of 25") {
			t.Errorf("history restore = %d %.80q, want the full page at page 2", rec.Code, body)
		}
	})
}

func TestEditSaveCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		h := New(base, store)
		u, _ := store.Get(sess, 5)

		row := body(t, h, "GET", "/users/5/edit?q=ada&role=&sort=email", "", http.StatusOK)
		for _, s := range []string{`<tr id="user-5"`, `name="name" value="` + u.Name + `"`, `name="email" value="` + u.Email + `"`,
			`<option value="` + string(u.Role) + `" selected>`, `hx-put="` + base + `/users/5?q=ada&sort=email"`, `hx-get="` + base + `/users/5"`} {
			if !strings.Contains(row, s) {
				t.Errorf("edit row lacks %s", s)
			}
		}
		focusOn(t, "edit row", row, `<input name="name" value="`+u.Name+`" aria-label="Name" autofocus>`)

		row = body(t, h, "PUT", "/users/5?q=ada", "name=Ada+Quill&email=ada.quill%40example.com&role=admin", http.StatusOK)
		if !strings.HasPrefix(row, `<tr id="user-5"`) || !strings.Contains(row, "Ada Quill") || strings.Contains(row, `name="name"`) {
			t.Errorf("save: %q, want the display row with the new name", row)
		}
		focusOn(t, "save", row, editButton)
		if got, _ := store.Get(sess, 5); got.Name != "Ada Quill" || got.Role != users.RoleAdmin {
			t.Errorf("after the save: %+v", got)
		}

		row = body(t, h, "GET", "/users/5", "", http.StatusOK)
		if !strings.HasPrefix(row, `<tr id="user-5"`) || strings.Contains(row, `name="name"`) {
			t.Errorf("cancel: %q, want the display row", row)
		}
		focusOn(t, "cancel", row, editButton)
	})
}

// TestPutInvalid422 checks a failed save's answer: 422 with the edit row and
// its messages, which HX-Reswap has htmx morph into the row, keeping the
// focused Save, and nothing in it marked autofocus.
func TestPutInvalid422(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		u, _ := store.Get(sess, 5)
		rec := serve(New(base, store), request(t.Context(), "PUT", "/users/5?sort=role", "name=&email=x&role=viewer"))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("PUT = %d %q, want 422", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("HX-Reswap"); got != "outerMorph" {
			t.Errorf("HX-Reswap %q, want outerMorph", got)
		}
		row := html.UnescapeString(rec.Body.String())
		for _, s := range []string{`<tr id="user-5"`, "Enter a name.", "Enter an email address like name@example.com.",
			`name="email" value="x"`, `hx-put="` + base + `/users/5?sort=role"`} {
			if !strings.Contains(row, s) {
				t.Errorf("row lacks %s", s)
			}
		}
		if n := strings.Count(row, `aria-invalid="true"`); n != 2 {
			t.Errorf("%d fields marked invalid, want 2", n)
		}
		if strings.Contains(row, "autofocus") {
			t.Errorf("invalid save: row marks autofocus: %q", row)
		}
		if got, _ := store.Get(sess, 5); got != u {
			t.Errorf("an invalid save changed the user to %+v", got)
		}
	})
}

func TestDelete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := users.NewStore(clock.System{}, 1)
		defer store.Close()
		u, _ := store.Get(sess, 5)
		section := body(t, New(base, store), "DELETE", "/users/5?sort=email&page=3", "", http.StatusOK)
		if !strings.HasPrefix(section, `<section id="users"`) || !strings.Contains(section, "Deleted "+u.Name+".") || !strings.Contains(section, "Page 3 of 25") {
			t.Errorf("got %.80q, want #users at page 3 with Deleted %s.", section, u.Name)
		}
		if _, err := store.Get(sess, 5); err != users.ErrNotFound {
			t.Errorf("after the delete: Get = %v, want ErrNotFound", err)
		}
	})
}

// TestHXGoneUserAndBulk sends each request about a user to one deleted
// first, as a second tab would, then the bulk actions, as form values.
func TestHXGoneUserAndBulk(t *testing.T) {
	t.Run("gone", func(t *testing.T) {
		tests := []struct {
			method, path, body string
		}{
			{"GET", "/users/5/edit?sort=email", ""},
			{"GET", "/users/5?sort=email", ""},
			{"PUT", "/users/5?sort=email", "name=Ada+Quill&email=ada.quill%40example.com&role=admin"},
			{"DELETE", "/users/5?sort=email", ""},
		}
		for _, tt := range tests {
			t.Run(tt.method, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store := users.NewStore(clock.System{}, 1)
					defer store.Close()
					if _, err := store.Delete(sess, 5); err != nil {
						t.Fatal(err)
					}
					rec := serve(New(base, store), request(t.Context(), tt.method, tt.path, tt.body))
					got := html.UnescapeString(rec.Body.String())
					if rec.Code != http.StatusOK || !strings.HasPrefix(got, `<section id="users"`) || !strings.Contains(got, gone) {
						t.Errorf("got %d %.80q, want #users with %q", rec.Code, got, gone)
					}
					if !strings.Contains(got, `<input type="hidden" name="sort" value="email">`) {
						t.Error("the section lost the query")
					}
					if rt := rec.Header().Get("HX-Retarget"); rt != "#users" {
						t.Errorf("HX-Retarget %q, want #users", rt)
					}
				})
			})
		}
	})
	t.Run("bulk", func(t *testing.T) {
		tests := []struct {
			name     string
			path     string
			form     string
			code     int
			msg      string
			inactive []int
		}{
			{"deactivate two", "/bulk/deactivate", "id=3&id=7&sort=email", 200, "Deactivated 2 users.", []int{3, 7}},
			{"activate one", "/bulk/activate", "id=3", 200, "Activated 0 users.", nil},
			{"none selected", "/bulk/deactivate", "sort=email", 200, "Select at least one user.", nil},
			{"unknown action", "/bulk/promote", "id=3", 404, "", nil},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store := users.NewStore(clock.System{}, 1)
					defer store.Close()
					if _, err := store.SetActive(sess, []int{3, 7, 9}, true); err != nil {
						t.Fatal(err)
					}
					got := body(t, New(base, store), "POST", tt.path, tt.form, tt.code)
					if tt.code == 200 && (!strings.HasPrefix(got, `<section id="users"`) || !strings.Contains(got, tt.msg)) {
						t.Errorf("got %.80q, want #users with %q", got, tt.msg)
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
	})
}

func TestStoreClosed(t *testing.T) {
	tests := []struct {
		method, path, body string
	}{
		{"GET", "/", ""},
		{"GET", "/rows", ""},
		{"GET", "/users/5/edit", ""},
		{"GET", "/users/5", ""},
		{"PUT", "/users/5", "name=A&email=a%40example.com&role=admin"},
		{"DELETE", "/users/5", ""},
		{"POST", "/bulk/activate", "id=3"},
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

// editButton is the Edit button of user 5's display row, marked autofocus,
// which htmx focuses once the row is swapped in.
const editButton = `<button hx-get="` + base + `/users/5/edit" hx-target="closest tr" autofocus>Edit</button>`

// focusOn fails t unless row, the answer named what, holds tag and marks
// nothing else autofocus.
func focusOn(t *testing.T, what, row, tag string) {
	t.Helper()
	if !strings.Contains(row, tag) {
		t.Errorf("%s: row lacks %s: %q", what, tag, row)
	}
	if n := strings.Count(row, "autofocus"); n != 1 {
		t.Errorf("%s: autofocus appears %d times, want once", what, n)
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

// body serves a request in the test's session from h, fails t unless it
// answers code, and returns its body with HTML entities decoded. A body is
// sent as a form.
func body(t *testing.T, h http.Handler, method, path, form string, code int) string {
	t.Helper()
	rec := serve(h, request(t.Context(), method, path, form))
	if rec.Code != code {
		t.Fatalf("%s %s = %d %q, want %d", method, path, rec.Code, rec.Body.String(), code)
	}
	return html.UnescapeString(rec.Body.String())
}

// request returns a request for path in the test's session with ctx as its
// context, carrying form as its body when it is not empty.
func request(ctx context.Context, method, path, form string) *http.Request {
	var r io.Reader
	if form != "" {
		r = strings.NewReader(form)
	}
	req := httptest.NewRequest(method, path, r).WithContext(session.With(ctx, sess))
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req
}

// serve runs h on r and returns what it wrote once it has returned.
func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
