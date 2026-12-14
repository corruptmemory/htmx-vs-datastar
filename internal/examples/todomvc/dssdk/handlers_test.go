package dssdk

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
)

// column is how the page of this column talks to its handler.
var column = todomvctest.Datastar("ds-sdk", "/x/todomvc/ds-sdk", New)

func TestPage(t *testing.T) { todomvctest.CheckPage(t, column) }

func TestCounts(t *testing.T) { todomvctest.CheckCounts(t, column) }

func TestActions(t *testing.T) { todomvctest.CheckActions(t, column) }

func TestHandMade(t *testing.T) { todomvctest.CheckHandMade(t, column) }

func TestRoutes(t *testing.T) { todomvctest.CheckRoutes(t, column) }

func TestEscaped(t *testing.T) { todomvctest.CheckEscaped(t, column) }

func TestSessions(t *testing.T) { todomvctest.CheckSessions(t, column) }

func TestStream(t *testing.T) { todomvctest.CheckStream(t, column) }
