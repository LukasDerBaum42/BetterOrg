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

// NewPostID returns a new timestamp-based post ID.
func NewPostID() string {
	return time.Now().Format("20060102150405")
}

// CreatePost makes a new post folder (meta.json + empty thread.md +
// comments/ + images/) and returns the resulting Post.
func CreatePost(title, author string, assigned []string, tags []string) (Post, error) {
	p := Post{
		ID:       NewPostID(),
		Title:    title,
		Author:   author,
		Assigned: assigned,
		Tags:     normalizeTags(tags),
		Date:     time.Now().Format("2006-01-02"),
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
func (p *Post) AddAssigned(username string) error {
	for _, a := range p.Assigned {
		if a == username {
			return nil // already assigned
		}
	}
	p.Assigned = append(p.Assigned, username)
	return SaveMeta(*p)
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