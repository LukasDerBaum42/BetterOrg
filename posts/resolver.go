package posts

import (
	"fmt"
	"strconv"
	"strings"
)

// RIDLookup is the read-side interface for the RID index. Satisfied by
// *store.DB, defined here to avoid an import cycle.
type RIDLookup interface {
	LookupRID(ridKey string) (entry struct {
		RIDKey    string
		PostID    string
		MsgID     string
		CommentID string
		Kind      string
	}, ok bool, err error)
}

// ridLookupAdapter wraps the store.DB.LookupRID return type into the
// anonymous struct expected by RIDLookup. This lets us avoid importing
// store while still using its concrete type at runtime.
type ridLookupAdapter struct {
	fn func(string) (postID, msgID, commentID, kind string, ok bool)
}

// RefResolver implements refs.Resolver. It's defined here (in posts, not
// refs) to avoid an import cycle: refs can't depend on posts, so posts
// depends on refs instead and satisfies its interface.
type RefResolver struct {
	// LookupRIDFunc is called to resolve RID keys via the SQLite index.
	// Set by main.go at startup; nil means RID refs won't resolve.
	LookupRIDFunc func(ridKey string) (postID, msgID, commentID, kind string, ok bool)
}

// Resolve implements refs.Resolver for old-style #id references.
func (rr RefResolver) Resolve(id string) (label string, url string, ok bool) {
	allPosts, err := ListPosts()
	if err != nil {
		return "", "", false
	}

	for _, p := range allPosts {
		// 1. post ID match
		if p.ID == id {
			return "#" + truncate(p.Title, 40), "/post/" + p.ID, true
		}

		// 2. top-level message ID match
		msgs, err := LoadThread(ThreadPath(p.ID))
		if err == nil {
			for _, m := range msgs {
				if m.ID == id {
					return fmt.Sprintf("message in %q", truncate(p.Title, 30)),
						"/post/" + p.ID + "#msg-" + m.ID, true
				}
			}
		}

		// 3. comment-thread ID, or a message (head/reply) within one
		comments, err := ListComments(p.ID)
		if err == nil {
			for _, c := range comments {
				if c.ID == id {
					return fmt.Sprintf("comment in %q", truncate(p.Title, 30)),
						"/post/" + p.ID + "/comment/" + c.ID, true
				}

				if c.Head.ID == id {
					return fmt.Sprintf("comment in %q", truncate(p.Title, 30)),
						"/post/" + p.ID + "/comment/" + c.ID + "#msg-" + c.Head.ID, true
				}

				for _, reply := range c.Replies {
					if reply.ID == id {
						return fmt.Sprintf("reply in %q", truncate(p.Title, 30)),
							"/post/" + p.ID + "/comment/" + c.ID + "#msg-" + reply.ID, true
					}
				}
			}
		}
	}

	return "", "", false
}

// ResolveRID implements refs.Resolver for relative ID references like
// "t1-m2", "c1-m3", "m1". contextPostID is the post being rendered in,
// used to resolve relative refs.
func (rr RefResolver) ResolveRID(ridKey string, contextPostID string) (label string, url string, ok bool) {
	// Parse the RID key into segments.
	parts := strings.Split(ridKey, "-")
	if len(parts) == 0 {
		return "", "", false
	}

	first := parts[0]

	switch {
	case strings.HasPrefix(first, "t"):
		// Absolute ref: t1, t1-m2, t1-c2, t1-c2-m1
		return rr.resolveAbsoluteRID(ridKey, parts)

	case strings.HasPrefix(first, "c"):
		// Relative to current post: c1, c1-m3
		if contextPostID == "" {
			return "", "", false
		}
		return rr.resolveRelativeComment(parts, contextPostID)

	case strings.HasPrefix(first, "m"):
		// Relative to current thread: m1
		if contextPostID == "" {
			return "", "", false
		}
		return rr.resolveRelativeMessage(parts, contextPostID)
	}

	return "", "", false
}

// resolveAbsoluteRID handles refs starting with t (thread).
func (rr RefResolver) resolveAbsoluteRID(ridKey string, parts []string) (string, string, bool) {
	// Look up the thread first.
	threadKey := parts[0] // e.g. "t1"
	postID := rr.lookupPostByThreadRID(threadKey)
	if postID == "" {
		return "", "", false
	}

	post, err := LoadPost(postID)
	if err != nil {
		return "", "", false
	}

	if len(parts) == 1 {
		// Just #t1 — link to the post
		return "#" + truncate(post.Title, 40), "/post/" + postID, true
	}

	// Process remaining segments
	return rr.resolveSubParts(parts[1:], postID, post.Title)
}

// resolveRelativeComment handles refs like c1, c1-m3 relative to current post.
func (rr RefResolver) resolveRelativeComment(parts []string, contextPostID string) (string, string, bool) {
	post, err := LoadPost(contextPostID)
	if err != nil {
		return "", "", false
	}
	return rr.resolveSubParts(parts, contextPostID, post.Title)
}

// resolveRelativeMessage handles refs like m1 relative to current thread.
func (rr RefResolver) resolveRelativeMessage(parts []string, contextPostID string) (string, string, bool) {
	post, err := LoadPost(contextPostID)
	if err != nil {
		return "", "", false
	}
	return rr.resolveSubParts(parts, contextPostID, post.Title)
}

// resolveSubParts handles the m/c segments after the post has been identified.
func (rr RefResolver) resolveSubParts(parts []string, postID, postTitle string) (string, string, bool) {
	if len(parts) == 0 {
		return "", "", false
	}

	first := parts[0]

	switch {
	case strings.HasPrefix(first, "m"):
		// Message reference (e.g. m2)
		msgRID, err := strconv.Atoi(first[1:])
		if err != nil {
			return "", "", false
		}

		msgs, err := LoadThread(ThreadPath(postID))
		if err != nil {
			return "", "", false
		}

		for _, m := range msgs {
			if m.RID == msgRID {
				label := fmt.Sprintf("#%s (m%d)", truncate(postTitle, 30), msgRID)
				return label, "/post/" + postID + "#msg-" + m.ID, true
			}
		}
		return "", "", false

	case strings.HasPrefix(first, "c"):
		// Comment reference (e.g. c2, c2-m1)
		cRID, err := strconv.Atoi(first[1:])
		if err != nil {
			return "", "", false
		}

		// Find the comment with this per-thread RID
		allComments, err := ListComments(postID)
		if err != nil {
			return "", "", false
		}

		for _, c := range allComments {
			if c.RID == cRID {
				if len(parts) == 1 {
					// Just the comment
					label := fmt.Sprintf("comment c%d in %q", cRID, truncate(postTitle, 25))
					return label, "/post/" + postID + "/comment/" + c.ID, true
				}

				// c2-m1: message within the comment thread
				if len(parts) == 2 && strings.HasPrefix(parts[1], "m") {
					replyRID, err := strconv.Atoi(parts[1][1:])
					if err != nil {
						return "", "", false
					}

					// Load all messages in the comment thread
					allMsgs, err := LoadThread(CommentPath(postID, c.ID))
					if err != nil {
						return "", "", false
					}

					for _, m := range allMsgs {
						if m.RID == replyRID {
							label := fmt.Sprintf("c%d-m%d in %q", cRID, replyRID, truncate(postTitle, 20))
							return label, "/post/" + postID + "/comment/" + c.ID + "#msg-" + m.ID, true
						}
					}
				}
				return "", "", false
			}
		}
		return "", "", false
	}

	return "", "", false
}

// lookupPostByThreadRID finds the post ID for a given thread RID key (e.g. "t1").
// Uses the DB index if available, falls back to scanning all posts.
func (rr RefResolver) lookupPostByThreadRID(threadKey string) string {
	// Try DB index first
	if rr.LookupRIDFunc != nil {
		postID, _, _, _, ok := rr.LookupRIDFunc(threadKey)
		if ok {
			return postID
		}
	}

	// Fallback: scan all posts for one with the matching RID
	rid, err := strconv.Atoi(threadKey[1:]) // strip "t"
	if err != nil {
		return ""
	}

	allPosts, err := ListPosts()
	if err != nil {
		return ""
	}

	for _, p := range allPosts {
		if p.RID == rid {
			return p.ID
		}
	}
	return ""
}

// ResolveContent returns the body text for an old-style ID reference.
func (rr RefResolver) ResolveContent(id string) (body string, ok bool) {
	allPosts, err := ListPosts()
	if err != nil {
		return "", false
	}

	for _, p := range allPosts {
		// Post ID → return first message body
		if p.ID == id {
			if msg, found, err := FirstMessage(p.ID); err == nil && found {
				return msg.Body, true
			}
			return "", false
		}

		// Top-level message ID
		msgs, err := LoadThread(ThreadPath(p.ID))
		if err == nil {
			for _, m := range msgs {
				if m.ID == id {
					return m.Body, true
				}
			}
		}

		// Comment thread or message within one
		comments, err := ListComments(p.ID)
		if err == nil {
			for _, c := range comments {
				if c.ID == id {
					return c.Head.Body, true
				}
				if c.Head.ID == id {
					return c.Head.Body, true
				}
				for _, reply := range c.Replies {
					if reply.ID == id {
						return reply.Body, true
					}
				}
			}
		}
	}
	return "", false
}

// ResolveRIDContent returns the body text for a relative ID reference.
func (rr RefResolver) ResolveRIDContent(ridKey string, contextPostID string) (body string, ok bool) {
	parts := strings.Split(ridKey, "-")
	if len(parts) == 0 {
		return "", false
	}

	first := parts[0]

	switch {
	case strings.HasPrefix(first, "t"):
		postID := rr.lookupPostByThreadRID(parts[0])
		if postID == "" {
			return "", false
		}
		if len(parts) == 1 {
			if msg, found, err := FirstMessage(postID); err == nil && found {
				return msg.Body, true
			}
			return "", false
		}
		return rr.resolveSubContent(parts[1:], postID)

	case strings.HasPrefix(first, "c"):
		if contextPostID == "" {
			return "", false
		}
		return rr.resolveSubContent(parts, contextPostID)

	case strings.HasPrefix(first, "m"):
		if contextPostID == "" {
			return "", false
		}
		return rr.resolveSubContent(parts, contextPostID)
	}
	return "", false
}

// resolveSubContent finds the body text for m/c segments within a post.
func (rr RefResolver) resolveSubContent(parts []string, postID string) (string, bool) {
	if len(parts) == 0 {
		return "", false
	}

	first := parts[0]

	switch {
	case strings.HasPrefix(first, "m"):
		msgRID, err := strconv.Atoi(first[1:])
		if err != nil {
			return "", false
		}
		msgs, err := LoadThread(ThreadPath(postID))
		if err != nil {
			return "", false
		}
		for _, m := range msgs {
			if m.RID == msgRID {
				return m.Body, true
			}
		}
		return "", false

	case strings.HasPrefix(first, "c"):
		cRID, err := strconv.Atoi(first[1:])
		if err != nil {
			return "", false
		}
		allComments, err := ListComments(postID)
		if err != nil {
			return "", false
		}
		for _, c := range allComments {
			if c.RID == cRID {
				if len(parts) == 1 {
					return c.Head.Body, true
				}
				// c2-m1: message within comment thread
				if len(parts) == 2 && strings.HasPrefix(parts[1], "m") {
					replyRID, err := strconv.Atoi(parts[1][1:])
					if err != nil {
						return "", false
					}
					allMsgs, err := LoadThread(CommentPath(postID, c.ID))
					if err != nil {
						return "", false
					}
					for _, m := range allMsgs {
						if m.RID == replyRID {
							return m.Body, true
						}
					}
				}
				return "", false
			}
		}
		return "", false
	}
	return "", false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.TrimSpace(s[:n]) + "..."
}
