package ds

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/sales"
)

// Signals are the chart page's signals. Measure and Show are the view
// toggles, which only the browser reads: their names start with an
// underscore, which Datastar leaves out of requests. From and To are the
// range a request for new figures carries.
type Signals struct {
	// Measure names the figures the chart draws: "units" or "dollars".
	Measure string `json:"_measure"`
	// Show holds whether the chart draws each channel's line, by the
	// channel's lower-case name.
	Show map[string]bool `json:"_show"`
	// From and To are the first and last days of the range, as YYYY-MM-DD.
	From string `json:"from"`
	To   string `json:"to"`
	// Error is why the range asked for has no figures, which #range-error
	// shows, or "" when it has them. Only the server sets it.
	Error string `json:"_error"`
	// Series holds the figures the chart draws. Datastar leaves a signal
	// whose name starts with an underscore out of requests, so the figures
	// travel only from the server.
	Series *sales.Series `json:"_series,omitempty"`
}

// PageSignals returns the page's signals as JSON: units, every channel
// shown, an empty error, and s, the figures of the days from through to.
func PageSignals(from, to time.Time, s sales.Series) string {
	show := map[string]bool{}
	for _, c := range sales.Channels {
		show[key(c)] = true
	}
	b, _ := json.Marshal(Signals{
		Measure: "units",
		Show:    show,
		From:    from.Format(time.DateOnly),
		To:      to.Format(time.DateOnly),
		Series:  &s,
	})
	return string(b)
}

// SeriesSignals returns the signals that replace the chart's figures with s
// and empty #range-error.
func SeriesSignals(s sales.Series) map[string]any {
	return map[string]any{"_series": s, "_error": ""}
}

// ErrorSignals returns the signals that show msg, why the range asked for
// has no figures, in #range-error, and leave the figures alone.
func ErrorSignals(msg string) map[string]any {
	return map[string]any{"_error": msg}
}

// key returns the key of the channel called name in Show.
func key(name string) string { return strings.ToLower(name) }
