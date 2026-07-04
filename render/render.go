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

// mdParserUnsafe renders markdown and passes raw HTML in the source
// through untouched - only used for authors with store.User.TrustedHTML
// set (granted via the grant-html CLI, see cmd/grant-html/main.go).
// Letting arbitrary users' raw HTML reach other people's browsers
// unfiltered is a stored-XSS hole, so this parser must never be used for
// untrusted content - see mdParserSafe below for the default.
var mdParserUnsafe = goldmark.New(
	goldmark.WithRendererOptions(
		html.WithUnsafe(),
	),
)

// mdParserSafe is goldmark's default behavior: raw HTML in the markdown
// source is escaped as literal text rather than passed through, so
// "<script>...</script>" renders as visible text, not an executable
// tag. This is the parser used for everyone EXCEPT trusted-HTML authors,
// and unconditionally for all comments/replies regardless of the
// author's permission (see ToHTML's allowHTML doc below).
var mdParserSafe = goldmark.New()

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
// markdown on top. contextPostID is the post being rendered in, used
// for resolving relative RID refs like #m1 or #c1-m3.
//
// allowHTML controls whether raw HTML embedded in the markdown source is
// rendered as live HTML (true) or escaped to visible text (false).
// allowHTML must ONLY be true for top-level messages from an author with
// store.User.TrustedHTML set - never for comments or replies, which
// anyone with an account can post, and never based on anything the
// person submitting the request controls (e.g. a form field) rather
// than a value looked up server-side. Passing this wrong is a stored-XSS
// vulnerability, not a cosmetic bug.
func ToHTML(body string, allowHTML bool, contextPostID string) string {
	// Render markdown FIRST, then replace #id / #tN-mN / @user patterns
	// in the resulting HTML. This order matters: if we injected <a> tags
	// before markdown rendering, goldmark's safe mode would escape them
	// into visible &lt;a&gt; text.
	parser := mdParserSafe
	if allowHTML {
		parser = mdParserUnsafe
	}

	var buf bytes.Buffer
	if err := parser.Convert([]byte(body), &buf); err != nil {
		return strings.ReplaceAll(body, "<", "&lt;")
	}

	s := buf.String()

	if allowHTML {
		// goldmark re-escapes raw HTML that trusted authors embedded in
		// their markdown source; unescape those entities back so the
		// HTML renders live. Only safe inside this branch — for
		// untrusted content this would undo the escaping that keeps
		// injected HTML inert.
		s = strings.ReplaceAll(s, "&lt;", "<")
		s = strings.ReplaceAll(s, "&gt;", ">")
	}

	// Now inject ref/mention links into the already-rendered HTML.
	// The #id and @user patterns survive markdown rendering as plain
	// text, so they're still present and replaceable.
	if resolver != nil {
		s = refs.Render(s, resolver, contextPostID)
	}

	return s
}

// markdownSyntax strips the most common markdown punctuation so Excerpt
// can show plain, readable text instead of literal "**bold**" or "# "
// characters. This is intentionally light - it's a preview, not a
// faithful render - so it doesn't try to handle every markdown
// construct (tables, footnotes, etc.), just the ones likely to show up
// at the start of a casual message.
var markdownSyntax = strings.NewReplacer(
	"**", "", "__", "", "*", "", "_", "",
	"`", "", "#", "", ">", "",
)

// Excerpt produces a short, plain-text preview of a message body: #id
// refs and markdown punctuation stripped, newlines collapsed to spaces,
// then truncated to maxLen characters on a word boundary. Used for
// compact previews (e.g. the homepage post card) where full HTML
// rendering would be wasted work and risks cutting an HTML tag in half.
func Excerpt(body string, maxLen int) string {
	// Strip ref syntax first (not links - just the raw "#id" text down
	// to nothing useful for a preview, so drop the leading "#" the same
	// markdownSyntax replacer already removes below) - refs.Find/Render
	// aren't used here since a preview doesn't need working links, just
	// readable text.
	text := strings.Join(strings.Fields(markdownSyntax.Replace(body)), " ")

	if len(text) <= maxLen {
		return text
	}

	// Truncate on a word boundary so we don't cut a word in half.
	cut := text[:maxLen]
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}
