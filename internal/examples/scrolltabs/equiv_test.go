package scrolltabs

import (
	"net/http"
	"strings"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/scrolltabs/scrolltest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// TestSDKAndRawEmitSameEvents serves both Datastar columns the page, every
// load of scrolltest.Loads and the hand-made requests: the pages differ only
// in the column's name, each load gets the same events, and each refusal the
// same status and body.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	cat := scrolltest.Catalog()
	sdk, raw := dssdk.New("/x/scrolltabs/ds-sdk", cat), dsraw.New("/x/scrolltabs/ds-raw", cat)

	s, r := scrolltest.Serve(sdk, "/"), scrolltest.Serve(raw, "/")
	if s.Code != http.StatusOK || strings.ReplaceAll(r.Body.String(), "ds-raw", "ds-sdk") != s.Body.String() {
		t.Errorf("pages differ beyond the column name:\nds-sdk %d %s\nds-raw %d %s", s.Code, s.Body.String(), r.Code, r.Body.String())
	}
	for _, l := range scrolltest.Loads() {
		s, r := scrolltest.Serve(sdk, l.Path()), scrolltest.Serve(raw, l.Path())
		se, re := ssetest.Parse(t, s.Body.Bytes()), ssetest.Parse(t, r.Body.Bytes())
		if len(se) == 0 {
			t.Errorf("%s: ds-sdk sent no events", l.Name)
		}
		if se, re := strings.ReplaceAll(eventsText(se), "ds-sdk", "ds-raw"), eventsText(re); se != re {
			t.Errorf("%s: events differ beyond the column name:\nds-sdk %s\nds-raw %s", l.Name, se, re)
		}
	}
	for _, path := range []string{"/rows/Nope?offset=0", "/rows/Kitchen?offset=x", "/rows/Kitchen?offset=-1"} {
		s, r := scrolltest.Serve(sdk, path), scrolltest.Serve(raw, path)
		if s.Code != r.Code || s.Body.String() != r.Body.String() || s.Code == http.StatusOK {
			t.Errorf("GET %s: ds-sdk %d %q, ds-raw %d %q, want the same refusal", path, s.Code, s.Body.String(), r.Code, r.Body.String())
		}
	}
}

// eventsText returns events as text, one name and data per line, for
// comparing.
func eventsText(events []sse.Event) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString(e.Name + " " + e.Data + "\n")
	}
	return b.String()
}
