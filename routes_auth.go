package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"BetterOrg/auth"
	"BetterOrg/store"
	"BetterOrg/templates"
)

// registerAuthRoutes wires up /login, /register, /logout. Kept in its
// own file so auth-related routing can be found/edited without wading
// through post routes.
func registerAuthRoutes(r chi.Router, authSvc *auth.Service) {
	r.Get("/login", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "Log in", templates.LoginPage(""))
	})

	r.Post("/login", func(w http.ResponseWriter, r *http.Request) {
		username := r.FormValue("username")
		password := r.FormValue("password")

		if err := authSvc.Login(w, username, password); err != nil {
			render(w, r, "Log in", templates.LoginPage("Invalid username or password."))
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	r.Get("/register", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, "Register", templates.RegisterPage(""))
	})

	r.Post("/register", func(w http.ResponseWriter, r *http.Request) {
		username := r.FormValue("username")
		password := r.FormValue("password")

		if username == "" || password == "" {
			render(w, r, "Register", templates.RegisterPage("Username and password are required."))
			return
		}

		if err := authSvc.Register(username, password); err != nil {
			msg := "Could not create account."
			if err == store.ErrUserExists {
				msg = "That username is already taken."
			}
			render(w, r, "Register", templates.RegisterPage(msg))
			return
		}

		// log them in immediately after registering
		if err := authSvc.Login(w, username, password); err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	r.Get("/logout", func(w http.ResponseWriter, r *http.Request) {
		authSvc.Logout(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}
