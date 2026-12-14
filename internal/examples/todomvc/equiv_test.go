package todomvc

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/todomvc/todomvctest"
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
// name, built by newHandler over a new store, in a bubble of its own: the
// page of Milk, Bread and Eggs, then, with a stream open, an add, an add of
// spaces, a todo completed and uncompleted, all completed and uncompleted,
// a rename, a rename to nothing, a delete and the same delete again, and
// "Clear completed" with none completed; then a full list's refusal, in
// another session, and the hand-made requests.
func serveColumn(t *testing.T, name string, newHandler func(string, *todos.Store) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		store := todos.New()
		defer store.Close()
		c := todomvctest.Datastar(name, "/x/todomvc/"+name, newHandler)
		h := c.New(c.Base, store)
		do := func(r *http.Request) {
			rec, _ := ssetest.EndsUnaided(t, h, todomvctest.In(todomvctest.SessA, r))
			body := rec.Body.String()
			// The decoder's own words follow the prefix, and differ.
			if b, ok := strings.CutPrefix(body, "bad signals: "); ok && b != "" {
				body = "bad signals: …"
			}
			out.answers = append(out.answers, answer{rec.Code, rec.Header().Get("Content-Type"), body})
		}
		todomvctest.Start(t, store, todomvctest.SessA)
		out.page = todomvctest.Page(t, h, todomvctest.SessA)

		s := todomvctest.OpenStream(t, h, todomvctest.SessA, todomvctest.StreamRequest("#/"))
		for _, r := range []*http.Request{
			c.Add("Tea"),
			c.Add("   "),
			c.SetCompleted("1", true),
			c.SetCompleted("1", false),
			c.SetAllCompleted(true),
			c.SetAllCompleted(false),
			c.Rename("2", "Rye bread"),
			c.Rename("2", ""),
			c.Delete("3"),
			c.Delete("3"),
			c.ClearCompleted(),
		} {
			do(r)
			synctest.Wait()
		}
		out.events = ssetest.Parse(t, s.Recorder().Body.Bytes())
		s.Close()

		todomvctest.Fill(t, store, todomvctest.SessB)
		rec := todomvctest.Serve(h, todomvctest.SessB, c.Add("One too many"))
		out.answers = append(out.answers, answer{rec.Code, rec.Header().Get("Content-Type"), rec.Body.String()})
		for _, r := range c.HandMade {
			do(r)
		}
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the same requests through both Datastar
// columns, each over its own new store: the pages must be the same, the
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
	// The stream's first app, then one for each change: the add, the todo
	// completed and uncompleted, all completed and uncompleted, the rename,
	// the rename that deleted and the delete.
	if want := 9; len(sdk.events) != want {
		t.Errorf("ds-sdk stream sent %d events, want %d", len(sdk.events), want)
	}
	for i := range raw.events {
		raw.events[i].Data = strings.ReplaceAll(raw.events[i].Data, "ds-raw", "ds-sdk")
	}
	if !reflect.DeepEqual(sdk.events, raw.events) {
		t.Errorf("stream events differ beyond the column name:\nds-sdk %+v\nds-raw %+v", sdk.events, raw.events)
	}
	if len(sdk.answers) == 0 {
		t.Error("no answers recorded")
	}
}
