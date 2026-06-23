package store

import (
	"database/sql"
	"errors"
)

// User mirrors one row of the users table.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	TrustedHTML  bool // may write raw HTML in top-level messages; see auth/grant.go
}

// ErrUserExists is returned by CreateUser when the username is taken.
var ErrUserExists = errors.New("username already exists")

// ErrUserNotFound is returned by GetUser when no such user exists.
var ErrUserNotFound = errors.New("user not found")

// CreateUser inserts a new user row. passwordHash should already be
// hashed (see the auth package - this function does no hashing itself,
// keeping store unaware of *how* passwords are hashed). New users always
// start with TrustedHTML=false; see SetTrustedHTML to grant it.
func (db *DB) CreateUser(username, passwordHash string) (User, error) {
	res, err := db.Exec(
		`INSERT INTO users (username, password_hash) VALUES (?, ?)`,
		username, passwordHash,
	)
	if err != nil {
		// sqlite's UNIQUE constraint error is the only realistic failure here
		return User{}, ErrUserExists
	}

	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}

	return User{ID: id, Username: username, PasswordHash: passwordHash}, nil
}

// GetUser looks up a user by username.
func (db *DB) GetUser(username string) (User, error) {
	var u User
	var trustedHTML int
	row := db.QueryRow(
		`SELECT id, username, password_hash, trusted_html FROM users WHERE username = ?`,
		username,
	)
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &trustedHTML)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.TrustedHTML = trustedHTML != 0
	return u, nil
}

// IsTrustedHTML is a small convenience wrapper for the common case of
// "just tell me if this username may write raw HTML," without needing
// the rest of the User struct. Defaults to false (untrusted) if the
// username doesn't exist or the lookup fails - a missing/broken lookup
// should never accidentally grant elevated trust.
func (db *DB) IsTrustedHTML(username string) bool {
	u, err := db.GetUser(username)
	if err != nil {
		return false
	}
	return u.TrustedHTML
}

// SetTrustedHTML grants or revokes permission to write raw HTML in
// top-level messages. Only called from the CLI (see
// cmd/grant-html/main.go) - deliberately not exposed anywhere in the web
// UI, so granting this permission always requires direct access to the
// server.
func (db *DB) SetTrustedHTML(username string, trusted bool) error {
	val := 0
	if trusted {
		val = 1
	}

	res, err := db.Exec(`UPDATE users SET trusted_html = ? WHERE username = ?`, val, username)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// ListUsernames returns every registered username, used for populating
// the "assign to" picker when creating/editing a post.
func (db *DB) ListUsernames() ([]string, error) {
	rows, err := db.Query(`SELECT username FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}