// Package dsraw serves infinite scroll and lazy tabs in Datastar, with
// handlers written on the standard library and a small shared package of
// Datastar framing.
package dsraw

import "embed"

// Files holds the package's Go source files, for the lab's source viewer.
//
//go:embed *.go
var Files embed.FS
