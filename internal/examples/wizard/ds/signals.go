package ds

import (
	"encoding/json"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
)

// Signals are the wizard's signals: the step shown and the draft, one signal
// bound to each field. Every request carries them all, so the server needs
// no draft of its own.
type Signals struct {
	// Step is the step shown, from 1 to [wizard.Steps].
	Step int `json:"step"`
	wizard.Draft
}

// PageSignals returns the page's signals as JSON: step 1 and d.
func PageSignals(d wizard.Draft) string {
	b, _ := json.Marshal(Signals{Step: 1, Draft: d}) // strings, a bool and an int cannot fail
	return string(b)
}

// StepSignals returns the signals that show step n.
func StepSignals(n int) map[string]int {
	return map[string]int{"step": n}
}
