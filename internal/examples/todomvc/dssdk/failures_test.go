package dssdk

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
)

func TestStreamFailureLogged(t *testing.T) { todomvctest.CheckStreamFailure(t, column) }

func TestWriteFailureLogged(t *testing.T) { todomvctest.CheckWriteFailure(t, column) }

func TestClosedStore(t *testing.T) {
	todomvctest.CheckClosed(t, column, todomvctest.StreamRequest("#/"))
}

func TestStoreClosedWhileStreaming(t *testing.T) { todomvctest.CheckClosedWhileStreaming(t, column) }
