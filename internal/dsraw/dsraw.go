// Package dsraw speaks Datastar's server protocol with only the standard
// library: event names, data-line framing and signal reading, the parts of
// the Datastar Go SDK a handler needs.
package dsraw

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

// Datastar's event names.
const (
	EventPatchElements = "datastar-patch-elements"
	EventPatchSignals  = "datastar-patch-signals"
)

// ReadSignals decodes the signals Datastar sent with r into v, a pointer.
// GET and DELETE requests carry them as JSON in the "datastar" query
// parameter; other methods carry them as the JSON body. A GET or DELETE
// without the parameter leaves v untouched and returns nil.
func ReadSignals(r *http.Request, v any) error {
	var b []byte
	if r.Method == http.MethodGet || r.Method == http.MethodDelete {
		q := r.URL.Query().Get("datastar")
		if q == "" {
			return nil
		}
		b = []byte(q)
	} else {
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(r.Body); err != nil {
			return fmt.Errorf("read body: %w", err)
		}
		b = buf.Bytes()
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("decode signals: %w", err)
	}
	return nil
}

// Patch positions an elements patch. The zero value patches by element id
// and replaces the element (Datastar's outer mode).
type Patch struct {
	// Selector is a CSS selector for the target; empty means match by id.
	Selector string
	// Mode is a Datastar patch mode such as "inner"; empty or "outer" is the
	// default and is not sent.
	Mode string
}

// Stream sends Datastar events over one SSE response.
type Stream struct {
	w *sse.Writer
}

// NewStream starts an event stream on w and flushes its headers.
func NewStream(w http.ResponseWriter, r *http.Request) (*Stream, error) {
	sw, err := sse.NewWriter(w, r)
	if err != nil {
		return nil, err
	}
	return &Stream{w: sw}, nil
}

// PatchElements sends html as a datastar-patch-elements event positioned by
// p. It returns the request context's error once the request is done.
func (s *Stream) PatchElements(html string, p Patch) error {
	var lines []string
	if p.Selector != "" {
		lines = append(lines, "selector "+p.Selector)
	}
	if p.Mode != "" && p.Mode != "outer" {
		lines = append(lines, "mode "+p.Mode)
	}
	if html != "" {
		for _, l := range strings.Split(html, "\n") {
			lines = append(lines, "elements "+l)
		}
	}
	return s.w.Send(sse.Event{Name: EventPatchElements, Data: strings.Join(lines, "\n")})
}

// ExecuteScript runs js in the browser: it appends to the body a script
// element holding js, which removes itself once it has run. It sends what
// the Datastar Go SDK's ExecuteScript sends with its default options.
func (s *Stream) ExecuteScript(js string) error {
	return s.PatchElements(`<script data-effect="el.remove()">`+js+`</script>`, Patch{Selector: "body", Mode: "append"})
}

// PatchSignals sends v, marshalled as compact JSON, as a
// datastar-patch-signals event.
func (s *Stream) PatchSignals(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode signals: %w", err)
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		lines[i] = "signals " + l
	}
	return s.w.Send(sse.Event{Name: EventPatchSignals, Data: strings.Join(lines, "\n")})
}

// RenderString renders c with ctx and returns the HTML.
func RenderString(ctx context.Context, c templ.Component) (string, error) {
	var b strings.Builder
	if err := c.Render(ctx, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}
