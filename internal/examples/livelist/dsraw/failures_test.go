package dsraw

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/livelisttest"
)

func TestStreamFailureLogged(t *testing.T) { livelisttest.CheckStreamFailure(t, column) }

func TestWriteFailureLogged(t *testing.T) { livelisttest.CheckWriteFailure(t, column) }

func TestClosedList(t *testing.T) { livelisttest.CheckClosed(t, column) }

func TestListClosedWhileStreaming(t *testing.T) { livelisttest.CheckClosedWhileStreaming(t, column) }
