package hx

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/livelisttest"
)

// column is how the page of this column talks to its handler.
var column = livelisttest.HTMX("/x/livelist/htmx", New)

func TestPage(t *testing.T) { livelisttest.CheckPage(t, column) }

func TestStream(t *testing.T) { livelisttest.CheckStream(t, column) }

func TestActions(t *testing.T) { livelisttest.CheckActions(t, column) }

func TestEscaped(t *testing.T) { livelisttest.CheckEscaped(t, column) }
