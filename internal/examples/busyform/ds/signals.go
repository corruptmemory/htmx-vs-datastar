package ds

import "github.com/corruptmemory/htmx-vs-datastar/internal/domain/customers"

// Signals are the form's signals, one bound to each field. Their zero value
// empties the fields.
type Signals struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Plan  string `json:"plan"`
	Seats string `json:"seats"`
}

// Draft returns the customer the signals hold, as typed.
func (s Signals) Draft() customers.Draft {
	return customers.Draft{Name: s.Name, Email: s.Email, Plan: s.Plan, Seats: s.Seats}
}
