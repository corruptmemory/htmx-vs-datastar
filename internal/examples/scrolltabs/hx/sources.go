// Package hx serves infinite scroll and lazy tabs in htmx 4, with handlers
// written on the standard library.
package hx

import "embed"

// Files holds the package's Go and templ source files, for the lab's source
// viewer.
//
//go:embed *.go *.templ
var Files embed.FS
