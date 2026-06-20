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
}

// ErrUserExists is returned by CreateUser when the username is taken.
var ErrUserExists = errors.New("username already exists")

// ErrUserNotFound is returned by GetUser when no such user exists.
var ErrUserNotFound = errors.New("user not found")

// CreateUser inserts a new user row. passwordHash should already be
// hashed (see the auth package - this function does no hashing itself,
// keeping store unaware of *how* passwords are hashed).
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
	row := db.QueryRow(
		`SELECT id, username, password_hash FROM users WHERE username = ?`,
		username,
	)
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	return u, nil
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
