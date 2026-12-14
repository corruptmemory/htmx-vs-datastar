// Package users is the server state behind the admin table: a seeded list of
// made-up users that each session may filter, sort, edit, delete and
// activate or deactivate. All data is synthetic and generated from a seed.
package users

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultCount is the number of users each session starts with.
	DefaultCount = 500
	// PageSize is the number of users on a page of the table.
	PageSize = 20
	// MaxQuery is the number of runes kept of a filter text.
	MaxQuery = 100
	// maxName is the longest name Update accepts, in runes.
	maxName = 60
)

// Role is what a user may do.
type Role string

// The roles.
const (
	RoleAdmin  Role = "admin"
	RoleEditor Role = "editor"
	RoleViewer Role = "viewer"
)

// Roles lists every role.
var Roles = []Role{RoleAdmin, RoleEditor, RoleViewer}

// User is one row of the table.
type User struct {
	ID      int       `json:"id"`
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	Role    Role      `json:"role"`
	Active  bool      `json:"active"`
	Created time.Time `json:"created"`
}

// Field is a sort column.
type Field string

// The sort columns.
const (
	SortName    Field = "name"
	SortEmail   Field = "email"
	SortRole    Field = "role"
	SortCreated Field = "created"
)

// Query is a table view: Q matches a case-insensitive substring of name or
// email; Role "" is any; Page counts from 1.
type Query struct {
	Q    string
	Role Role
	Sort Field
	Desc bool
	Page int
}

// ParseQuery reads a Query from the URL parameters q, role, sort, desc ("1"
// or "true") and page. It never fails: anything unusable takes its default,
// and the result is normalized. A page beyond the last is kept, for
// [Store.List] to clamp.
func ParseQuery(v url.Values) Query {
	q := Query{
		Q:    v.Get("q"),
		Role: Role(v.Get("role")),
		Sort: Field(v.Get("sort")),
	}
	switch v.Get("desc") {
	case "1", "true":
		q.Desc = true
	}
	q.Page, _ = strconv.Atoi(v.Get("page"))
	return q.Normalize()
}

// Normalize returns q with Q trimmed, cut to [MaxQuery] runes and trimmed
// again, an unknown Role replaced by "", an unknown Sort replaced by
// [SortName] and a Page below 1 replaced by 1. Normalizing a normalized
// Query changes nothing.
func (q Query) Normalize() Query {
	q.Q = strings.TrimSpace(q.Q)
	if utf8.RuneCountInString(q.Q) > MaxQuery {
		q.Q = strings.TrimSpace(string([]rune(q.Q)[:MaxQuery]))
	}
	switch q.Role {
	case RoleAdmin, RoleEditor, RoleViewer:
	default:
		q.Role = ""
	}
	switch q.Sort {
	case SortName, SortEmail, SortRole, SortCreated:
	default:
		q.Sort = SortName
	}
	if q.Page < 1 {
		q.Page = 1
	}
	return q
}

// Values encodes the normalized q as URL parameters, leaving out what equals
// the default, so that ParseQuery(q.Values()) equals q.Normalize().
func (q Query) Values() url.Values {
	q = q.Normalize()
	v := url.Values{}
	if q.Q != "" {
		v.Set("q", q.Q)
	}
	if q.Role != "" {
		v.Set("role", string(q.Role))
	}
	if q.Sort != SortName {
		v.Set("sort", string(q.Sort))
	}
	if q.Desc {
		v.Set("desc", "1")
	}
	if q.Page != 1 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	return v
}

// Page is one page of a query's result. Page is clamped to 1..Pages, and
// Pages is at least 1. Query is the normalized query with its clamped Page.
type Page struct {
	Users []User
	Total int
	Page  int
	Pages int
	Query Query
}

// Edit is a change to a user, as typed.
type Edit struct {
	Name, Email, Role string
}

// FieldError is a message about one field of an [Edit].
type FieldError struct {
	Field, Message string
}

// ValidationError lists what is wrong with an [Edit], in field order: name,
// email, role.
type ValidationError struct {
	Errors []FieldError
}

// Error joins the messages.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Errors))
	for i, fe := range e.Errors {
		parts[i] = fe.Field + ": " + fe.Message
	}
	return strings.Join(parts, "; ")
}

// For returns the message for field, or "" when the field has no error.
func (e *ValidationError) For(field string) string {
	for _, fe := range e.Errors {
		if fe.Field == field {
			return fe.Message
		}
	}
	return ""
}

var (
	// ErrNotFound reports a user ID that the session does not have.
	ErrNotFound = errors.New("user not found")
	// ErrClosed reports a call on a closed [Store].
	ErrClosed = errors.New("users store closed")
)

// validEmail reports whether s has one "@" with text on both sides and a
// dot after it, with text around the dot, and no spaces.
func validEmail(s string) bool {
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || strings.ContainsAny(s, " \t") || strings.Contains(domain, "@") {
		return false
	}
	dot := strings.LastIndex(domain, ".")
	return dot > 0 && dot < len(domain)-1
}
