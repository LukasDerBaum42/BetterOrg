package templates

import (
	"bytes"
	"context"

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
func RenderBody(body string) string {
	return render.ToHTML(body, false)
}

// RenderBodyTrusted renders a top-level message body the same way as
// RenderBody, EXCEPT raw HTML in the source is rendered live instead of
// escaped. Only call this for a message whose author has
// store.User.TrustedHTML set (granted via the grant-html CLI) - never
// for comments or replies, and never based on a value the request
// itself controls. See render.ToHTML's doc comment for why this
// distinction matters: getting it backwards is a stored-XSS hole, not a
// cosmetic difference.
func RenderBodyTrusted(body string) string {
	return render.ToHTML(body, true)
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