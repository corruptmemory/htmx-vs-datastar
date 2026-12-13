// Package session identifies each browser by an opaque lab session ID kept
// in a cookie. The server holds no session table: any well-formed ID is
// accepted.
package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
)

// CookieName is the name of the session cookie.
const CookieName = "lab_session"

// idBytes is the number of random bytes behind an ID.
const idBytes = 16

// ID is a lab session identifier: 32 lowercase hexadecimal characters.
type ID string

type ctxKey struct{}

// With returns a copy of ctx that carries id.
func With(ctx context.Context, id ID) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// From returns the session ID carried by ctx, or "" when there is none.
func From(ctx context.Context) ID {
	id, _ := ctx.Value(ctxKey{}).(ID)
	return id
}

// Valid reports whether s is exactly 32 lowercase hexadecimal characters.
func Valid(s string) bool {
	if len(s) != 2*idBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Middleware makes the request's session ID available through From. A
// well-formed cookie is kept as is; a missing or malformed one is replaced
// by a fresh random ID sent in a Secure, HttpOnly, SameSite=Lax session
// cookie. If the system cannot supply randomness it responds with 500.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(CookieName); err == nil && Valid(c.Value) {
			next.ServeHTTP(w, r.WithContext(With(r.Context(), ID(c.Value))))
			return
		}
		var b [idBytes]byte
		if _, err := rand.Read(b[:]); err != nil {
			http.Error(w, "cannot create session", http.StatusInternalServerError)
			return
		}
		id := ID(hex.EncodeToString(b[:]))
		http.SetCookie(w, &http.Cookie{
			Name:     CookieName,
			Value:    string(id),
			Path:     "/",
			Secure:   true,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		next.ServeHTTP(w, r.WithContext(With(r.Context(), id)))
	})
}
