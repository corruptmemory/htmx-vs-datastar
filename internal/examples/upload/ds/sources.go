// Package ds holds the upload example's Datastar views, which the ds-sdk and
// ds-raw columns both serve.
package ds

import "embed"

// Files holds the package's templ files, for the lab's source viewer.
//
//go:embed *.templ
var Files embed.FS
