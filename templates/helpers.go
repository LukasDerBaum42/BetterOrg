package templates

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/a-h/templ"

	"BetterOrg/render"
)

// RenderBody converts a stored message body (markdown + #id refs) into
// safe HTML for use with @templ.Raw, escaping any raw HTML in the
// source as visible text rather than rendering it live. Use this for
// EVERY comment and reply body, and for top-level messages from authors
// without TrustedHTML - i.e. the default, safe choice.
//
// Thin wrapper around render.ToHTML so templ files only need to import
// the templates-local helpers, not reach into BetterOrg/render directly.
func RenderBody(body string, postID string) string {
	return render.ToHTML(body, false, postID)
}

// RenderBodyTrusted renders a top-level message body the same way as
// RenderBody, EXCEPT raw HTML in the source is rendered live instead of
// escaped. Only call this for a message whose author has
// store.User.TrustedHTML set (granted via the grant-html CLI) - never
// for comments or replies, and never based on a value the request
// itself controls. See render.ToHTML's doc comment for why this
// distinction matters: getting it backwards is a stored-XSS hole, not a
// cosmetic difference.
func RenderBodyTrusted(body string, postID string) string {
	return render.ToHTML(body, true, postID)
}

// shortenID truncates a raw timestamp ID for display. Full IDs like
// "20260703182610.533063860" become "…82610". Comment IDs with "_" are
// shortened to just the suffix part.
func shortenID(id string) string {
	// Comment IDs: show just the suffix after "_"
	if i := strings.LastIndex(id, "_"); i >= 0 {
		id = id[i+1:]
	}
	// Strip the decimal part for messages
	if i := strings.Index(id, "."); i >= 0 {
		id = id[:i]
	}
	// Show last 5 digits
	if len(id) > 5 {
		id = "…" + id[len(id)-5:]
	}
	return id
}

// FormatPostRID returns "t1" for a post with RID=1, or "" if no RID.
func FormatPostRID(rid int) string {
	if rid == 0 {
		return ""
	}
	return fmt.Sprintf("t%d", rid)
}

// FormatMsgRID returns "m1" for a message with RID=1, or "" if no RID.
func FormatMsgRID(rid int) string {
	if rid == 0 {
		return ""
	}
	return fmt.Sprintf("m%d", rid)
}

// FormatCommentRID returns "c1" for a comment with RID=1, or "" if no RID.
func FormatCommentRID(rid int) string {
	if rid == 0 {
		return ""
	}
	return fmt.Sprintf("c%d", rid)
}

// RenderToString renders any templ.Component to a plain string instead
// of writing it to an http.ResponseWriter. Used by routes_posts.go to
// build the HTML payload for live-update SSE events (see the live
// package) - the exact same MessageBlock/CommentHead/PostCard components
// used for a normal page render are reused here, so a new message looks
// identical whether it arrived via a fresh page load or a live update.
func RenderToString(c templ.Component) (string, error) {
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}
