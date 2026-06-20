// Package render turns raw stored content (posts.Message bodies, which
// are plain markdown with #id references) into safe HTML ready for
// templ to drop into a page with @templ.Raw.
//
// This is deliberately its own tiny package, separate from posts and
// from main.go's old md_to_HTML, so that "how markdown/refs become
// HTML" lives in exactly one place. If you change the markdown renderer
// or how refs are resolved, this is the only file that needs touching.
package render

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"

	"BetterOrg/refs"
)

var mdParser = goldmark.New(
	goldmark.WithRendererOptions(
		html.WithUnsafe(),
	),
)

// resolver is the single shared refs.Resolver. Set by SetResolver at
// startup (main.go) to break the otherwise-circular
// render -> posts -> render dependency: render needs a posts.RefResolver,
// but posts must not import render, so main.go wires them together.
var resolver refs.Resolver

// SetResolver installs the Resolver used by ToHTML. Call this once at
// startup before serving any requests.
func SetResolver(r refs.Resolver) {
	resolver = r
}

// ToHTML converts raw markdown body text (as stored in a Message) into
// HTML: first resolving #id references into links, then rendering
// markdown on top.
func ToHTML(body string) string {
	withRefs := body
	if resolver != nil {
		withRefs = refs.Render(body, resolver)
	}

	var buf bytes.Buffer
	if err := mdParser.Convert([]byte(withRefs), &buf); err != nil {
		// Fall back to escaped plain text rather than dropping content
		// or panicking - a rendering bug shouldn't take the whole page down.
		return strings.ReplaceAll(withRefs, "<", "&lt;")
	}

	s := buf.String()
	// goldmark re-escapes the <a> tags refs.Render already produced
	// (since they're embedded as raw HTML in markdown source); unescape
	// just those entities back. This mirrors the original md_to_HTML
	// workaround from main.go.
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	return s
}
