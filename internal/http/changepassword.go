package http

import (
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
)

const changePasswordWellKnownPath = "/.well-known/change-password"

func registerChangePasswordRedirect(r chi.Router, baseURL string) {
	handler := changePasswordRedirect(settingsPath(baseURL))
	r.Get(changePasswordWellKnownPath, handler)
	r.Head(changePasswordWellKnownPath, handler)
}

func changePasswordRedirect(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusFound)
	}
}

func settingsPath(baseURL string) string {
	base := path.Clean("/" + baseURL)
	if strings.Contains(base, `\`) {
		base = "/"
	}
	return path.Join(base, "settings")
}
