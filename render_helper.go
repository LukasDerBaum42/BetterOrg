package main

import (
	"net/http"

	"github.com/a-h/templ"

	"BetterOrg/auth"
	"BetterOrg/templates"
)

// render wraps child in BaseLayout (filling in the current user from the
// request automatically) and writes it to w. Every route handler should
// go through this instead of calling templates.BaseLayout directly, so
// "how a page is wrapped" stays in exactly one place.
func render(w http.ResponseWriter, r *http.Request, title string, child templ.Component) {
	currentUser := auth.CurrentUser(r)
	templates.BaseLayout(title, nil, currentUser, child).Render(r.Context(), w)
}
