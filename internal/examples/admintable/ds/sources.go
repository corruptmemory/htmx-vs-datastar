// Package ds holds the admin table's Datastar signal model and views, which
// the ds-sdk and ds-raw columns both serve.
package ds

import "embed"

// Files holds the package's Go and templ source files, for the lab's source
// viewer.
//
//go:embed *.go *.templ
var Files embed.FS
