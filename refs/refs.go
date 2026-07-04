// Package refs handles inline references inside message/comment markdown
// content. Supports three kinds:
//
//  1. Old-style ID refs: #20260619171530 (post), #20260619171530.123 (message),
//     #20260619171530.111_20260619171605.222 (comment thread)
//  2. Relative ID (RID) refs: #t1-m2, #t1-c2-m1, #c1-m3, #m1
//  3. User mentions: @username
//
// Appending -q to any ref (e.g. #t1-m2-q, #20260619171530-q) renders
// the referenced content as an inline blockquote instead of a link.
package refs

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// refPattern matches old-style #id references, with optional -q suffix.
var refPattern = regexp.MustCompile(`#(\d+(?:\.\d+)?(?:_\d+(?:\.\d+)?)?)(-q)?`)

// ridPattern matches relative ID references with optional -q suffix.
var ridPattern = regexp.MustCompile(`#(t\d+(?:-[cm]\d+)*|c\d+(?:-m\d+)?|m\d+)(-q)?`)

// mentionPattern matches @username references.
var mentionPattern = regexp.MustCompile(`@([\w-]+)`)

// Resolver looks up what a given ID actually is, so Render knows which
// kind of link to produce and what label to show.
type Resolver interface {
	// Resolve returns a human-readable label and a URL path for the
	// given raw old-style ID (without the "#"). ok=false means "don't
	// know this ID".
	Resolve(id string) (label string, url string, ok bool)

	// ResolveRID returns a label and URL for a relative ID key like
	// "t1-m2". contextPostID is the post the message is being rendered
	// in, used to resolve relative refs like "c1-m3" or "m1".
	ResolveRID(ridKey string, contextPostID string) (label string, url string, ok bool)

	// ResolveContent returns the markdown body of the referenced old-style ID.
	ResolveContent(id string) (body string, ok bool)

	// ResolveRIDContent returns the markdown body of a relative ID ref.
	ResolveRIDContent(ridKey string, contextPostID string) (body string, ok bool)
}

// Render scans body for all reference types and replaces them with HTML.
// contextPostID is the post being rendered in (needed for relative RID
// resolution). Call this AFTER markdown rendering.
func Render(body string, r Resolver, contextPostID string) string {
	// 1. RID refs (#t1-m2, #c1-m3, #m1, with optional -q)
	body = ridPattern.ReplaceAllStringFunc(body, func(match string) string {
		subs := ridPattern.FindStringSubmatch(match)
		if subs == nil {
			return match
		}
		key := subs[1]   // e.g. "t1-m2"
		quote := subs[2] // "-q" or ""

		if quote == "-q" {
			content, ok := r.ResolveRIDContent(key, contextPostID)
			if !ok {
				return match
			}
			_, url, _ := r.ResolveRID(key, contextPostID)
			return formatQuote(content, url, "#"+key)
		}

		label, url, ok := r.ResolveRID(key, contextPostID)
		if !ok {
			return match
		}
		return fmt.Sprintf(
			`<a class="ref-link rid-ref" href="%s">%s</a>`,
			html.EscapeString(url),
			html.EscapeString(label),
		)
	})

	// 2. Old-style #id refs (with optional -q)
	body = refPattern.ReplaceAllStringFunc(body, func(match string) string {
		// Skip if already replaced (inside an HTML tag from step 1)
		if strings.Contains(match, "<") {
			return match
		}

		subs := refPattern.FindStringSubmatch(match)
		if subs == nil {
			return match
		}
		id := subs[1]    // e.g. "20260619171530"
		quote := subs[2] // "-q" or ""

		if quote == "-q" {
			content, ok := r.ResolveContent(id)
			if !ok {
				return match
			}
			_, url, _ := r.Resolve(id)
			return formatQuote(content, url, "#"+id)
		}

		label, url, ok := r.Resolve(id)
		if !ok {
			return match
		}
		return fmt.Sprintf(
			`<a class="ref-link" href="%s">%s</a>`,
			html.EscapeString(url),
			html.EscapeString(label),
		)
	})

	// 3. @mentions
	body = mentionPattern.ReplaceAllStringFunc(body, func(match string) string {
		username := match[1:]
		return fmt.Sprintf(
			`<span class="mention">@%s</span>`,
			html.EscapeString(username),
		)
	})

	return body
}

// formatQuote renders a blockquote with the referenced content and a
// small link back to the source.
func formatQuote(content, url, refLabel string) string {
	// Truncate long quotes to keep pages manageable.
	if len(content) > 500 {
		content = content[:500] + "…"
	}
	// Escape HTML in the quoted content to prevent injection.
	escaped := html.EscapeString(content)
	// Preserve newlines as <br> for readability.
	escaped = strings.ReplaceAll(escaped, "\n", "<br>")

	link := ""
	if url != "" {
		link = fmt.Sprintf(` <a class="ref-link quote-source" href="%s">%s</a>`,
			html.EscapeString(url), html.EscapeString(refLabel))
	}

	return fmt.Sprintf(
		`<blockquote class="ref-quote">%s%s</blockquote>`,
		escaped, link,
	)
}

// Find returns every old-style referenced ID in body.
func Find(body string) []string {
	matches := refPattern.FindAllStringSubmatch(body, -1)
	ids := make([]string, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, m[1])
	}
	return ids
}

// FindRIDs returns every RID key referenced in body.
func FindRIDs(body string) []string {
	matches := ridPattern.FindAllStringSubmatch(body, -1)
	keys := make([]string, 0, len(matches))
	for _, m := range matches {
		keys = append(keys, m[1])
	}
	return keys
}

// FindMentions returns every @mentioned username in body.
func FindMentions(body string) []string {
	matches := mentionPattern.FindAllStringSubmatch(body, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, m[1])
	}
	return names
}
