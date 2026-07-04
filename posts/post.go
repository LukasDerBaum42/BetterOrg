package posts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Post is the metadata for one post, stored as posts/<id>/meta.json.
// The actual conversation content lives in separate files (see
// PostDir/ThreadPath/CommentPath below) - Post itself only holds fields
// you'd want to show in a listing or check permissions against.
//
// HOW TO EXTEND THIS LATER: add a field + JSON tag here. Existing
// meta.json files missing the new field decode it as the zero value, so
// this is backward compatible.
type Post struct {
	ID          string   `json:"id"`
	RID         int      `json:"rid,omitempty"` // relative ID (t1, t2, ...), 0 means not assigned
	Title       string   `json:"title"`
	Author      string   `json:"author"`       // username
	Assigned    []string `json:"assigned"`     // usernames who may post/edit alongside Author
	Tags        []string `json:"tags"`         // free-form labels, e.g. "bug", "idea"
	Date        string   `json:"date"`         // creation date, YYYY-MM-DD
	ExternalRef string   `json:"external_ref"` // optional: another post/comment ID this links to
}

// CanEdit reports whether username may post top-level messages in this
// post's main thread or change its metadata. Per the app's rules: only
// the author and people on the Assigned list.
func (p Post) CanEdit(username string) bool {
	if username == "" {
		return false
	}
	if username == p.Author {
		return true
	}
	for _, a := range p.Assigned {
		if a == username {
			return true
		}
	}
	return false
}

const postsRoot = "data/posts"

// PostDir returns the folder for a given post ID.
func PostDir(id string) string {
	return filepath.Join(postsRoot, id)
}

func metaPath(id string) string    { return filepath.Join(PostDir(id), "meta.json") }
func ThreadPath(id string) string  { return filepath.Join(PostDir(id), "thread.md") }
func commentsDir(id string) string { return filepath.Join(PostDir(id), "comments") }
func imagesDir(id string) string   { return filepath.Join(PostDir(id), "images") }

// CommentPath returns the file path for a single comment-thread within a
// post. Each comment is its own thread file, in the same +++json+++
// format as thread.md (see message.go) - the first message in the file
// is the comment's "head" (shown inline in the main thread), and any
// further messages are replies (shown when the comment's own page is opened).
func CommentPath(postID, commentID string) string {
	return filepath.Join(commentsDir(postID), commentID+".md")
}

// FirstMessage returns the opening message of a post's main thread, if
// any. Used for previews (e.g. the homepage post card) where loading the
// full thread would be wasteful - this still parses the whole thread.md
// file (LoadThread has no way to stop early), but at least the caller
// only has to deal with one Message instead of slicing the result
// themselves everywhere a preview is needed.
//
// ok=false means the thread has no messages yet (a post can exist with
// an empty thread.md if it was created with a blank "First message"
// field) - callers should treat that as "no preview to show," not as an
// error.
func FirstMessage(postID string) (msg Message, ok bool, err error) {
	msgs, err := LoadThread(ThreadPath(postID))
	if err != nil {
		return Message{}, false, err
	}
	if len(msgs) == 0 {
		return Message{}, false, nil
	}
	return msgs[0], true, nil
}

// NewPostID returns a new timestamp-based post ID.
func NewPostID() string {
	return time.Now().Format("20060102150405")
}

// CreatePost makes a new post folder (meta.json + empty thread.md +
// comments/ + images/) and returns the resulting Post. If idx is
// non-nil, a relative ID (RID) is assigned and indexed in the DB.
func CreatePost(title, author string, assigned []string, tags []string, idx RIDIndexer) (Post, error) {
	p := Post{
		ID:       NewPostID(),
		Title:    title,
		Author:   author,
		Assigned: assigned,
		Tags:     normalizeTags(tags),
		Date:     time.Now().Format("2006-01-02"),
	}

	if idx != nil {
		rid, err := AssignThreadRID(idx, p.ID)
		if err != nil {
			return Post{}, err
		}
		p.RID = rid
	}

	if err := os.MkdirAll(commentsDir(p.ID), 0755); err != nil {
		return Post{}, err
	}
	if err := os.MkdirAll(imagesDir(p.ID), 0755); err != nil {
		return Post{}, err
	}

	if err := SaveMeta(p); err != nil {
		return Post{}, err
	}

	// touch an empty thread.md so ListPosts/LoadPost can rely on it existing
	if f, err := os.OpenFile(ThreadPath(p.ID), os.O_CREATE|os.O_RDONLY, 0644); err != nil {
		return Post{}, err
	} else {
		f.Close()
	}

	return p, nil
}

// SaveMeta writes (or overwrites) meta.json for p. Call this after
// changing any Post field (title, assigned list, etc).
func SaveMeta(p Post) error {
	if err := os.MkdirAll(PostDir(p.ID), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(metaPath(p.ID), data, 0644)
}

// LoadPost reads meta.json for the given post ID.
func LoadPost(id string) (Post, error) {
	data, err := os.ReadFile(metaPath(id))
	if err != nil {
		return Post{}, err
	}

	var p Post
	if err := json.Unmarshal(data, &p); err != nil {
		return Post{}, err
	}
	return p, nil
}

// ListPosts returns every post under data/posts, newest first (post IDs
// are timestamp strings, so a reverse lexicographic sort is a reverse
// chronological sort).
func ListPosts() ([]Post, error) {
	entries, err := os.ReadDir(postsRoot)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var out []Post
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p, err := LoadPost(e.Name())
		if err != nil {
			continue // skip folders that aren't valid posts (missing/corrupt meta.json)
		}
		out = append(out, p)
	}

	// newest first
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}

	return out, nil
}

// AddAssigned adds username to a post's Assigned list (if not already
// present) and saves meta.json. Per the app's rules, any existing
// assigned user (or the author) may delegate by adding others.
//
// This reloads meta.json from disk itself, inside a per-post lock,
// rather than trusting any Post value the caller already has - if it
// just mutated and saved an in-memory struct the caller passed in, two
// concurrent calls could each start from the same stale Assigned list
// and one would silently overwrite the other's change. See
// posts/lock.go for why the lock alone wouldn't be enough without this.
func AddAssigned(postID, username string) (Post, error) {
	var updated Post

	err := withPostLock(postID, func() error {
		p, err := LoadPost(postID)
		if err != nil {
			return err
		}

		already := false
		for _, a := range p.Assigned {
			if a == username {
				already = true
				break
			}
		}
		if !already {
			p.Assigned = append(p.Assigned, username)
		}

		if err := SaveMeta(p); err != nil {
			return err
		}

		updated = p
		return nil
	})

	return updated, err
}

// Validate checks the minimum fields a post needs to be considered
// well-formed. Mirrors the old validateFrontMatter check.
func (p Post) Validate() error {
	if p.Title == "" {
		return fmt.Errorf("title is required")
	}
	if p.Author == "" {
		return fmt.Errorf("author is required")
	}
	return nil
}
