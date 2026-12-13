// Package assets embeds the static files the app serves under /static.
package assets

import "embed"

// StaticFS contains all web assets served from /static.
//
//go:embed static
var StaticFS embed.FS
