// Package handlers holds the app's HTTP handlers.
package handlers

import (
	"net/http"

	"github.com/corruptmemory/htmx-vs-datastar/internal/web/pages"

	"github.com/a-h/templ"
)

// Home returns the handler for the home page.
func Home() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		component := pages.HomePage()
		templ.Handler(component).ServeHTTP(w, r)
	}
}
