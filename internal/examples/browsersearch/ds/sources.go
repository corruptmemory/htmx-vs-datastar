// Package ds holds active search in the browser's Datastar views and its one
// Datastar handler, which the ds-sdk and ds-raw columns both serve. The
// handler serves the page and the packed catalog, neither of which needs the
// Datastar SDK.
package ds

import "embed"

// Files holds the package's Go and templ source files, for the lab's source
// viewer.
//
//go:embed *.go *.templ
var Files embed.FS
