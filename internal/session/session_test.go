package session

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve runs the middleware around a handler that records the session ID,
// optionally sending cookie as the lab session cookie.
func serve(t *testing.T, cookie *http.Cookie) (*httptest.ResponseRecorder, ID) {
	t.Helper()
	var got ID
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = From(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "https://lab.test/", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, got
}

func labCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName {
			return c
		}
	}
	return nil
}

func TestMiddlewareIssuesCookie(t *testing.T) {
	rec, got := serve(t, nil)
	c := labCookie(t, rec)
	if c == nil {
		t.Fatal("no Set-Cookie for lab_session")
	}
	if !Valid(c.Value) {
		t.Errorf("cookie value %q is not valid", c.Value)
	}
	if string(got) != c.Value {
		t.Errorf("From(ctx) = %q, want cookie value %q", got, c.Value)
	}
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("flags wrong: %+v", c)
	}
	if c.MaxAge != 0 || !c.Expires.IsZero() {
		t.Errorf("cookie must have no expiry: %+v", c)
	}
}

func TestMiddlewareKeepsWellFormedUnknown(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	rec, got := serve(t, &http.Cookie{Name: CookieName, Value: id})
	if c := labCookie(t, rec); c != nil {
		t.Errorf("unexpected Set-Cookie: %+v", c)
	}
	if got != id {
		t.Errorf("From(ctx) = %q, want %q", got, id)
	}
}

func TestMiddlewareReplacesMalformed(t *testing.T) {
	tests := []struct{ name, value string }{
		{"path", "../etc"},
		{"empty", ""},
		{"uppercase", strings.Repeat("A", 32)},
		{"too long", strings.Repeat("a", 33)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, got := serve(t, &http.Cookie{Name: CookieName, Value: tt.value})
			c := labCookie(t, rec)
			if c == nil {
				t.Fatal("no replacement cookie issued")
			}
			if !Valid(c.Value) || string(got) != c.Value || c.Value == tt.value {
				t.Errorf("got ID %q, cookie %q, old %q", got, c.Value, tt.value)
			}
		})
	}
}

func TestFromAbsent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := From(req.Context()); got != "" {
		t.Errorf("From = %q, want empty", got)
	}
	if got := From(With(req.Context(), "x")); got != "x" {
		t.Errorf("From after With = %q", got)
	}
}

func TestValid(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"0123456789abcdef0123456789abcdef", true},
		{strings.Repeat("f", 32), true},
		{"", false},
		{strings.Repeat("a", 31), false},
		{strings.Repeat("a", 33), false},
		{strings.Repeat("A", 32), false},
		{strings.Repeat("g", 32), false},
		{"../etc", false},
	}
	for _, tt := range tests {
		if got := Valid(tt.in); got != tt.want {
			t.Errorf("Valid(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
