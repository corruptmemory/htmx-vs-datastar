package hx

import (
	"net/http"
	"regexp"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
)

// base is the path the column is served at.
const base = "/x/todomvc/htmx"

// column is how the page of this column talks to its handler.
var column = todomvctest.HTMX(base, New)

func TestPage(t *testing.T) { todomvctest.CheckPage(t, column) }

func TestCounts(t *testing.T) { todomvctest.CheckCounts(t, column) }

func TestActions(t *testing.T) { todomvctest.CheckActions(t, column) }

func TestHandMade(t *testing.T) { todomvctest.CheckHandMade(t, column) }

func TestRoutes(t *testing.T) { todomvctest.CheckRoutes(t, column) }

func TestEscaped(t *testing.T) { todomvctest.CheckEscaped(t, column) }

func TestSessions(t *testing.T) { todomvctest.CheckSessions(t, column) }

var (
	oobMainRE      = regexp.MustCompile(`<section id="main" class="main"[^>]* hx-swap-oob="true"[^>]*>`)
	oobToggleAllRE = regexp.MustCompile(`<input id="toggle-all" class="toggle-all" type="checkbox"[^>]* hx-swap-oob="true"[^>]*>`)
	oobFooterRE    = regexp.MustCompile(`<footer id="footer" class="footer"[^>]* hx-swap-oob="outerMorph"[^>]*>`)
	anyOOBRE       = regexp.MustCompile(`hx-swap-oob=`)
)

// TestAnswers checks what each action's answer carries, under each route:
// the items for the request's own target, the toggle-all box out of band,
// or the whole main section when it shows or hides, and the footer out of
// band. Each starts from Milk, Bread and Eggs, ids 1 to 3, unless its setup
// says otherwise.
func TestAnswers(t *testing.T) {
	milk, bread, eggs := todomvctest.Todo{ID: 1, Title: "Milk"}, todomvctest.Todo{ID: 2, Title: "Bread"}, todomvctest.Todo{ID: 3, Title: "Eggs"}
	done := func(td todomvctest.Todo) todomvctest.Todo { td.Completed = true; return td }
	start := func(t testing.TB, s *todos.Store) { todomvctest.Start(t, s, todomvctest.SessA) }
	completed := func(ids ...int) func(testing.TB, *todos.Store) {
		return func(t testing.TB, s *todos.Store) {
			start(t, s)
			for _, id := range ids {
				if err := s.SetCompleted(todomvctest.SessA, id, true); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	only := func(t testing.TB, s *todos.Store) {
		if _, err := s.Add(todomvctest.SessA, "Milk"); err != nil {
			t.Fatal(err)
		}
	}
	footer := func(active int, route string, clear bool) todomvctest.Footer {
		return todomvctest.Footer{Count: todomvctest.Count(active), Selected: route, ClearHidden: !clear}
	}
	hiddenFooter := todomvctest.Footer{Hidden: true, Count: todomvctest.Count(0), Selected: "#/", ClearHidden: true}
	tests := []struct {
		name       string
		setup      func(testing.TB, *todos.Store)
		route      string
		request    func() *http.Request
		status     int
		items      []todomvctest.Todo // the items for the request's own target, when main is not sent
		main       *todomvctest.Main  // the whole main section, sent out of band
		allChecked bool               // the toggle-all box, sent out of band when main is not
		footer     todomvctest.Footer
	}{
		{"complete", start, "#/", func() *http.Request { return column.SetCompleted("2", true) }, 200,
			[]todomvctest.Todo{done(bread)}, nil, false, footer(2, "#/", true)},
		{"complete under Active", start, "#/active", func() *http.Request { return column.SetCompleted("2", true) }, 200,
			[]todomvctest.Todo{}, nil, false, footer(2, "#/active", true)},
		{"complete under Completed", start, "#/completed", func() *http.Request { return column.SetCompleted("2", true) }, 200,
			[]todomvctest.Todo{done(bread)}, nil, false, footer(2, "#/completed", true)},
		{"uncomplete under Completed", completed(2), "#/completed", func() *http.Request { return column.SetCompleted("2", false) }, 200,
			[]todomvctest.Todo{}, nil, false, footer(3, "#/completed", false)},
		{"complete the last active", completed(1, 3), "#/", func() *http.Request { return column.SetCompleted("2", true) }, 200,
			[]todomvctest.Todo{done(bread)}, nil, true, footer(0, "#/", true)},
		{"rename", start, "#/", func() *http.Request { return column.Rename("2", "Rye bread") }, 200,
			[]todomvctest.Todo{{ID: 2, Title: "Rye bread"}}, nil, false, footer(3, "#/", false)},
		{"rename to nothing", start, "#/", func() *http.Request { return column.Rename("2", "") }, 200,
			[]todomvctest.Todo{}, nil, false, footer(2, "#/", false)},
		{"delete", start, "#/", func() *http.Request { return column.Delete("2") }, 200,
			[]todomvctest.Todo{}, nil, false, footer(2, "#/", false)},
		{"delete an id never used", start, "#/", func() *http.Request { return column.Delete("99") }, 404,
			[]todomvctest.Todo{}, nil, false, footer(3, "#/", false)},
		{"delete the last", only, "#/", func() *http.Request { return column.Delete("1") }, 200,
			nil, &todomvctest.Main{Hidden: true, Todos: []todomvctest.Todo{}}, false, hiddenFooter},
		{"rename the last to nothing", only, "#/active", func() *http.Request { return column.Rename("1", " ") }, 200,
			nil, &todomvctest.Main{Hidden: true, Todos: []todomvctest.Todo{}}, false, todomvctest.Footer{Hidden: true, Count: todomvctest.Count(0), Selected: "#/active", ClearHidden: true}},
		{"add", start, "#/", func() *http.Request { return column.Add("Tea") }, 200,
			[]todomvctest.Todo{{ID: 4, Title: "Tea"}}, nil, false, footer(4, "#/", false)},
		{"add under Completed", start, "#/completed", func() *http.Request { return column.Add("Tea") }, 200,
			[]todomvctest.Todo{}, nil, false, footer(4, "#/completed", false)},
		{"add the first", nil, "#/", func() *http.Request { return column.Add("Tea") }, 200,
			nil, &todomvctest.Main{Todos: []todomvctest.Todo{{ID: 1, Title: "Tea"}}}, false, footer(1, "#/", false)},
		{"add the first under Completed", nil, "#/completed", func() *http.Request { return column.Add("Tea") }, 200,
			nil, &todomvctest.Main{Todos: []todomvctest.Todo{}}, false, footer(1, "#/completed", false)},
		{"complete all", completed(2), "#/", func() *http.Request { return column.SetAllCompleted(true) }, 200,
			[]todomvctest.Todo{done(milk), done(bread), done(eggs)}, nil, true, footer(0, "#/", true)},
		{"complete all under Active", start, "#/active", func() *http.Request { return column.SetAllCompleted(true) }, 200,
			[]todomvctest.Todo{}, nil, true, footer(0, "#/active", true)},
		{"clear completed", completed(1, 3), "#/", func() *http.Request { return column.ClearCompleted() }, 200,
			[]todomvctest.Todo{bread}, nil, false, footer(1, "#/", false)},
		{"clear completed, all of them", completed(1, 2, 3), "#/", func() *http.Request { return column.ClearCompleted() }, 200,
			nil, &todomvctest.Main{Hidden: true, Todos: []todomvctest.Todo{}}, false, hiddenFooter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				if tt.setup != nil {
					tt.setup(t, store)
				}
				r := tt.request()
				r.Header.Set("HX-Current-URL", todomvctest.PaneURL(base, tt.route))
				rec := todomvctest.Serve(New(base, store), todomvctest.SessA, r)
				if rec.Code != tt.status {
					t.Fatalf("answer %d %.200q, want %d", rec.Code, rec.Body.String(), tt.status)
				}
				raw := rec.Body.String()
				oobs := len(anyOOBRE.FindAllString(raw, -1))
				if tt.main != nil {
					if !oobMainRE.MatchString(raw) {
						t.Fatalf("answer does not send the main section out of band: %.400q", raw)
					}
					if got, _ := todomvctest.ParseMain(t, raw); got.Hidden != tt.main.Hidden || !todomvctest.Equal(got.Todos, tt.main.Todos) {
						t.Errorf("main section %+v, want %+v", got, *tt.main)
					}
					oobs--
				} else {
					if oobMainRE.MatchString(raw) {
						t.Errorf("answer sends the main section: %.400q", raw)
					}
					if got := todomvctest.ParseTodos(t, raw); !todomvctest.Equal(got, tt.items) {
						t.Errorf("items %v, want %v", got, tt.items)
					}
					box := oobToggleAllRE.FindString(raw)
					if box == "" {
						t.Fatalf("answer does not send the toggle-all box out of band: %.400q", raw)
					}
					if got := regexp.MustCompile(`\schecked[\s/>]`).MatchString(box); got != tt.allChecked {
						t.Errorf("toggle-all checked %v, want %v", got, tt.allChecked)
					}
					oobs--
				}
				if !oobFooterRE.MatchString(raw) {
					t.Fatalf("answer does not morph the footer out of band: %.400q", raw)
				}
				if got, _ := todomvctest.ParseFooter(t, raw); got != tt.footer {
					t.Errorf("footer %+v, want %+v", got, tt.footer)
				}
				oobs--
				if r.URL.Path == "/todos" && r.Method == "POST" {
					oobs-- // the error line, emptied
				}
				if oobs != 0 {
					t.Errorf("answer sends %d more parts out of band: %.400q", oobs, raw)
				}
			})
		})
	}
}

// TestFullListRefused checks the answer to an add to a full list: 409
// with the copy alone, which the form puts in the error line.
func TestFullListRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		todomvctest.Fill(t, store, todomvctest.SessA)
		rec := todomvctest.Serve(New(base, store), todomvctest.SessA, column.Add("Tea"))
		if rec.Code != http.StatusConflict || rec.Body.String() != todomvctest.Full {
			t.Errorf("answer %d %q, want 409 %q", rec.Code, rec.Body.String(), todomvctest.Full)
		}
	})
}
