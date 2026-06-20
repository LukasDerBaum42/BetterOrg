package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrSessionNotFound is returned by GetSession when the token doesn't
// exist or has expired.
var ErrSessionNotFound = errors.New("session not found or expired")

// CreateSession inserts a new session row, valid until expiresAt.
func (db *DB) CreateSession(token, username string, expiresAt time.Time) error {
	_, err := db.Exec(
		`INSERT INTO sessions (token, username, expires_at) VALUES (?, ?, ?)`,
		token, username, expiresAt.UTC().Format(time.RFC3339),
	)
	return err
}

// GetSession looks up the username for a still-valid session token.
// Expired sessions are treated the same as missing ones.
func (db *DB) GetSession(token string) (username string, err error) {
	var expiresAtRaw string
	row := db.QueryRow(
		`SELECT username, expires_at FROM sessions WHERE token = ?`,
		token,
	)
	if err := row.Scan(&username, &expiresAtRaw); errors.Is(err, sql.ErrNoRows) {
		return "", ErrSessionNotFound
	} else if err != nil {
		return "", err
	}

	expiresAt, err := time.Parse(time.RFC3339, expiresAtRaw)
	if err != nil {
		return "", err
	}
	if time.Now().UTC().After(expiresAt) {
		return "", ErrSessionNotFound
	}

	return username, nil
}

// DeleteSession removes a session token, used on logout.
func (db *DB) DeleteSession(token string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}
