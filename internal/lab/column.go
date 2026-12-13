package lab

import "slices"

// Column names one of an example's three implementations. Each is served
// under /x/{slug}/{column}/ in a pane of its own.
type Column string

const (
	// DSSDK is the Datastar implementation whose handlers use the Datastar
	// Go SDK.
	DSSDK Column = "ds-sdk"
	// DSRaw is the Datastar implementation whose handlers use only the
	// standard library.
	DSRaw Column = "ds-raw"
	// HTMX is the htmx 4 implementation.
	HTMX Column = "htmx"
)

// Columns lists every column in the order the comparison page shows them.
var Columns = []Column{DSSDK, DSRaw, HTMX}

// Label returns the column's heading on the comparison page, or the column's
// own name for a column not in [Columns].
func (c Column) Label() string {
	switch c {
	case DSSDK:
		return "Datastar + SDK"
	case DSRaw:
		return "Datastar, raw"
	case HTMX:
		return "htmx 4"
	}
	return string(c)
}

// known reports whether c is one of [Columns].
func (c Column) known() bool { return slices.Contains(Columns, c) }

// Group is a section of the lab index.
type Group string

const (
	// AppPatterns groups the examples that build a pattern of a business
	// application.
	AppPatterns Group = "app"
	// Probes groups the examples that test one capability of the libraries.
	Probes Group = "probe"
)
