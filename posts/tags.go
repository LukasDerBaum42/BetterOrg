package posts

import (
	"sort"
	"strings"
)

// normalizeTags cleans up a raw list of tag strings: trims whitespace,
// lowercases (so "Bug" and "bug" are the same tag), drops empties, and
// removes duplicates. Called any time tags are set on a post, so
// meta.json always holds a clean list - filtering/listing code never
// has to re-clean tags itself.
//
// HOW TO EXTEND THIS LATER: if you want case-sensitive or
// space-preserving tags, this is the only function to change.
func normalizeTags(raw []string) []string {
	seen := make(map[string]bool)
	var out []string

	for _, t := range raw {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}

	sort.Strings(out)
	return out
}

// SplitTagInput parses a comma-separated tag string from a form field
// (the free-text "add new tag" box) into a normalized slice. Combine its
// result with any checkbox-selected tags before calling SetTags/CreatePost,
// e.g.:
//
//	tags := append(r.Form["tags"], posts.SplitTagInput(r.FormValue("new_tags"))...)
func SplitTagInput(raw string) []string {
	return normalizeTags(strings.Split(raw, ","))
}

// SetTags replaces a post's tags and saves meta.json.
//
// Like AddAssigned, this reloads meta.json from disk itself, inside a
// per-post lock, rather than trusting any Post value the caller already
// has - see posts/lock.go for why that's the part that actually closes
// the race, not just serializing the writes.
func SetTags(postID string, tags []string) (Post, error) {
	var updated Post

	err := withPostLock(postID, func() error {
		p, err := LoadPost(postID)
		if err != nil {
			return err
		}

		p.Tags = normalizeTags(tags)

		if err := SaveMeta(p); err != nil {
			return err
		}

		updated = p
		return nil
	})

	return updated, err
}

// HasTag reports whether the post has the given tag (case-insensitive,
// matching normalizeTags' lowercasing).
func (p Post) HasTag(tag string) bool {
	tag = strings.ToLower(strings.TrimSpace(tag))
	for _, t := range p.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// ListTags returns every distinct tag in use across all posts, sorted
// alphabetically. Used to populate the tag dropdown/filter UI.
func ListTags() ([]string, error) {
	all, err := ListPosts()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var tags []string
	for _, p := range all {
		for _, t := range p.Tags {
			if !seen[t] {
				seen[t] = true
				tags = append(tags, t)
			}
		}
	}

	sort.Strings(tags)
	return tags, nil
}

// Filter narrows a post list down to those matching ALL of the given
// tags (AND, not OR - a post must have every selected tag) and, if
// assignee is non-empty, to posts where assignee is the author or in
// Assigned. Pass nil/empty to skip either filter.
//
// HOW TO EXTEND THIS LATER: if you want OR-matching on tags, or a
// separate "match any" mode, add a parameter here rather than changing
// the signature of ListPosts itself - keep "fetch everything" and
// "narrow it down" as two separate steps.
func Filter(all []Post, tags []string, assignee string) []Post {
	if len(tags) == 0 && assignee == "" {
		return all
	}

	var out []Post
	for _, p := range all {
		if !hasAllTags(p, tags) {
			continue
		}
		if assignee != "" && !matchesAssignee(p, assignee) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func hasAllTags(p Post, tags []string) bool {
	for _, t := range tags {
		if !p.HasTag(t) {
			return false
		}
	}
	return true
}

func matchesAssignee(p Post, username string) bool {
	if p.Author == username {
		return true
	}
	for _, a := range p.Assigned {
		if a == username {
			return true
		}
	}
	return false
}