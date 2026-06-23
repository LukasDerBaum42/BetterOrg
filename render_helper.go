package main

import (
	"net/http"

	"github.com/a-h/templ"

	"BetterOrg/auth"
	"BetterOrg/templates"
)

// render wraps child in BaseLayout (filling in the current user and
// theme from the request automatically) and writes it to w. Every route
// handler should go through this instead of calling
// templates.BaseLayout directly, so "how a page is wrapped" stays in
// exactly one place.
func render(w http.ResponseWriter, r *http.Request, title string, child templ.Component) {
	currentUser := auth.CurrentUser(r)
	templates.BaseLayout(title, nil, currentUser, currentTheme(r), child).Render(r.Context(), w)
}

var ValidThemes = []string{"light", "dark"}

// currentTheme reads the "theme" cookie, defaulting to "light" if unset.
// This is a starting point only - swap the storage mechanism (cookie,
// query param, per-user DB column, etc.) or the default here; nothing
// else needs to change since this is the only place that decides it.
func currentTheme(r *http.Request) string {
	if c, err := r.Cookie("theme"); err == nil && c.Value != "" {
		return c.Value
	}
	return "dark"
}