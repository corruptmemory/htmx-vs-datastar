package lab

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// SourceKind is the language of a source file, which picks its comment
// syntax and its tab in the source panel.
type SourceKind string

const (
	// SourceGo is a Go file.
	SourceGo SourceKind = "go"
	// SourceTempl is a templ file.
	SourceTempl SourceKind = "templ"
	// SourceJS is a JavaScript file.
	SourceJS SourceKind = "js"
)

// Source is one file of an example column, as the source panel shows it.
type Source struct {
	// Path is the file's path in the repository, such as
	// "internal/sse/sse.go".
	Path string
	// Kind is the file's language.
	Kind SourceKind
	// Text is the file's content.
	Text string
	// Lines is the file's count of lines of code, from [CountLines].
	Lines int
	// Shared marks a file of a package that several examples use; the
	// source panel counts it apart from the example's own files.
	Shared bool
}

// LoadSources returns the source files at the root of fsys, such as a
// package's embedded files, in name order. It keeps Go, templ and
// JavaScript files and leaves out tests (_test.go), generated templ code
// (_templ.go) and the package's sources.go, which only embeds the files.
// Each Source's Path is dir/name, where dir is the package's directory in
// the repository, and each is marked shared as given.
func LoadSources(fsys fs.FS, dir string, shared bool) ([]Source, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("lab: sources of %s: %w", dir, err)
	}
	var out []Source
	for _, e := range entries {
		kind, ok := sourceKind(e.Name())
		if e.IsDir() || !ok {
			continue
		}
		b, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("lab: sources of %s: %w", dir, err)
		}
		out = append(out, Source{
			Path:   path.Join(dir, e.Name()),
			Kind:   kind,
			Text:   string(b),
			Lines:  CountLines(kind, string(b)),
			Shared: shared,
		})
	}
	return out, nil
}

// Package names the source files of one Go package for the source panel.
type Package struct {
	// FS holds the package's files, such as the embed.FS of its sources.go.
	FS fs.FS
	// Dir is the package's directory in the repository, such as
	// "internal/sse".
	Dir string
	// Shared marks a package that several examples use; the source panel
	// counts its lines apart from the example's own.
	Shared bool
}

// MustSources returns the source files of pkgs, in order, each package's
// read by [LoadSources]. It panics when a package's files cannot be read,
// which for embedded files only a broken build causes.
func MustSources(pkgs ...Package) []Source {
	var out []Source
	for _, p := range pkgs {
		srcs, err := LoadSources(p.FS, p.Dir, p.Shared)
		if err != nil {
			panic(err)
		}
		out = append(out, srcs...)
	}
	return out
}

// sourceKind returns the kind of the file called name, and false for a file
// the source panel leaves out.
func sourceKind(name string) (SourceKind, bool) {
	switch {
	case name == "sources.go", strings.HasSuffix(name, "_test.go"), strings.HasSuffix(name, "_templ.go"):
		return "", false
	case strings.HasSuffix(name, ".go"):
		return SourceGo, true
	case strings.HasSuffix(name, ".templ"):
		return SourceTempl, true
	case strings.HasSuffix(name, ".js"):
		return SourceJS, true
	}
	return "", false
}

// comment is one kind of comment: an opener, and the closer of a block
// comment, or "" for a comment that runs to the end of the line.
type comment struct{ open, close string }

// CountLines returns the number of lines of code in text, a file of kind:
// the lines that hold something other than space and comments. Every kind
// has // and /* */ comments; templ also has <!-- --> comments. A line with
// code and a comment counts, and a line wholly inside a block comment does
// not.
//
// A comment marker inside a string that opens and closes on one line is not
// a comment. Strings are quoted spans found line by line: "…", '…' and `…`,
// except '…' in templ, where an apostrophe is far more often text than a
// quote. A quote not closed on its line runs to the line's end, so a marker
// on a later line of a multi-line string, such as a Go raw string or a
// JavaScript template literal, is taken for a comment. That inaccuracy is
// accepted: a line of such a string that starts with the marker, or a line a
// false /* seems to open a comment over, is not counted.
func CountLines(kind SourceKind, text string) int {
	n, _ := scan(kind, text)
	return n
}

// EndsInComment reports whether text, a file of kind, ends inside a block
// comment as [CountLines] reads it. A file that compiles cannot, so a true
// answer means CountLines took a comment opener inside a multi-line string
// for a comment and left the lines after it uncounted.
//
// The answer can also be true for a file that is fine, for the two reasons
// that [CountLines] counts a quote it does not read as one: an opener inside a
// templ attribute in single quotes, and an opener after a backtick escaped
// inside a JavaScript template literal, which CountLines takes for the
// literal's end. The file's author rewords the text.
func EndsInComment(kind SourceKind, text string) bool {
	_, closer := scan(kind, text)
	return closer != ""
}

// scan returns the lines of code in text, a file of kind, and the closer of
// the block comment still open at its end ("" for none).
func scan(kind SourceKind, text string) (n int, closer string) {
	comments := []comment{{"//", ""}, {"/*", "*/"}}
	quotes := "\"'`"
	if kind == SourceTempl {
		comments = append(comments, comment{"<!--", "-->"})
		quotes = "\"`"
	}
	for line := range strings.SplitSeq(text, "\n") {
		var code bool
		code, closer = scanLine(line, closer, comments, quotes)
		if code {
			n++
		}
	}
	return n, closer
}

// scanLine reports whether line holds code, given closer, the closer of the
// block comment open where the line starts ("" for none), and quotes, the
// characters that open a string outside a comment. It also returns the
// closer of the block comment still open where the line ends.
func scanLine(line, closer string, comments []comment, quotes string) (code bool, open string) {
	rest := line
	for {
		if closer != "" {
			i := strings.Index(rest, closer)
			if i < 0 {
				return code, closer
			}
			rest = rest[i+len(closer):]
			closer = ""
		}
		at, c := firstComment(rest, comments, quotes)
		if at < 0 {
			return code || strings.TrimSpace(rest) != "", ""
		}
		code = code || strings.TrimSpace(rest[:at]) != ""
		if c.close == "" {
			return code, ""
		}
		rest = rest[at+len(c.open):]
		closer = c.close
	}
}

// firstComment returns where the earliest comment opener in s starts, and
// its comment, or -1 when s has none. It reads s from the left and skips
// each quoted span: at a character of quotes it jumps past the same
// character that closes the span, so an opener inside a string does not
// count. A backslash escapes the next character inside "…" and '…', but not
// inside `…`, which is a raw string in Go. A quote with no closer runs to the
// end of s.
func firstComment(s string, comments []comment, quotes string) (int, comment) {
	for i := 0; i < len(s); i++ {
		if q := s[i]; strings.IndexByte(quotes, q) >= 0 {
			end := closingQuote(s[i+1:], q)
			if end < 0 {
				return -1, comment{}
			}
			i += 1 + end // the closing quote; the loop steps past it
			continue
		}
		for _, c := range comments {
			if strings.HasPrefix(s[i:], c.open) {
				return i, c
			}
		}
	}
	return -1, comment{}
}

// closingQuote returns the index in s of the quote q that closes a span
// opened just before s, or -1 when s has none. A backslash escapes the next
// character, except in a span quoted with `.
func closingQuote(s string, q byte) int {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == q:
			return i
		case s[i] == '\\' && q != '`':
			i++
		}
	}
	return -1
}
