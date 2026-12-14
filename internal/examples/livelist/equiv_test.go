package livelist

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/livelist/livelisttest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse/ssetest"
)

// served is what one Datastar column sent for one run of the page's
// requests: the page, the answer to each action, and the events of a stream
// open throughout.
type served struct {
	page    string
	answers []answer
	events  []sse.Event
}

// answer is the status, Content-Type and body of an answer that is not a
// stream.
type answer struct {
	status      int
	contentType string
	body        string
}

// serveColumn runs the page's requests against the Datastar column called
// name, built by newHandler over a new list, in a bubble of its own: the
// page for Bea, then, with a stream open, an add, an add of spaces, a done
// box ticked and cleared, a delete and the same delete again, a full list's
// refusal, and the hand-made requests.
func serveColumn(t *testing.T, name string, newHandler func(string, *domain.List) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		list := domain.New()
		defer list.Close()
		c := livelisttest.Datastar(name, "/x/livelist/"+name, newHandler)
		h := c.New(c.Base, list)
		do := func(r *http.Request) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			body := rec.Body.String()
			// The decoder's own words follow the prefix, and differ.
			if b, ok := strings.CutPrefix(body, "bad signals: "); ok && b != "" {
				body = "bad signals: …"
			}
			out.answers = append(out.answers, answer{rec.Code, rec.Header().Get("Content-Type"), body})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/?user=Bea", nil))
		out.page = rec.Body.String()

		s := livelisttest.Open(t, h)
		for _, r := range []*http.Request{
			c.Add("Bea", "Milk"),
			c.Add("Bea", "   "),
			c.Done("1", true),
			c.Done("1", false),
			c.Delete("2"),
			c.Delete("2"),
		} {
			do(r)
			synctest.Wait()
		}
		// Fill the list, one add at a time, each sent on the stream.
		for n := len(livelisttest.View(t, list).Items); n < domain.MaxItems; n++ {
			if _, err := list.Add("Item "+strconv.Itoa(n+1), "Ada"); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		do(c.Add("Cy", "One too many"))
		for _, r := range c.HandMade {
			do(r)
		}
		synctest.Wait()
		out.events = ssetest.Parse(t, s.Recorder().Body.Bytes())
		s.Close()
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the same requests through both Datastar
// columns, each over its own new list: the pages must be the same, the
// answers the same, and the stream's events the same, once the column's
// name is set aside.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	sdk := serveColumn(t, "ds-sdk", dssdk.New)
	raw := serveColumn(t, "ds-raw", dsraw.New)

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	if !reflect.DeepEqual(sdk.answers, raw.answers) {
		t.Errorf("answers differ:\nds-sdk %+v\nds-raw %+v", sdk.answers, raw.answers)
	}
	// The stream's first list, then one for each change: the add, the box
	// ticked and cleared, the delete, and the adds that filled the list.
	if want := 5 + domain.MaxItems - 3; len(sdk.events) != want {
		t.Errorf("ds-sdk stream sent %d events, want %d", len(sdk.events), want)
	}
	for i := range raw.events {
		raw.events[i].Data = strings.ReplaceAll(raw.events[i].Data, "ds-raw", "ds-sdk")
	}
	if !reflect.DeepEqual(sdk.events, raw.events) {
		t.Errorf("stream events differ beyond the column name:\nds-sdk %+v\nds-raw %+v", sdk.events, raw.events)
	}
}
