package templates

import "BetterOrg/render"

// RenderBody converts a stored message body (markdown + #id refs) into
// safe HTML for use with @templ.Raw. Thin wrapper around render.ToHTML
// so templ files only need to import the templates-local helpers, not
// reach into BetterOrg/render directly. If you ever want to change how
// message bodies are rendered, you likely want render.ToHTML, not this.
func RenderBody(body string) string {
	return render.ToHTML(body)
}
