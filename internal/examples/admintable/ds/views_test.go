package ds

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
)

const base = "/x/admintable/ds-sdk"

// run is what a control's expression did when clicked: the signals it left
// and the request it sent, "" when none.
type run struct {
	signals map[string]any
	request string
}

// click runs expr, a Datastar expression of the views' two shapes, with the
// page's signals before: assignments of $name to a string, boolean or
// number, then an action, or confirm(message) && action. A confirm asks
// confirmed, and its message is in asked. It is no JavaScript engine: it
// interprets only the expressions in views.templ, and must change when they
// do.
func click(t *testing.T, expr string, before map[string]any, confirmed bool) (r run, asked string) {
	t.Helper()
	r.signals = map[string]any{}
	for k, v := range before {
		r.signals[k] = v
	}
	if rest, ok := strings.CutPrefix(expr, "confirm("); ok {
		dec := json.NewDecoder(strings.NewReader(rest))
		if err := dec.Decode(&asked); err != nil {
			t.Fatalf("expression %q: confirm message: %v", expr, err)
		}
		after, ok := strings.CutPrefix(strings.TrimSpace(rest[dec.InputOffset():]), ") && ")
		if !ok {
			t.Fatalf("expression %q: want confirm(...) && action", expr)
		}
		if !confirmed {
			return r, asked
		}
		expr = after
	}
	for _, stmt := range strings.SplitAfter(expr, ";") {
		stmt = strings.TrimSpace(strings.TrimSuffix(stmt, ";"))
		switch {
		case strings.HasPrefix(stmt, "@"):
			r.request = stmt
		case strings.HasPrefix(stmt, "$"):
			name, val, _ := strings.Cut(stmt[1:], " = ")
			switch {
			case val == "true" || val == "false":
				r.signals[name] = val == "true"
			case strings.HasPrefix(val, "'"):
				r.signals[name] = strings.Trim(val, "'")
			default:
				n, err := strconv.Atoi(val)
				if err != nil {
					t.Fatalf("expression %q: value %q", expr, val)
				}
				r.signals[name] = float64(n)
			}
		default:
			t.Fatalf("expression %q: statement %q", expr, stmt)
		}
	}
	return r, asked
}

// render returns c's HTML.
func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var b bytes.Buffer
	if err := c.Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// attrs returns the values of the attribute name, unescaped, in order of
// appearance in body.
func attrs(body, name string) []string {
	var out []string
	for _, m := range regexp.MustCompile(` `+regexp.QuoteMeta(name)+`="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		out = append(out, html.UnescapeString(m[1]))
	}
	return out
}

func TestSortControlsAskForTheOtherDirection(t *testing.T) {
	fields := []users.Field{users.SortName, users.SortEmail, users.SortRole, users.SortCreated}
	for _, desc := range []bool{false, true} {
		q := users.Query{Sort: users.SortEmail, Desc: desc, Page: 3}
		controls := attrs(render(t, Section(base, users.Page{Query: q, Page: 3, Pages: 25}, "")), "data-on:click")
		// The four headers come first, then the pager's two buttons.
		if len(controls) < len(fields) {
			t.Fatalf("%d controls, want the four headers first", len(controls))
		}
		before := map[string]any{"sort": "email", "desc": desc, "page": float64(3)}
		for i, f := range fields {
			got, _ := click(t, controls[i], before, true)
			// The current column flips its direction; any other sorts
			// ascending. Every sort starts again at page 1.
			wantDesc := f == users.SortEmail && !desc
			if got.signals["sort"] != string(f) || got.signals["desc"] != wantDesc || got.signals["page"] != float64(1) {
				t.Errorf("sorted by email, desc %t: header %s sets %v, want sort %s, desc %t, page 1", desc, f, got.signals, f, wantDesc)
			}
			if !strings.HasPrefix(got.request, "@get('"+base+"/rows'") {
				t.Errorf("header %s sends %q, want a get of /rows", f, got.request)
			}
		}
	}
}

func TestFilterChangesAskForPageOne(t *testing.T) {
	controls := append(attrs(render(t, filters(base)), "data-on:input__debounce.300ms"), attrs(render(t, filters(base)), "data-on:change")...)
	if len(controls) != 2 {
		t.Fatalf("%d filter handlers, want one for the search and one for the role", len(controls))
	}
	for _, c := range controls {
		got, _ := click(t, c, map[string]any{"page": float64(3)}, true)
		if got.signals["page"] != float64(1) || !strings.HasPrefix(got.request, "@get('"+base+"/rows'") {
			t.Errorf("filter %q leaves page %v and sends %q, want page 1 and a get of /rows", c, got.signals["page"], got.request)
		}
	}
}

func TestDeleteConfirmationNamesTheUser(t *testing.T) {
	u := users.User{ID: 7, Name: `Ada "Q" O'Neil`, Email: "ada@example.com", Role: users.RoleAdmin, Created: time.Unix(0, 0)}
	controls := attrs(render(t, Row(base, u, false)), "data-on:click")
	if len(controls) != 2 {
		t.Fatalf("%d row buttons, want Edit and Delete", len(controls))
	}
	del := controls[1]
	declined, asked := click(t, del, nil, false)
	if asked != "Delete "+u.Name+"?" {
		t.Errorf("confirmation %q, want it to name the user", asked)
	}
	if declined.request != "" {
		t.Errorf("a declined confirmation sent %q", declined.request)
	}
	if accepted, _ := click(t, del, nil, true); accepted.request != "@delete('"+base+"/users/7')" {
		t.Errorf("an accepted confirmation sent %q, want a delete of the user", accepted.request)
	}
}

// TestTableFocusesNothing checks that the table, on the page and in every
// answer that patches it, focuses no element: only a single row's answer
// moves focus.
func TestTableFocusesNothing(t *testing.T) {
	u := users.User{ID: 7, Name: "Ada Rowan", Email: "ada@example.com", Role: users.RoleAdmin, Created: time.Unix(0, 0)}
	body := render(t, Section(base, users.Page{Users: []users.User{u}, Page: 1, Pages: 1}, ""))
	if !strings.Contains(body, `<tr id="user-7">`) || strings.Contains(body, "data-init") {
		t.Errorf("table %q, want user 7's row and no data-init", body)
	}
}
