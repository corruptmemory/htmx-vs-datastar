package examples

import (
	"regexp"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/inspect"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

func TestAllMakesALab(t *testing.T) {
	st := inspect.NewStore(10)
	defer st.Close()
	l, err := lab.New(lab.Config{}, clock.System{}, st, All(Deps{Clock: clock.System{}, Seed: 1}))
	if err != nil {
		t.Fatalf("lab.New(All(…)): %v", err)
	}
	l.Close()
}

func TestAllInIndexOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		examples := All(Deps{Clock: clock.System{}, Seed: 1})
		defer func() {
			for _, ex := range examples {
				if ex.Close != nil {
					ex.Close()
				}
			}
		}()
		var got []string
		for _, ex := range examples {
			got = append(got, ex.Number+" "+ex.Slug)
		}
		want := []string{"1 dashboard", "2 longjob", "3 admintable", "4 chart", "5 busyform", "6 wizard", "7 upload", "8a serversearch", "8b browsersearch", "9 scrolltabs", "10 livelist", "11 todomvc", "12 firehose"}
		if !slices.Equal(got, want) {
			t.Errorf("examples %q, want %q", got, want)
		}
	})
}

// TestSourcesEndOutsideComments guards the source panel's line counts. A
// file that compiles never ends inside a block comment, so one that seems to
// has a comment opener inside a multi-line string, which lab.CountLines takes
// for a comment, leaving every line after it uncounted. It also fails for an
// opener in a templ attribute in single quotes, or after a backtick escaped
// inside a JavaScript template literal, which CountLines does not read as
// strings; rewording that text clears it.
func TestSourcesEndOutsideComments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		examples := All(Deps{Clock: clock.System{}, Seed: 1})
		defer func() {
			for _, ex := range examples {
				if ex.Close != nil {
					ex.Close()
				}
			}
		}()
		checked := 0
		for _, ex := range examples {
			for _, col := range lab.Columns {
				for _, src := range ex.Impls[col].Sources {
					checked++
					if lab.EndsInComment(src.Kind, src.Text) {
						t.Errorf("%s, %s: %s ends inside a block comment as CountLines reads it", ex.Slug, col, src.Path)
					}
				}
			}
		}
		if checked == 0 {
			t.Error("no source files checked")
		}
	})
}

// TestDomainMatchesImports checks that each column names, for its source
// panel, exactly the domain packages its sources import.
func TestDomainMatchesImports(t *testing.T) {
	const module = "github.com/corruptmemory/htmx-vs-datastar/"
	imports := regexp.MustCompile(`"` + regexp.QuoteMeta(module) + `(internal/domain/[a-z0-9]+)"`)
	synctest.Test(t, func(t *testing.T) {
		examples := All(Deps{Clock: clock.System{}, Seed: 1})
		defer func() {
			for _, ex := range examples {
				if ex.Close != nil {
					ex.Close()
				}
			}
		}()
		for _, ex := range examples {
			for _, col := range lab.Columns {
				impl := ex.Impls[col]
				var want []string
				for _, src := range impl.Sources {
					for _, m := range imports.FindAllStringSubmatch(src.Text, -1) {
						if !slices.Contains(want, m[1]) {
							want = append(want, m[1])
						}
					}
				}
				slices.Sort(want)
				if got := slices.Sorted(slices.Values(impl.Domain)); !slices.Equal(got, want) {
					t.Errorf("%s, %s: Domain %q, want the imported %q", ex.Slug, col, impl.Domain, want)
				}
			}
		}
	})
}
