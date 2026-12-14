package lab

import (
	"os"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestCountLines(t *testing.T) {
	tests := []struct {
		name string
		kind SourceKind
		text string
		want int
	}{
		{"go empty", SourceGo, "", 0},
		{"go blank lines", SourceGo, "  \n\t\n\n", 0},
		{"go line comment", SourceGo, "// c", 0},
		{"go indented line comment", SourceGo, "\t// c", 0},
		{"go code then line comment", SourceGo, "x := 1 // c", 1},
		{"go block comment", SourceGo, "/* a\nb */", 0},
		{"go starred block comment", SourceGo, "/*\n * a\n */", 0},
		{"go code before block", SourceGo, "x := 1 /* a\nb */", 1},
		{"go code after block", SourceGo, "/* a\nb */ x := 1", 1},
		{"go code after one-line block", SourceGo, "/* a */ x := 1", 1},
		{"go block then line comment", SourceGo, "/* a */ // b", 0},
		{"go line comment does not open a block", SourceGo, "// a /* b\nx := 1", 1},
		{"go small file", SourceGo, "// Package p is p.\npackage p\n\n// F does nothing.\nfunc F() {}\n", 2},
		{"go comment marker in a string counts", SourceGo, `s := "// not a comment"`, 1},
		{"go html comment is code", SourceGo, "<!-- c -->", 1},
		{"templ html comment", SourceTempl, "<!-- c -->", 0},
		{"templ html block comment", SourceTempl, "<!-- a\nb\n-->", 0},
		{"templ markup then html comment", SourceTempl, "<p>hi</p> <!-- c -->", 1},
		{"templ html comment then markup", SourceTempl, "<!-- c --> <p>hi</p>", 1},
		{"templ go comments", SourceTempl, "// c\n/* a\nb */", 0},
		{"templ component", SourceTempl, "package ds\n\n// V is a view.\ntempl V() {\n\t<p>hi</p>\n}\n", 4},
		{"js line comment", SourceJS, "// c", 0},
		{"js block comment", SourceJS, "/* a\nb */", 0},
		{"js code", SourceJS, "const a = 1; // c\nlet b = 2;", 2},
		{"js html comment is code", SourceJS, "<!-- c -->", 1},
		{"crlf line ends", SourceGo, "// c\r\nx := 1\r\n\r\n", 1},
		{"go block opener in a string", SourceGo, "s := \"/*\"\nt := 1\n", 2},
		{"js block opener in a string", SourceJS, "const g = 'a/*b';\nlet n = 1;\n", 2},
		{"go escaped quote stays in the string", SourceGo, "u := \"a\\\"//b\"\n", 1},
		{"go rune holding a double quote", SourceGo, "c := '\"' /* a\nb\n*/\nd := 2\n", 2},
		{"go raw string", SourceGo, "r := `//x`\n", 1},
		{"templ apostrophe is text", SourceTempl, "<p>Don't</p> <!-- a\nb -->\n<p>x</p>\n", 2},
		{"go unclosed quote ends at the line's end", SourceGo, "s := \"open\n/* a\nb */\nt := 1\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CountLines(tt.kind, tt.text); got != tt.want {
				t.Errorf("CountLines(%s, %q) = %d, want %d", tt.kind, tt.text, got, tt.want)
			}
		})
	}
}

func TestLoadSourcesFilters(t *testing.T) {
	const (
		handlers = "package dsraw\n\n// H handles.\nfunc H() {}\n"
		views    = "package ds\n\ntempl V() {\n\t<p>hi</p>\n}\n"
		widget   = "// A widget.\nconst w = 1;\n"
	)
	fsys := fstest.MapFS{
		"handlers.go":      {Data: []byte(handlers)},
		"handlers_test.go": {Data: []byte("package dsraw\n")},
		"views_templ.go":   {Data: []byte("package ds\n")},
		"sources.go":       {Data: []byte("package dsraw\n")},
		"views.templ":      {Data: []byte(views)},
		"widget.js":        {Data: []byte(widget)},
		"notes.md":         {Data: []byte("# Notes\n")},
		"sub/inner.go":     {Data: []byte("package sub\n")},
	}
	got, err := LoadSources(fsys, "internal/examples/demo/dsraw", true)
	if err != nil {
		t.Fatalf("LoadSources: %v", err)
	}
	want := []Source{
		{Path: "internal/examples/demo/dsraw/handlers.go", Kind: SourceGo, Text: handlers, Lines: 2, Shared: true},
		{Path: "internal/examples/demo/dsraw/views.templ", Kind: SourceTempl, Text: views, Lines: 4, Shared: true},
		{Path: "internal/examples/demo/dsraw/widget.js", Kind: SourceJS, Text: widget, Lines: 1, Shared: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadSources =\n%+v\nwant\n%+v", got, want)
	}
}

func TestEndsInComment(t *testing.T) {
	tests := []struct {
		name string
		kind SourceKind
		text string
		want bool
	}{
		{"go no comment", SourceGo, "package p\n", false},
		{"go closed block", SourceGo, "/* a\nb */\npackage p\n", false},
		{"go opener in a string", SourceGo, "x := \"/*\"\n", false},
		{"go route glob in a string", SourceGo, "r.Get(\"/static/*\", h)\nfunc F() {}\n", false},
		{"go opener in a multi-line raw string", SourceGo, "s := `a\n/* b\n`\nfunc F() {}\n", true},
		{"go opener in a line comment", SourceGo, "// see /static/*\nfunc F() {}\n", false},
		{"templ open html comment", SourceTempl, "<!-- a\n<p>hi</p>\n", true},
		{"js glob in a string", SourceJS, "const g = \"src/*.js\";\n", false},
		{"js opener in a multi-line template literal", SourceJS, "const t = `a\n/* b`;\n", true},
		{"templ opener in a single-quoted attribute", SourceTempl, "<p class='a/*b'>hi</p>\n", true},
		{"templ opener in a double-quoted attribute", SourceTempl, "<p class=\"a/*b\">hi</p>\n", false},
		{"js opener after an escaped backtick", SourceJS, "const t = `a\\`/*b`;\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EndsInComment(tt.kind, tt.text); got != tt.want {
				t.Errorf("EndsInComment(%s, %q) = %v, want %v", tt.kind, tt.text, got, tt.want)
			}
		})
	}
}

func TestMustSources(t *testing.T) {
	own := fstest.MapFS{"handlers.go": {Data: []byte("package a\n")}}
	shared := fstest.MapFS{"sse.go": {Data: []byte("package sse\n")}}
	got := MustSources(
		Package{FS: own, Dir: "internal/examples/demo/a"},
		Package{FS: shared, Dir: "internal/sse", Shared: true},
	)
	want := []Source{
		{Path: "internal/examples/demo/a/handlers.go", Kind: SourceGo, Text: "package a\n", Lines: 1},
		{Path: "internal/sse/sse.go", Kind: SourceGo, Text: "package sse\n", Lines: 1, Shared: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MustSources =\n%+v\nwant\n%+v", got, want)
	}

	defer func() {
		if recover() == nil {
			t.Error("MustSources of an unreadable package did not panic")
		}
	}()
	MustSources(Package{FS: os.DirFS(t.TempDir() + "/missing"), Dir: "internal/missing"})
}
