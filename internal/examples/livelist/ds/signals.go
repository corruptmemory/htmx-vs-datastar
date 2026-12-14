package ds

import (
	"errors"
	"strconv"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/livelist"
)

// Signals are the signals the page sends with its requests: the add
// field's text.
type Signals struct {
	Text string `json:"text"`
}

// Added is the answer to an add the list carried out, as signals: an
// empty add field and an empty error line.
var Added = map[string]string{"text": "", "_error": ""}

// Refused returns the answer to an action the list refused, as signals:
// the error line, set to msg. The add field keeps its text.
func Refused(msg string) map[string]string { return map[string]string{"_error": msg} }

// Changed is the answer to a done box or a Delete the list carried out, as
// signals: an empty error line.
var Changed = Refused("")

// Refusal returns the error line's copy for err when it is an error the
// list refuses an action with, and false for any other error.
func Refusal(err error) (string, bool) {
	switch {
	case errors.Is(err, livelist.ErrEmpty):
		return "Type something to add.", true
	case errors.Is(err, livelist.ErrFull):
		return "The list is full: " + strconv.Itoa(livelist.MaxItems) + " items.", true
	case errors.Is(err, livelist.ErrNotFound):
		return "That item is no longer on the list.", true
	}
	return "", false
}
