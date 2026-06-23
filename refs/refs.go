// Package refs handles inline references like #20260619171530 inside
// message/comment markdown content. These get turned into links to the
// post, message, or comment they point at.
//
// HOW TO EXTEND THIS LATER:
//   - To support a new reference style (e.g. "@username" mentions), add a
//     new regexp + a new case in Render's switch, following the same
//     pattern as the existing ID-based refs.
//   - Resolve() is the only place that knows how to turn an ID into a URL.
//     If your routing scheme changes, only this function needs to change.
package refs

import (
	"fmt"
	"html"
	"regexp"
)

// refPattern matches a literal "#" followed by an ID. There are three ID
// shapes in this app (see posts/post.go, posts/message.go,
// posts/comment.go):
//   - post ID:          digits only, e.g. "20260619171530"
//   - message ID:       digits "." digits, e.g. "20260619171530.123456789"
//   - comment-thread ID: <message ID> "_" <message ID>, e.g.
//     "20260619171530.111_20260619171605.222"
//
// The pattern below matches the longest of these three shapes greedily,
// so a comment ID's embedded "_" and second timestamp aren't cut off.
// IDs always start with digits, so this is unambiguous against markdown
// headings ("# Title") - those are followed by a space/letter, never a
// digit, right after the hash.
var refPattern = regexp.MustCompile(`#(\d+(?:\.\d+)?(?:_\d+(?:\.\d+)?)?)`)

// Resolver looks up what a given ID actually is, so Render knows which
// kind of link to produce and what label to show. Implemented by the
// posts package (see posts.RefResolver) to avoid an import cycle: refs
// must not import posts, so posts implements this interface instead.
type Resolver interface {
	// Resolve returns a human-readable label and a URL path for the
	// given raw ID (without the "#"). ok=false means "don't know this
	// ID", in which case the original "#id" text is left untouched.
	Resolve(id string) (label string, url string, ok bool)
}

// Render scans body for #id references and replaces them with HTML
// anchor tags using r to resolve each ID. body is assumed to be plain
// markdown source (call this BEFORE markdown rendering, so the resulting
// <a> tags survive goldmark's pass — goldmark with html.WithUnsafe()
// passes raw HTML through untouched).
func Render(body string, r Resolver) string {
	return refPattern.ReplaceAllStringFunc(body, func(match string) string {
		id := match[1:] // strip leading "#"

		label, url, ok := r.Resolve(id)
		if !ok {
			return match // leave "#id" as-is if we don't recognize it
		}

		return fmt.Sprintf(
			`<a class="ref-link" href="%s">%s</a>`,
			html.EscapeString(url),
			html.EscapeString(label),
		)
	})
}

// Find returns every referenced ID in body, without resolving or
// rendering anything. Useful for things like "what posts reference this
// one" backlink features later.
func Find(body string) []string {
	matches := refPattern.FindAllStringSubmatch(body, -1)
	ids := make([]string, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, m[1])
	}
	return ids
}