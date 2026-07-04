// Package store handles the SQLite-backed parts of the app: user
// accounts and login sessions. Posts/messages/comments stay file-based
// (see the posts package) - this package only exists for the two things
// that need real persistence guarantees and lookups by username/token.
//
// HOW TO EXTEND THIS LATER: add a new CREATE TABLE statement to schema in
// db.go, then add matching Go functions in users.go or sessions.go (or a
// new file in this package) following the same pattern.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// DB wraps the underlying sql.DB. Kept as a named type (instead of just
// passing around *sql.DB everywhere) so it's easy to add helper methods
// later without touching every call site.
type DB struct {
	*sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	trusted_html  INTEGER NOT NULL DEFAULT 0,
	created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS sessions (
	token      TEXT PRIMARY KEY,
	username   TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rid_counters (
	name  TEXT PRIMARY KEY,
	value INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS rid_index (
	rid_key    TEXT PRIMARY KEY,
	post_id    TEXT NOT NULL,
	msg_id     TEXT,
	comment_id TEXT,
	kind       TEXT NOT NULL
);
`

// Open connects to (creating if necessary) the sqlite database at path
// and ensures the schema exists.
func Open(path string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	if _, err := sqlDB.Exec(schema); err != nil {
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	// CREATE TABLE IF NOT EXISTS only runs once per database, so a
	// database created before trusted_html existed would otherwise be
	// stuck without it forever. ALTER TABLE ADD COLUMN is safe to run on
	// every startup - it errors if the column already exists, which we
	// deliberately ignore (there's no "ADD COLUMN IF NOT EXISTS" in
	// sqlite, so checking-then-erroring is the standard pattern here).
	//
	// HOW TO EXTEND THIS LATER: any future column added to an existing
	// table needs the same treatment - add it to schema above (for brand
	// new databases) AND as an ALTER TABLE here (for existing ones).
	sqlDB.Exec(`ALTER TABLE users ADD COLUMN trusted_html INTEGER NOT NULL DEFAULT 0`)

	return &DB{sqlDB}, nil
}
