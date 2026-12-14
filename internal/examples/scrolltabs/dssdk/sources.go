// Package dssdk serves infinite scroll and lazy tabs in Datastar, with
// handlers written on the Datastar Go SDK.
package dssdk

import "embed"

// Files holds the package's Go source files, for the lab's source viewer.
//
//go:embed *.go
var Files embed.FS
