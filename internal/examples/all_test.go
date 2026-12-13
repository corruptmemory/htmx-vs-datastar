package examples

import (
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

// TestSourcesEndOutsideComments guards the source panel's line counts. A
// file that compiles never ends inside a block comment, so one that seems to
// has a comment opener inside a string, which lab.CountLines takes for a
// comment, leaving every line after it uncounted.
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
