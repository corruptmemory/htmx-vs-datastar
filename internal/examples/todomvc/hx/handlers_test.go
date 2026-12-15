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

func TestStream(t *testing.T) { todomvctest.CheckStream(t, column) }

var (
	mainStartRE = regexp.MustCompile(`^<section id="main" class="main"[^>]*>`)
	oobFooterRE = regexp.MustCompile(`<footer id="footer" class="footer"[^>]* hx-swap-oob="outerMorph"[^>]*>`)
	anyOOBRE    = regexp.MustCompile(`hx-swap-oob=`)
)

// TestMessages checks what the stream sends after each action, and what an
// action on an id the list does not hold is answered with: the whole main
// section, every todo shown, for the page to morph, then the footer,
// morphed out of band, and nothing else. Every other answer carries no
// body. Each starts from Milk, Bread and Eggs, ids 1 to 3, unless its
// setup says otherwise.
func TestMessages(t *testing.T) {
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
	shows := func(list ...todomvctest.Todo) todomvctest.Main {
		return todomvctest.Main{Todos: append([]todomvctest.Todo{}, list...)}
	}
	allShow := func(list ...todomvctest.Todo) todomvctest.Main {
		m := shows(list...)
		m.AllChecked = true
		return m
	}
	hidden := todomvctest.Main{Hidden: true, Todos: []todomvctest.Todo{}}
	footer := func(active int, clear bool) todomvctest.Footer {
		return todomvctest.Footer{Count: todomvctest.Count(active), Selected: "#/", ClearHidden: !clear}
	}
	hiddenFooter := todomvctest.Footer{Hidden: true, Count: todomvctest.Count(0), Selected: "#/", ClearHidden: true}
	tests := []struct {
		name    string
		setup   func(testing.TB, *todos.Store)
		request func() *http.Request
		status  int
		main    todomvctest.Main
		footer  todomvctest.Footer
	}{
		{"complete", start, func() *http.Request { return column.SetCompleted("2", true) }, 204,
			shows(milk, done(bread), eggs), footer(2, true)},
		{"uncomplete", completed(2), func() *http.Request { return column.SetCompleted("2", false) }, 204,
			shows(milk, bread, eggs), footer(3, false)},
		{"complete the last active", completed(1, 3), func() *http.Request { return column.SetCompleted("2", true) }, 204,
			allShow(done(milk), done(bread), done(eggs)), footer(0, true)},
		{"rename", start, func() *http.Request { return column.Rename("2", "Rye bread") }, 204,
			shows(milk, todomvctest.Todo{ID: 2, Title: "Rye bread"}, eggs), footer(3, false)},
		{"rename to nothing", start, func() *http.Request { return column.Rename("2", "") }, 204,
			shows(milk, eggs), footer(2, false)},
		{"delete", start, func() *http.Request { return column.Delete("2") }, 204,
			shows(milk, eggs), footer(2, false)},
		{"delete an id never used", start, func() *http.Request { return column.Delete("99") }, 404,
			shows(milk, bread, eggs), footer(3, false)},
		{"delete the last", only, func() *http.Request { return column.Delete("1") }, 204,
			hidden, hiddenFooter},
		{"rename the last to nothing", only, func() *http.Request { return column.Rename("1", " ") }, 204,
			hidden, hiddenFooter},
		{"add", start, func() *http.Request { return column.Add("Tea") }, 200,
			shows(milk, bread, eggs, todomvctest.Todo{ID: 4, Title: "Tea"}), footer(4, false)},
		{"add the first", nil, func() *http.Request { return column.Add("Tea") }, 200,
			shows(todomvctest.Todo{ID: 1, Title: "Tea"}), footer(1, false)},
		{"complete all", completed(2), func() *http.Request { return column.SetAllCompleted(true) }, 204,
			allShow(done(milk), done(bread), done(eggs)), footer(0, true)},
		{"make all active", completed(1, 2, 3), func() *http.Request { return column.SetAllCompleted(false) }, 204,
			shows(milk, bread, eggs), footer(3, false)},
		{"clear completed", completed(1, 3), func() *http.Request { return column.ClearCompleted() }, 204,
			shows(bread), footer(1, false)},
		{"clear completed, all of them", completed(1, 2, 3), func() *http.Request { return column.ClearCompleted() }, 204,
			hidden, hiddenFooter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				if tt.setup != nil {
					tt.setup(t, store)
				}
				h := New(base, store)
				s := todomvctest.OpenStream(t, h, todomvctest.SessA, column.Stream())
				rec := todomvctest.Serve(h, todomvctest.SessA, tt.request())
				synctest.Wait()
				if rec.Code != tt.status {
					t.Fatalf("answer %d %.200q, want %d", rec.Code, rec.Body.String(), tt.status)
				}
				msgs := s.Messages(t)
				raw := rec.Body.String()
				if tt.status == http.StatusNotFound {
					if len(msgs) != 1 {
						t.Errorf("stream sent %d messages, want only its first", len(msgs))
					}
				} else {
					if raw != "" {
						t.Errorf("answer %d %.200q, want no body", rec.Code, raw)
					}
					if len(msgs) != 2 {
						t.Fatalf("stream sent %d messages, want 2", len(msgs))
					}
					raw = msgs[1]
				}
				head := mainStartRE.FindString(raw)
				if head == "" || anyOOBRE.MatchString(head) {
					t.Fatalf("message does not start with the main section, for the page to morph: %.400q", raw)
				}
				main, _ := todomvctest.ParseMain(t, raw)
				if main.Hidden != tt.main.Hidden || main.AllChecked != tt.main.AllChecked || !todomvctest.Equal(main.Todos, tt.main.Todos) {
					t.Errorf("main section %+v, want %+v", main, tt.main)
				}
				if !oobFooterRE.MatchString(raw) {
					t.Fatalf("message does not morph the footer out of band: %.400q", raw)
				}
				if got, _ := todomvctest.ParseFooter(t, raw); got != tt.footer {
					t.Errorf("footer %+v, want %+v", got, tt.footer)
				}
				if oobs := len(anyOOBRE.FindAllString(raw, -1)) - 1; oobs != 0 {
					t.Errorf("message sends %d more parts out of band: %.400q", oobs, raw)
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
