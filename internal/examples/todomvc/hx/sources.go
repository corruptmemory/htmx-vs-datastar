package hx

import "embed"

// Files holds the package's Go and templ source files, for the lab's source
// viewer.
//
//go:embed *.go *.templ
var Files embed.FS
