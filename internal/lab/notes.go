package lab

import (
	"bytes"
	"fmt"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// notesMarkdown renders the examples' notes: CommonMark and GitHub's tables,
// with goldmark's default of leaving out raw HTML and dangerous link
// targets.
var notesMarkdown = goldmark.New(goldmark.WithExtensions(extension.Table))

// renderNotes returns the HTML of md, an example's notes in Markdown, as
// [notesMarkdown] renders it. Raw HTML and dangerous link targets are left
// out, so the result is safe to insert into a page.
func renderNotes(md string) (string, error) {
	var buf bytes.Buffer
	if err := notesMarkdown.Convert([]byte(md), &buf); err != nil {
		return "", fmt.Errorf("lab: rendering notes: %w", err)
	}
	return buf.String(), nil
}
