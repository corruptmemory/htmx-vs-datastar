package firehose

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/dsraw"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/dssdk"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/firehosetest"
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

// answer is the status, the headers a Datastar page reads and the body of
// an answer that is not a stream.
type answer struct {
	status      int
	contentType string
	selector    string
	mode        string
	body        string
}

// serveColumn runs the page's requests against the Datastar column called
// name, built by newHandler over a new hose, in a bubble of its own: the
// page, then, with the update stream open, Start, 300 ms at 10 a second, a
// rate change to 60, 100 ms at 60 a second, Stop and a second of nothing;
// then the rates 7 and x and the hand-made requests.
func serveColumn(t *testing.T, name string, newHandler func(string, *domain.Hose) http.Handler) served {
	t.Helper()
	var out served
	synctest.Test(t, func(t *testing.T) {
		hose := domain.New(clock.System{}, firehosetest.Seed)
		defer hose.Close()
		c := firehosetest.Datastar(name, "/x/firehose/"+name, newHandler)
		h := c.New(c.Base, hose)
		do := func(r *http.Request) {
			rec, _ := ssetest.EndsUnaided(t, h, firehosetest.In(firehosetest.SessA, r))
			body := rec.Body.String()
			// The decoder's own words follow the prefix, and differ.
			if b, ok := strings.CutPrefix(body, "bad signals: "); ok && b != "" {
				body = "bad signals: …"
			}
			out.answers = append(out.answers, answer{rec.Code, rec.Header().Get("Content-Type"),
				rec.Header().Get("datastar-selector"), rec.Header().Get("datastar-mode"), body})
		}
		out.page = firehosetest.GetPage(t, h, firehosetest.SessA)

		s := firehosetest.OpenStream(t, h, firehosetest.SessA, firehosetest.StreamRequest())
		for _, step := range []struct {
			r    *http.Request
			wait time.Duration
		}{
			{c.Start(), 300 * time.Millisecond},
			{c.Rate("60"), 100 * time.Millisecond},
			{c.Stop(), time.Second},
		} {
			do(step.r)
			time.Sleep(step.wait)
			synctest.Wait()
		}
		out.events = ssetest.Parse(t, s.Recorder().Body.Bytes())
		s.Close()

		do(c.Rate("7"))
		do(c.Rate("x"))
		for _, r := range c.HandMade {
			do(r)
		}
	})
	return out
}

// TestSDKAndRawEmitSameEvents runs the same requests through both Datastar
// columns, each over its own new hose of one seed: the pages must be the
// same, the answers the same, and the stream's events the same, once the
// column's name is set aside.
func TestSDKAndRawEmitSameEvents(t *testing.T) {
	sdk := serveColumn(t, "ds-sdk", dssdk.New)
	raw := serveColumn(t, "ds-raw", dsraw.New)

	if page := strings.ReplaceAll(raw.page, "ds-raw", "ds-sdk"); page != sdk.page {
		t.Errorf("pages differ beyond the column name:\nds-sdk %s\nds-raw %s", sdk.page, raw.page)
	}
	if !reflect.DeepEqual(sdk.answers, raw.answers) {
		t.Errorf("answers differ:\nds-sdk %+v\nds-raw %+v", sdk.answers, raw.answers)
	}
	// Three updates at 10 a second, then six at 60.
	if want := 9; len(sdk.events) != want {
		t.Errorf("ds-sdk stream sent %d events, want %d", len(sdk.events), want)
	}
	if !reflect.DeepEqual(sdk.events, raw.events) {
		t.Errorf("stream events differ:\nds-sdk %.400v\nds-raw %.400v", sdk.events, raw.events)
	}
	if len(sdk.answers) == 0 {
		t.Error("no answers recorded")
	}
}
