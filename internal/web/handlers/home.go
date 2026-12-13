package handlers

import (
	"net/http"

	"github.com/corruptmemory/htmx-vs-datastar/internal/web/pages"

	"github.com/a-h/templ"
)

func Home() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		component := pages.HomePage()
		templ.Handler(component).ServeHTTP(w, r)
	}
}
