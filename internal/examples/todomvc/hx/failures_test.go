package hx

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
)

func TestWriteFailureLogged(t *testing.T) { todomvctest.CheckWriteFailure(t, column) }

func TestClosedStore(t *testing.T) {
	todomvctest.CheckClosed(t, column, todomvctest.FilterRequest(base, "#/active"))
}
