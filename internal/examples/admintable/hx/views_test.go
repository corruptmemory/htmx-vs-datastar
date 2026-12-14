package hx

import (
	"bytes"
	"context"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
)

// render returns c's HTML.
func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var b bytes.Buffer
	if err := c.Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// queryOf returns the query a request for target, a path with a query,
// carries.
func queryOf(t *testing.T, target string) users.Query {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	return users.ParseQuery(u.Query())
}

func TestSortLinksAskForTheOtherDirection(t *testing.T) {
	fields := []users.Field{users.SortName, users.SortEmail, users.SortRole, users.SortCreated}
	header := regexp.MustCompile(`<th aria-sort="[a-z]+"><a href="([^"]*)" hx-get="([^"]*)">`)
	for _, desc := range []bool{false, true} {
		q := users.Query{Sort: users.SortEmail, Desc: desc, Page: 3}
		links := header.FindAllStringSubmatch(render(t, Section(base, users.Page{Query: q, Page: 3, Pages: 25}, "")), -1)
		if len(links) != len(fields) {
			t.Fatalf("%d sort links, want %d", len(links), len(fields))
		}
		for i, f := range fields {
			// The current column flips its direction; any other sorts
			// ascending. Every sort starts again at page 1. The link and
			// the request it makes ask for the same table.
			want := users.Query{Sort: f, Desc: f == users.SortEmail && !desc, Page: 1}.Normalize()
			for _, target := range links[i][1:] {
				if got := queryOf(t, html.UnescapeString(target)); got != want {
					t.Errorf("sorted by email, desc %t: link %s asks for %+v, want %+v", desc, f, got, want)
				}
			}
		}
	}
}

func TestFilterAsksForPageOne(t *testing.T) {
	body := render(t, filters(base, users.Query{Q: "ada", Page: 3}))
	m := regexp.MustCompile(`<form id="filters"[^>]* hx-get="([^"]*)"[^>]* hx-vals="([^"]*)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("the filter form has no hx-get and hx-vals: %s", body)
	}
	// hx-vals overrides the page the hidden inputs carry.
	if vals := strings.Fields(strings.ReplaceAll(html.UnescapeString(m[2]), ",", " ")); len(vals) != 1 || vals[0] != "page:1" {
		t.Errorf("the filter adds %q to its request, want page:1 alone", m[2])
	}
	if m[1] != base+"/rows" {
		t.Errorf("the filter asks %q, want %s/rows", m[1], base)
	}
}

func TestDeleteConfirmationNamesTheUser(t *testing.T) {
	u := users.User{ID: 7, Name: `Ada "Q" O'Neil`, Email: "ada@example.com", Role: users.RoleAdmin, Created: time.Unix(0, 0)}
	body := render(t, Row(base, u, false))
	m := regexp.MustCompile(`<button hx-delete="([^"]*)" hx-confirm="([^"]*)">`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no Delete button with a confirmation: %s", body)
	}
	if got := html.UnescapeString(m[2]); got != "Delete "+u.Name+"?" {
		t.Errorf("confirmation %q, want it to name the user", got)
	}
	if m[1] != base+"/users/7" {
		t.Errorf("Delete asks %q, want a delete of the user", m[1])
	}
}

// TestEditRowFocus checks the elements of an edit row marked autofocus,
// which htmx focuses once it swaps or morphs the row in: the name field alone
// when the row opens, and none after a failed save, whose morph leaves focus
// where it was.
func TestEditRowFocus(t *testing.T) {
	u := users.User{ID: 7, Name: "Ada Rowan", Email: "ada@example.com", Role: users.RoleAdmin, Created: time.Unix(0, 0)}
	e := users.Edit{Name: u.Name, Email: "bad", Role: string(u.Role)}
	failed := &users.ValidationError{Errors: []users.FieldError{{Field: "email", Message: "Enter an email address like name@example.com."}}}
	tests := []struct {
		name string
		ve   *users.ValidationError
		want string // the element marked autofocus, or "" for none
	}{
		{"opened", nil, `<input name="name" value="Ada Rowan" aria-label="Name" autofocus>`},
		{"failed save", failed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := render(t, EditRow(base, u, e, tt.ve, users.Query{}))
			n := strings.Count(row, "autofocus")
			switch {
			case tt.want == "" && n != 0:
				t.Errorf("autofocus appears %d times, want none: %q", n, row)
			case tt.want != "" && (n != 1 || !strings.Contains(row, tt.want)):
				t.Errorf("autofocus appears %d times, want once, on %s: %q", n, tt.want, row)
			}
		})
	}
}

// TestTableMarksNoFocus checks that the table, on the page and in every
// answer that swaps it, marks no element autofocus: only a single row's
// answer moves focus.
func TestTableMarksNoFocus(t *testing.T) {
	u := users.User{ID: 7, Name: "Ada Rowan", Email: "ada@example.com", Role: users.RoleAdmin, Created: time.Unix(0, 0)}
	body := render(t, Section(base, users.Page{Users: []users.User{u}, Page: 1, Pages: 1}, ""))
	if !strings.Contains(body, `<tr id="user-7">`) || strings.Contains(body, "autofocus") {
		t.Errorf("table %q, want user 7's row and no autofocus", body)
	}
}
