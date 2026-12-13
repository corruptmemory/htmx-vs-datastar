package lab

import (
	"bytes"
	"fmt"

	"github.com/yuin/goldmark"
)

// renderNotes returns the HTML of md, an example's notes in Markdown,
// rendered by goldmark with its defaults: CommonMark, with raw HTML and
// dangerous link targets left out, so the result is safe to insert into a
// page.
func renderNotes(md string) (string, error) {
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(md), &buf); err != nil {
		return "", fmt.Errorf("lab: rendering notes: %w", err)
	}
	return buf.String(), nil
}
