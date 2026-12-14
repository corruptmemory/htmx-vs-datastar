package catalogfile

import "embed"

// Files holds the package's Go source files, for the lab's source viewer.
//
//go:embed *.go
var Files embed.FS
