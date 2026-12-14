package todomvctest

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// The parts of the page every column must have, in this order.
var pageParts = []struct {
	name string
	re   *regexp.Regexp
}{
	{"the TodoMVC style sheet", regexp.MustCompile(`<link rel="stylesheet" href="/static/vendor/todomvc/index.css">`)},
	{"the app's section", regexp.MustCompile(`<section class="todoapp[ "]`)},
	{"the header with its title", regexp.MustCompile(`<header class="header"><h1>todos</h1>`)},
	{"the new-todo field", regexp.MustCompile(`<input class="new-todo"[^>]* placeholder="What needs to be done\?"[^>]* autofocus[\s>]`)},
	{"the empty error line", regexp.MustCompile(`<p [^>]*class="todo-error" role="status"[^>]*></p>`)},
	{"the main section", regexp.MustCompile(`<section id="main" class="main"`)},
	{"the list", regexp.MustCompile(`<ul [^>]*class="todo-list"`)},
	{"the footer", regexp.MustCompile(`<footer id="footer" class="footer"`)},
	{"the info footer", regexp.MustCompile(`<footer class="info"><p>Double-click to edit a todo</p>`)},
}

// CheckPage serves c's page and checks it: the TodoMVC structure with the
// class names the app spec and its style sheet expect, the new-todo field
// with autofocus and an empty error line, and the main section and footer
// hidden while there are no todos.
func CheckPage(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name  string
		setup func(testing.TB, *todos.Store)
		want  App
	}{
		{"no todos", nil, App{
			Main:   Main{Hidden: true, Todos: []Todo{}},
			Footer: Footer{Hidden: true, Count: Count(0), Selected: "#/", ClearHidden: true},
		}},
		{"three todos, one completed", func(t testing.TB, s *todos.Store) {
			Start(t, s, SessA)
			if err := s.SetCompleted(SessA, 2, true); err != nil {
				t.Fatal(err)
			}
		}, App{
			Main:   Main{Todos: []Todo{{1, "Milk", false}, {2, "Bread", true}, {3, "Eggs", false}}},
			Footer: Footer{Count: Count(2), Selected: "#/"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				if tt.setup != nil {
					tt.setup(t, store)
				}
				raw := Page(t, c.New(c.Base, store), SessA)
				at := 0
				for _, p := range pageParts {
					loc := p.re.FindStringIndex(raw[at:])
					if loc == nil {
						t.Errorf("page lacks %s after byte %d: %s", p.name, at, p.re)
						continue
					}
					at += loc[1]
				}
				if got := ParseApp(t, raw); !equalApp(got, tt.want) {
					t.Errorf("page shows %+v, want %+v", got, tt.want)
				}
				if strings.Contains(raw, "<script>") {
					t.Error("page holds an inline <script>")
				}
			})
		})
	}
}

// equalApp reports whether a and b show the same app.
func equalApp(a, b App) bool {
	return a.Main.Hidden == b.Main.Hidden && a.Main.AllChecked == b.Main.AllChecked &&
		Equal(a.Main.Todos, b.Main.Todos) && a.Footer == b.Footer
}

// CheckCounts checks what c's page shows for each mix of active and
// completed todos: the counter's wording, the toggle-all box checked
// exactly when every todo is completed, and "Clear completed" hidden while
// none is.
func CheckCounts(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name       string
		completed  []bool // one todo for each, completed or not
		count      string
		allChecked bool
		clearShown bool
	}{
		{"none", nil, "<strong>0</strong> items left", false, false},
		{"one active", []bool{false}, "<strong>1</strong> item left", false, false},
		{"two active", []bool{false, false}, "<strong>2</strong> items left", false, false},
		{"one completed", []bool{true}, "<strong>0</strong> items left", true, true},
		{"two completed", []bool{true, true}, "<strong>0</strong> items left", true, true},
		{"one of two completed", []bool{true, false}, "<strong>1</strong> item left", false, true},
		{"two of three completed", []bool{true, false, true}, "<strong>1</strong> item left", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				for i, done := range tt.completed {
					td, err := store.Add(SessA, "Todo "+string(rune('A'+i)))
					if err != nil {
						t.Fatal(err)
					}
					if err := store.SetCompleted(SessA, td.ID, done); err != nil {
						t.Fatal(err)
					}
				}
				app := ParseApp(t, Page(t, c.New(c.Base, store), SessA))
				if app.Footer.Count != tt.count {
					t.Errorf("counter %q, want %q", app.Footer.Count, tt.count)
				}
				if app.Main.AllChecked != tt.allChecked {
					t.Errorf("toggle-all checked %v, want %v", app.Main.AllChecked, tt.allChecked)
				}
				if app.Footer.ClearHidden == tt.clearShown {
					t.Errorf("\"Clear completed\" hidden %v, want %v", app.Footer.ClearHidden, !tt.clearShown)
				}
				if empty := len(tt.completed) == 0; app.Main.Hidden != empty || app.Footer.Hidden != empty {
					t.Errorf("main hidden %v and footer hidden %v, want both %v", app.Main.Hidden, app.Footer.Hidden, empty)
				}
			})
		})
	}
}

// CheckActions checks c's adds, toggles, renames, deletes and clears: what
// each leaves in the session's list, what the page then shows, and what the
// answer sets. Each starts from Milk, Bread and Eggs, ids 1 to 3, unless
// its setup says otherwise.
func CheckActions(t *testing.T, c Column) {
	t.Helper()
	long := strings.Repeat("x", 10_000)
	start := func(t testing.TB, s *todos.Store) { Start(t, s, SessA) }
	with := func(more ...Todo) []Todo {
		return append([]Todo{{1, "Milk", false}, {2, "Bread", false}, {3, "Eggs", false}}, more...)
	}
	set := func(list []Todo, id int, completed bool) []Todo {
		for i := range list {
			if list[i].ID == id {
				list[i].Completed = completed
			}
		}
		return list
	}
	without := func(list []Todo, ids ...int) []Todo {
		out := []Todo{}
		for _, td := range list {
			keep := true
			for _, id := range ids {
				keep = keep && td.ID != id
			}
			if keep {
				out = append(out, td)
			}
		}
		return out
	}
	completed := func(ids ...int) func(testing.TB, *todos.Store) {
		return func(t testing.TB, s *todos.Store) {
			Start(t, s, SessA)
			for _, id := range ids {
				if err := s.SetCompleted(SessA, id, true); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	deleted := func(id int) func(testing.TB, *todos.Store) {
		return func(t testing.TB, s *todos.Store) {
			Start(t, s, SessA)
			if err := s.Delete(SessA, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name   string
		setup  func(testing.TB, *todos.Store)
		action func(c Column) *http.Request
		out    Outcome
		want   func() []Todo
	}{
		{"add", start, func(c Column) *http.Request { return c.Add("Tea") }, Done,
			func() []Todo { return with(Todo{4, "Tea", false}) }},
		{"add the first", nil, func(c Column) *http.Request { return c.Add("Tea") }, Done,
			func() []Todo { return []Todo{{1, "Tea", false}} }},
		{"add trimmed", start, func(c Column) *http.Request { return c.Add("  Tea\x07 and\x00 cake\t ") }, Done,
			func() []Todo { return with(Todo{4, "Tea and cake", false}) }},
		{"add hostile text", start, func(c Column) *http.Request { return c.Add(Hostile) }, Done,
			func() []Todo { return with(Todo{4, Hostile, false}) }},
		{"add 10,000 characters", start, func(c Column) *http.Request { return c.Add(long) }, Done,
			func() []Todo { return with(Todo{4, long[:todos.MaxTitle], false}) }},
		{"add nothing", start, func(c Column) *http.Request { return c.Add("") }, Nothing, func() []Todo { return with() }},
		{"add spaces", start, func(c Column) *http.Request { return c.Add("   \t ") }, Nothing, func() []Todo { return with() }},
		{"add control characters", start, func(c Column) *http.Request { return c.Add("\x00\x07\x1b") }, Nothing,
			func() []Todo { return with() }},
		{"add the 501st", func(t testing.TB, s *todos.Store) { Fill(t, s, SessA) }, func(c Column) *http.Request { return c.Add("Tea") }, Refused,
			func() []Todo { return full() }},
		{"complete", start, func(c Column) *http.Request { return c.SetCompleted("2", true) }, Done,
			func() []Todo { return set(with(), 2, true) }},
		{"complete again", completed(2), func(c Column) *http.Request { return c.SetCompleted("2", true) }, Done,
			func() []Todo { return set(with(), 2, true) }},
		{"uncomplete", completed(2), func(c Column) *http.Request { return c.SetCompleted("2", false) }, Done,
			func() []Todo { return with() }},
		{"complete a deleted todo", deleted(2), func(c Column) *http.Request { return c.SetCompleted("2", true) }, NotFound,
			func() []Todo { return without(with(), 2) }},
		{"complete an id never used", start, func(c Column) *http.Request { return c.SetCompleted("99", true) }, NotFound,
			func() []Todo { return with() }},
		{"complete all", completed(2), func(c Column) *http.Request { return c.SetAllCompleted(true) }, Done,
			func() []Todo { return set(set(set(with(), 1, true), 2, true), 3, true) }},
		{"uncomplete all", completed(1, 2, 3), func(c Column) *http.Request { return c.SetAllCompleted(false) }, Done,
			func() []Todo { return with() }},
		{"complete all of none", nil, func(c Column) *http.Request { return c.SetAllCompleted(true) }, Done,
			func() []Todo { return []Todo{} }},
		{"rename", start, func(c Column) *http.Request { return c.Rename("2", "  Rye bread ") }, Done,
			func() []Todo { l := with(); l[1].Title = "Rye bread"; return l }},
		{"rename to hostile text", start, func(c Column) *http.Request { return c.Rename("2", Hostile) }, Done,
			func() []Todo { l := with(); l[1].Title = Hostile; return l }},
		{"rename to nothing", start, func(c Column) *http.Request { return c.Rename("2", "") }, Done,
			func() []Todo { return without(with(), 2) }},
		{"rename to spaces", start, func(c Column) *http.Request { return c.Rename("2", " \x07 \t") }, Done,
			func() []Todo { return without(with(), 2) }},
		{"rename the last to nothing", func(t testing.TB, s *todos.Store) {
			if _, err := s.Add(SessA, "Milk"); err != nil {
				t.Fatal(err)
			}
		}, func(c Column) *http.Request { return c.Rename("1", "") }, Done, func() []Todo { return []Todo{} }},
		{"rename an id never used", start, func(c Column) *http.Request { return c.Rename("99", "Tea") }, NotFound,
			func() []Todo { return with() }},
		{"delete", start, func(c Column) *http.Request { return c.Delete("2") }, Done,
			func() []Todo { return without(with(), 2) }},
		{"delete again", deleted(2), func(c Column) *http.Request { return c.Delete("2") }, NotFound,
			func() []Todo { return without(with(), 2) }},
		{"delete id 0", start, func(c Column) *http.Request { return c.Delete("0") }, NotFound,
			func() []Todo { return with() }},
		{"clear completed", completed(1, 3), func(c Column) *http.Request { return c.ClearCompleted() }, Done,
			func() []Todo { return []Todo{{2, "Bread", false}} }},
		{"clear completed, all of them", completed(1, 2, 3), func(c Column) *http.Request { return c.ClearCompleted() }, Done,
			func() []Todo { return []Todo{} }},
		{"clear completed, none", start, func(c Column) *http.Request { return c.ClearCompleted() }, Done,
			func() []Todo { return with() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				if tt.setup != nil {
					tt.setup(t, store)
				}
				h := c.New(c.Base, store)
				rec := Serve(h, SessA, tt.action(c))
				want := ""
				if tt.out == Refused {
					want = Full
				}
				if line := c.Answer(t, rec, tt.out, strings.HasPrefix(tt.name, "add")); line != want {
					t.Errorf("error line %q, want %q", line, want)
				}
				if got, want := List(t, store, SessA), tt.want(); !Equal(got, want) {
					t.Errorf("list holds %.300v, want %.300v", got, want)
				}
				if got, want := ParseApp(t, Page(t, h, SessA)).Main.Todos, tt.want(); !Equal(got, want) {
					t.Errorf("page then shows %.300v, want %.300v", got, want)
				}
			})
		})
	}
}

// full returns the list [Fill] makes.
func full() []Todo {
	var l []Todo
	for n := 1; n <= todos.MaxTodos; n++ {
		l = append(l, Todo{ID: n, Title: "Todo " + strconv.Itoa(n)})
	}
	return l
}

// CheckHandMade serves c's hand-made requests, whose input is malformed,
// over a list of three todos: each is answered 400, none changes the list,
// and none gets a 500.
func CheckHandMade(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		Start(t, store, SessA)
		h := c.New(c.Base, store)
		for _, r := range c.HandMade {
			rec, _ := ssetest.EndsUnaided(t, h, In(SessA, r))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s = %d %.80q, want 400", r.Method, r.URL, rec.Code, rec.Body.String())
			}
		}
		want := []Todo{{1, "Milk", false}, {2, "Bread", false}, {3, "Eggs", false}}
		if got := List(t, store, SessA); !Equal(got, want) {
			t.Errorf("after the hand-made requests the list holds %v, want %v", got, want)
		}
	})
}

// CheckRoutes checks what c shows under each route, beyond its page: the
// todos the route selects, the counter of every active todo, and the
// route's link selected. A route the app does not know shows every todo.
func CheckRoutes(t *testing.T, c Column) {
	t.Helper()
	all := []Todo{{1, "Milk", false}, {2, "Bread", true}, {3, "Eggs", false}}
	tests := []struct {
		route    string
		todos    []Todo
		selected string
	}{
		{"", all, "#/"},
		{"#/", all, "#/"},
		{"#/active", []Todo{all[0], all[2]}, "#/active"},
		{"#/completed", []Todo{all[1]}, "#/completed"},
		{"#/elsewhere", all, "#/"},
	}
	for _, tt := range tests {
		t.Run("route "+tt.route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := todos.New()
				defer store.Close()
				Start(t, store, SessA)
				if err := store.SetCompleted(SessA, 2, true); err != nil {
					t.Fatal(err)
				}
				got, footer, _ := c.Shows(t, c.New(c.Base, store), SessA, tt.route)
				if !Equal(got, tt.todos) {
					t.Errorf("shows %v, want %v", got, tt.todos)
				}
				want := Footer{Count: Count(2), Selected: tt.selected}
				if footer != want {
					t.Errorf("footer %+v, want %+v", footer, want)
				}
			})
		})
	}
}

// CheckEscaped adds [Hostile] through c and checks that the page and what
// the column shows beyond it show it escaped, in the label and the edit
// field, and never as markup.
func CheckEscaped(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		h := c.New(c.Base, store)
		c.Answer(t, Serve(h, SessA, c.Add(Hostile)), Done, true)
		_, _, shown := c.Shows(t, h, SessA, "#/")
		for name, got := range map[string]string{"page": Page(t, h, SessA), "beyond the page": shown} {
			if strings.Contains(got, Hostile) || strings.Contains(got, "<b>") {
				t.Errorf("%s shows the title as markup: %.400q", name, got)
			}
			escaped := html.EscapeString(Hostile)
			if want := "<label>" + escaped + "</label>"; !strings.Contains(got, want) {
				t.Errorf("%s does not label the todo %s", name, want)
			}
			if want := `<input class="edit" value="` + escaped + `"`; !strings.Contains(got, want) {
				t.Errorf("%s does not fill the edit field: %s", name, want)
			}
			if list := ParseTodos(t, got); len(list) != 1 || list[0].Title != Hostile {
				t.Errorf("%s shows %v, want the title %q", name, list, Hostile)
			}
		}
	})
}

// CheckSessions checks that c keeps a list per session: a todo added in
// session A is not on session B's page.
func CheckSessions(t *testing.T, c Column) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		h := c.New(c.Base, store)
		c.Answer(t, Serve(h, SessA, c.Add("Tea")), Done, true)
		if got := ParseApp(t, Page(t, h, SessB)).Main.Todos; len(got) != 0 {
			t.Errorf("session B's page shows %v, want no todos", got)
		}
		if got := ParseApp(t, Page(t, h, SessA)).Main.Todos; !Equal(got, []Todo{{1, "Tea", false}}) {
			t.Errorf("session A's page shows %v, want Tea", got)
		}
	})
}

// CheckClosed checks c over a closed store: the page, the stream or route
// request, and every action are answered 503, and no stream starts.
func CheckClosed(t *testing.T, c Column, routeRequest *http.Request) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		store.Close()
		h := c.New(c.Base, store)
		for _, r := range []*http.Request{
			httptest.NewRequest("GET", "/", nil),
			routeRequest,
			c.Add("Tea"),
			c.SetCompleted("1", true),
			c.SetAllCompleted(true),
			c.Rename("1", "Tea"),
			c.Delete("1"),
			c.ClearCompleted(),
		} {
			rec, _ := ssetest.EndsUnaided(t, h, In(SessA, r))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s %s on a closed store = %d %.80q, want 503", r.Method, r.URL, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct == "text/event-stream" {
				t.Errorf("%s %s on a closed store started a stream", r.Method, r.URL)
			}
		}
	})
}

// CheckWriteFailure breaks the write of the page, of an add's answer and of
// a toggle's: each answer that has a body logs one line naming the example,
// the column and the path, and none when the client has gone. An answer
// with no body writes nothing, so nothing fails and nothing is logged.
func CheckWriteFailure(t *testing.T, c Column) {
	t.Helper()
	tests := []struct {
		name    string
		request func() *http.Request
	}{
		{"page", func() *http.Request { return httptest.NewRequest("GET", "/", nil) }},
		{"add", func() *http.Request { return c.Add("Tea") }},
		{"toggle", func() *http.Request { return c.SetCompleted("1", true) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, other := todos.New(), todos.New()
				defer store.Close()
				defer other.Close()
				Start(t, store, SessA)
				Start(t, other, SessA)
				h := c.New(c.Base, store)
				hasBody := Serve(c.New(c.Base, other), SessA, tt.request()).Body.Len() > 0
				buf := ssetest.CaptureLog(t)
				r := tt.request()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, In(SessA, r.WithContext(t.Context())))
				want, lines := "todomvc "+c.Name+" "+r.URL.Path+": ", 0
				if hasBody {
					lines = 1
				}
				if got := buf.String(); strings.Count(got, "\n") != lines || lines == 1 && !strings.Contains(got, want) {
					t.Errorf("live context: log %q, want %d lines holding %q", got, lines, want)
				}
				buf.Reset()
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				h.ServeHTTP(ssetest.FailWrite{ResponseWriter: httptest.NewRecorder()}, In(SessA, tt.request().WithContext(ctx)))
				if buf.Len() != 0 {
					t.Errorf("canceled context: log %q, want none", buf.String())
				}
			})
		})
	}
}
