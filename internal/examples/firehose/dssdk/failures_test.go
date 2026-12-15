package dssdk

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/firehosetest"
)

func TestStreamFailureLogged(t *testing.T) { firehosetest.CheckStreamFailure(t, column) }

func TestWriteFailureLogged(t *testing.T) { firehosetest.CheckWriteFailure(t, column) }

func TestClosedHose(t *testing.T) { firehosetest.CheckClosed(t, column) }

func TestHoseClosedWhileStreaming(t *testing.T) { firehosetest.CheckClosedWhileStreaming(t, column) }
