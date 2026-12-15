package dsraw

import (
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/firehosetest"
)

// column is how the page of this column talks to its handler.
var column = firehosetest.Datastar("ds-raw", "/x/firehose/ds-raw", New)

func TestPage(t *testing.T) { firehosetest.CheckPage(t, column) }

func TestActions(t *testing.T) { firehosetest.CheckActions(t, column) }

func TestHandMade(t *testing.T) { firehosetest.CheckHandMade(t, column) }

func TestStream(t *testing.T) { firehosetest.CheckStream(t, column) }

func TestSessions(t *testing.T) { firehosetest.CheckSessions(t, column) }
