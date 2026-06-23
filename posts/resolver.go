package posts

import (
	"fmt"
	"strings"
)

// RefResolver implements refs.Resolver. It's defined here (in posts, not
// refs) to avoid an import cycle: refs can't depend on posts, so posts
// depends on refs instead and satisfies its interface.
//
// HOW TO EXTEND THIS LATER: if you add a new ID-able thing (e.g. users),
// add another lookup attempt below, following the same try-this-then-that
// pattern already used for posts -> messages -> comments.
type RefResolver struct{}

// Resolve implements refs.Resolver. It tries, in order:
//  1. is this a post ID?
//  2. is this a top-level message ID inside some post's thread.md?
//  3. is this a comment-thread ID, OR the ID of a message WITHIN a
//     comment thread (the head or any reply) - both the head and every
//     reply are plain Message values with their own IDs, same shape as
//     top-level messages, so they need their own lookup here too.
//
// This is a brute-force search over all posts, which is fine at the
// scale of a personal notes app. If this ever needs to scale up, add an
// index (e.g. a small sqlite table mapping ID -> post ID) rather than
// rewriting the call sites that use Resolve.
func (RefResolver) Resolve(id string) (label string, url string, ok bool) {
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

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.TrimSpace(s[:n]) + "..."
}