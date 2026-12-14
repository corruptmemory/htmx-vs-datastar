package sse

import "embed"

// Files holds the package's writer, sse.go, for the lab's source viewer. The
// parser in split.go is left out, since only the inspector and tests use it.
//
//go:embed sse.go
var Files embed.FS
