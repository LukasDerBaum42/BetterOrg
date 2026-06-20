// Package auth handles login: password hashing, session cookies, and a
// middleware that figures out which user (if any) is making a request.
//
// HOW TO EXTEND THIS LATER:
//   - To change password hashing, only Hash/Verify in this file need to
//     change - nothing outside auth knows or cares how passwords are hashed.
//   - To change cookie name/duration, edit the constants below.
//   - To add things like "remember me," extend Login's expiresAt logic.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"BetterOrg/store"

	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName    = "session"
	sessionLength = 30 * 24 * time.Hour // 30 days
)

// Service bundles the db handle so handlers don't need to import store
// directly just to log in/out.
type Service struct {
	DB *store.DB
}

func New(db *store.DB) *Service {
	return &Service{DB: db}
}

// HashPassword hashes a plaintext password for storage.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// verifyPassword checks a plaintext password against a stored hash.
func verifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// newToken generates a random session token.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Register creates a new user account.
func (s *Service) Register(username, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.DB.CreateUser(username, hash)
	return err
}

// Login verifies credentials and, if valid, sets a session cookie on w.
func (s *Service) Login(w http.ResponseWriter, username, password string) error {
	u, err := s.DB.GetUser(username)
	if err != nil {
		return err // store.ErrUserNotFound, etc.
	}

	if !verifyPassword(u.PasswordHash, password) {
		return store.ErrUserNotFound // deliberately vague: don't reveal whether the username exists
	}

	token, err := newToken()
	if err != nil {
		return err
	}

	expiresAt := time.Now().Add(sessionLength)
	if err := s.DB.CreateSession(token, username, expiresAt); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}

// Logout clears the session cookie and deletes the session server-side.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.DB.DeleteSession(c.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// userContextKey is the context key CurrentUser is stored under.
type userContextKey struct{}

// Middleware attaches the logged-in username (if any) to the request
// context. Always calls next - it does NOT block unauthenticated
// requests itself; handlers that require login should check
// CurrentUser(r) == "" themselves (see RequireLogin below for a
// convenience wrapper).
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username := ""

		if c, err := r.Cookie(cookieName); err == nil {
			if u, err := s.DB.GetSession(c.Value); err == nil {
				username = u
			}
		}

		ctx := context.WithValue(r.Context(), userContextKey{}, username)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CurrentUser returns the logged-in username for this request, or "" if
// not logged in.
func CurrentUser(r *http.Request) string {
	u, _ := r.Context().Value(userContextKey{}).(string)
	return u
}

// RequireLogin wraps a handler so that unauthenticated requests get
// redirected to /login instead of reaching the handler at all.
func (s *Service) RequireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if CurrentUser(r) == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}
