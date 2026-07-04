package posts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Message is one entry in a thread file (thread.md or comments/<id>.md).
// A thread file is just a sequence of these, each stored as:
//
//	+++
//	{"id":"...","author":"...","date":"..."}
//	+++
//	markdown body text
//
// repeated one after another in the same file.
//
// HOW TO EXTEND THIS LATER: add a field here and to the JSON struct tag;
// old messages without that field will just decode it as the zero value,
// so this is backward compatible with existing thread files.
type Message struct {
	ID     string `json:"id"`
	RID    int    `json:"rid,omitempty"`   // relative ID (m1, m2, ...), 0 means not assigned
	CRID   int    `json:"crid,omitempty"`  // comment RID per-thread (c1, c2, ...), only on comment heads
	MCRID  int    `json:"mcrid,omitempty"` // comment RID per-message (c1 under m2, ...), only on comment heads
	Author string `json:"author"`
	Date   string `json:"date"` // RFC3339
	Body   string `json:"-"`    // markdown content, stored separately from the JSON header
}

// messageDelim must appear on its own line to count as a separator -
// this is "\n+++\n" rather than a bare "+++", so a message body that
// happens to mention "+++" inline (e.g. quoting TOML syntax) won't be
// misread as a new message boundary. It can still collide if someone's
// body has "+++" alone on its own line, but that's rare enough in
// practice not to be worth a heavier format for this app's purposes.
const messageDelim = "\n+++\n"

// NewMessageID returns a new timestamp-based ID, matching the scheme
// already used for post IDs. Includes nanoseconds so two messages saved
// within the same second still get distinct IDs.
func NewMessageID() string {
	return time.Now().Format("20060102150405.000000000")
}

// ParseThread reads every message block out of raw thread-file content.
// Malformed blocks are skipped rather than aborting the whole parse, so a
// single corrupted entry can't take down the rest of the thread.
func ParseThread(raw []byte) []Message {
	var messages []Message

	// Normalize so the file always starts with the delimiter, then split.
	text := "\n" + strings.TrimSpace(string(raw)) + "\n"
	parts := strings.Split(text, messageDelim)

	// parts[0] is anything before the first delimiter (should be empty).
	// Then header/body pairs follow at indices (1,2), (3,4), (5,6), ...
	for i := 1; i+1 < len(parts); i += 2 {
		headerRaw := strings.TrimSpace(parts[i])
		body := strings.TrimSpace(parts[i+1])

		var msg Message
		if err := json.Unmarshal([]byte(headerRaw), &msg); err != nil {
			continue // skip malformed block
		}
		msg.Body = body
		messages = append(messages, msg)
	}

	return messages
}

// formatMessage renders a single message back into its +++json+++ block
// form, suitable for appending to a thread file. Each call produces a
// self-contained "\n+++\n{json}\n+++\nbody\n" block; AppendMessage just
// concatenates these one after another.
func formatMessage(m Message) (string, error) {
	header := struct {
		ID     string `json:"id"`
		RID    int    `json:"rid,omitempty"`
		CRID   int    `json:"crid,omitempty"`
		MCRID  int    `json:"mcrid,omitempty"`
		Author string `json:"author"`
		Date   string `json:"date"`
	}{m.ID, m.RID, m.CRID, m.MCRID, m.Author, m.Date}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	// messageDelim already carries its own leading/trailing newline, so
	// this produces: \n+++\n{json}\n+++\nbody\n
	fmt.Fprintf(&buf, "%s%s%s%s\n", messageDelim, headerJSON, messageDelim, m.Body)
	return buf.String(), nil
}

// AppendMessage writes a new message to the end of the thread file at
// path, creating the file if it doesn't exist yet, and returns the
// message as actually written (with ID/Date filled in if they were
// blank on the way in). This is the only function that writes to thread
// files - both thread.md and every comments/<id>.md file go through
// this same code path.
func AppendMessage(path string, m Message) (Message, error) {
	if m.ID == "" {
		m.ID = NewMessageID()
	}
	if m.Date == "" {
		m.Date = time.Now().UTC().Format(time.RFC3339)
	}

	block, err := formatMessage(m)
	if err != nil {
		return Message{}, err
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return Message{}, err
	}
	defer f.Close()

	if _, err := f.WriteString(block); err != nil {
		return Message{}, err
	}

	return m, nil
}

// LoadThread reads and parses every message in the thread file at path.
// A missing file is treated as an empty thread, not an error, since a
// post or comment-thread with zero messages yet is a normal state.
func LoadThread(path string) ([]Message, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseThread(raw), nil
}
