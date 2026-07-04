package store

// NextCounter atomically increments the named counter in rid_counters
// and returns the new value. Used to assign global thread RIDs.
func (db *DB) NextCounter(name string) (int, error) {
	// Upsert: if the row doesn't exist yet, create it at 1;
	// if it does, increment it.
	_, err := db.Exec(`
		INSERT INTO rid_counters (name, value) VALUES (?, 1)
		ON CONFLICT(name) DO UPDATE SET value = value + 1`,
		name,
	)
	if err != nil {
		return 0, err
	}

	var val int
	err = db.QueryRow(`SELECT value FROM rid_counters WHERE name = ?`, name).Scan(&val)
	return val, err
}

// IndexRID records a mapping from a human-readable RID key (e.g. "t1",
// "t1-m2") to the filesystem IDs that locate the actual content.
func (db *DB) IndexRID(ridKey, postID, msgID, commentID, kind string) error {
	_, err := db.Exec(`
		INSERT OR REPLACE INTO rid_index (rid_key, post_id, msg_id, comment_id, kind)
		VALUES (?, ?, ?, ?, ?)`,
		ridKey, postID, msgID, commentID, kind,
	)
	return err
}

// RIDEntry is one row from the rid_index table.
type RIDEntry struct {
	RIDKey    string
	PostID    string
	MsgID     string
	CommentID string
	Kind      string
}

// LookupRID finds the filesystem IDs for a given RID key.
func (db *DB) LookupRID(ridKey string) (RIDEntry, bool, error) {
	var e RIDEntry
	err := db.QueryRow(`
		SELECT rid_key, post_id, msg_id, comment_id, kind
		FROM rid_index WHERE rid_key = ?`, ridKey,
	).Scan(&e.RIDKey, &e.PostID, &e.MsgID, &e.CommentID, &e.Kind)
	if err != nil {
		return RIDEntry{}, false, nil // not found or error → treat as missing
	}
	return e, true, nil
}
