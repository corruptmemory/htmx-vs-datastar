package examples

import (
	"testing"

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
