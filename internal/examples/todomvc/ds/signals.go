package ds

import (
	"strconv"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/todos"
)

// Signals are the signals the page's requests carry: the new-todo field's
// title, which an edit's save sends as its own, and, to the stream alone,
// the route, filter.
type Signals struct {
	Title  string `json:"title"`
	Filter string `json:"filter"`
}

// Added is the answer to an add the list carried out, as signals: an
// empty new-todo field and an empty error line.
var Added = map[string]string{"title": "", "_error": ""}

// Full is the answer to an add to a full list, as signals: the error line.
// The new-todo field keeps its text.
var Full = map[string]string{"_error": "The list is full: " + strconv.Itoa(todos.MaxTodos) + " todos."}

// Filter is a route of the app, the URL's hash: which todos the list
// shows.
type Filter string

// The routes of the app.
const (
	All       Filter = "#/"
	Active    Filter = "#/active"
	Completed Filter = "#/completed"
)

// ParseFilter returns the route that hash, such as "#/active", names. Any
// hash the app does not route, the empty one included, is [All].
func ParseFilter(hash string) Filter {
	switch f := Filter(hash); f {
	case Active, Completed:
		return f
	}
	return All
}

// Shows reports whether the list shows td under f.
func (f Filter) Shows(td todos.Todo) bool {
	switch f {
	case Active:
		return !td.Completed
	case Completed:
		return td.Completed
	}
	return true
}
