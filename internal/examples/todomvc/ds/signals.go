package ds

import (
	"strconv"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
)

// Signals are the signals an add carries: title, the new-todo field's
// text. Every signal of the page is local and never sent; the add sends
// title as its payload.
type Signals struct {
	Title string `json:"title"`
}

// Edit is the signals an edit's save carries: the text of its field,
// title, which every save the page sends holds. Title is nil when the
// signals lack it.
type Edit struct {
	Title *string `json:"title"`
}

// Added is the answer to an add the list carried out, as signals: an
// empty new-todo field, _title, and an empty error line.
var Added = map[string]string{"_title": "", "_error": ""}

// Full is the answer to an add to a full list, as signals: the error line.
// The new-todo field keeps its text.
var Full = map[string]string{"_error": "The list is full: " + strconv.Itoa(todos.MaxTodos) + " todos."}
