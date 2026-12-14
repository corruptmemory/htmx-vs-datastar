package ds

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/users"
)

// Signals are the page's signals, which every request carries: the table's
// query, the selection, whose keys are "u" and a user's ID and whose values
// are the row checkboxes, and the fields of each row being edited, under
// the same keys.
type Signals struct {
	Q        string          `json:"q"`
	Role     users.Role      `json:"role"`
	Sort     users.Field     `json:"sort"`
	Desc     bool            `json:"desc"`
	Page     int             `json:"page"`
	Selected map[string]bool `json:"selected"`
	Edit     map[string]Edit `json:"edit,omitempty"`
}

// Edit holds the fields of a row being edited.
type Edit struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Query returns the table query the signals hold.
func (s Signals) Query() users.Query {
	return users.Query{Q: s.Q, Role: s.Role, Sort: s.Sort, Desc: s.Desc, Page: s.Page}
}

// SelectedIDs returns the IDs of the selected users, in order.
func (s Signals) SelectedIDs() []int {
	var ids []int
	for k, on := range s.Selected {
		if id, err := strconv.Atoi(strings.TrimPrefix(k, "u")); on && err == nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// EditOf returns the edit signals of the user with the given ID.
func (s Signals) EditOf(id int) Edit { return s.Edit["u"+strconv.Itoa(id)] }

// Editing returns the signals that hold u's fields for its edit row.
func Editing(u users.User) map[string]any {
	return map[string]any{"edit": map[string]Edit{key(u): {Name: u.Name, Email: u.Email, Role: string(u.Role)}}}
}

// Edited returns the signals that remove the edit signals of u, whose row
// is no longer being edited.
func Edited(u users.User) map[string]any {
	return map[string]any{"edit": map[string]any{key(u): nil}}
}

// Shown returns the signals to patch before the section is replaced with
// one that shows p: p's query, with q only when withQ is set, since
// otherwise the input already holds q as typed, and the selection removed
// whole, so that the keys of boxes ticked after the request left, which the
// server cannot name, go too. The new boxes then bind afresh, unticked.
// When editing is set, the edit signals are removed too, since the section
// shows no edit row.
func Shown(p users.Page, withQ, editing bool) map[string]any {
	out := map[string]any{"role": p.Query.Role, "sort": p.Query.Sort, "desc": p.Query.Desc, "page": p.Page, "selected": nil}
	if withQ {
		out["q"] = p.Query.Q
	}
	if editing {
		out["edit"] = nil
	}
	return out
}

// pageSignals returns the page's signals at p as JSON: p's query and an
// empty selection.
func pageSignals(p users.Page) string {
	q := p.Query
	b, _ := json.Marshal(Signals{Q: q.Q, Role: q.Role, Sort: q.Sort, Desc: q.Desc, Page: p.Page, Selected: map[string]bool{}})
	return string(b)
}
