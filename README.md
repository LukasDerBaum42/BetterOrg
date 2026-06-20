# BetterOrg

A self-hosted notes/issues app: GitHub Issues structure (posts, assignment,
permissions) + Obsidian-style inline references (`#id`), with file-based
storage for content and SQLite for accounts.

## Setup

```bash
go mod tidy        # resolves & downloads dependencies - versions in go.mod
                    # are a starting point, tidy will correct them
templ generate      # compiles every .templ file into _templ.go
go build .
./BetterOrg          # or: go run .
```

Then visit http://localhost:8080. Register an account, log in, create a post.

**You'll need `templ` installed** to run `templ generate`:
```bash
go install github.com/a-h/templ/cmd/templ@latest
```

**I could not run `go build`/`templ generate` myself** - there's no Go
toolchain in the sandbox I wrote this in, and `golang.org` isn't reachable
from it either. I traced through the logic by hand and I'm fairly confident
in it, but you are the first compiler this code will actually see. Please
run `go build ./...` and fix anything that comes up - paste me the error if
you get stuck and I'll help.

## How permissions work

- **Post author + assigned users**: can post in the main thread (`thread.md`),
  and can assign more people (delegation - any assigned user can add another).
- **Everyone (logged in)**: can start a comment thread under any top-level
  message, and reply within any comment thread.
- **Logged out**: read-only.

## How storage works

```
data/
  app.db                     sqlite: users + sessions
  posts/<post-id>/
    meta.json                title, author, assigned[], tags[], date
    thread.md                main thread - sequence of +++json+++ blocks
    comments/
      <msgID>_<uniqueID>.md  one file = one comment-thread (head + replies)
    images/
```

Both `thread.md` and every file in `comments/` use the exact same format -
see `posts/message.go`. A comment-thread's ID embeds which message it's
attached to (`<parentMessageID>_<suffix>`), so there's no separate index
file to keep in sync.

## Package map (where to make changes)

| Package | Owns |
|---|---|
| `posts/` | Post/Message/CommentThread structs, all file I/O, permissions (`Post.CanEdit`), tags (`posts/tags.go`: normalize, filter, list) |
| `refs/` | Parsing `#id` patterns in text, turning them into links |
| `render/` | Markdown rendering + wiring refs into rendered HTML |
| `store/` | SQLite: users, sessions |
| `auth/` | Password hashing, login/session cookies, the `RequireLogin` middleware |
| `templates/` | All `.templ` pages |
| `routes_*.go`, `main.go` | HTTP routing only - should stay thin |

## Tags and filtering

- Tags live on `Post.Tags` (`[]string`, lowercased + deduped automatically
  by `posts.normalizeTags`).
- Entered via a dropdown of existing tags (multi-select) + a free-text
  "comma-separated new tags" box - both feed the same backend list, see
  `posts.SplitTagInput` and the `tags`/`new_tags` form fields in
  `routes_posts.go`.
- The homepage filter bar (`templates.FilterBar`) is a plain GET form -
  filtering happens via `?tag=x&tag=y&assigned=user` query params, so
  filtered views are bookmarkable/shareable links. `posts.Filter` does
  AND-matching on tags (a post must have every selected tag).
- To change tag matching to OR, or add more filter dimensions, see
  `posts.Filter` in `posts/tags.go` - the comment there explains the
  intended extension point.

## Getting an ID to reference (#id)

Every post title, top-level message, and comment head has a small `#id`
button next to it (`templates.RefBadge`) - click it to copy `#id` to your
clipboard, ready to paste into any message/comment body. The copy
behavior is one small JS file, `static/ref-badge.js`, loaded once
site-wide from `base_layout.templ`.

## Known limitations (intentionally not fixed, flagging instead of guessing)

- **Tag filter matching is exact, case-insensitive only** - no partial
  matching, no synonyms. Tags are lowercased on save, so "Bug" and "bug"
  are already the same tag; there's no fuzzy matching beyond that.
- **The clipboard copy in `ref-badge.js` requires either HTTPS or a
  fallback `document.execCommand("copy")` path** - both are implemented,
  but very old browsers without either will silently do nothing. If you
  want a visible failure message instead of silent no-op, that's the one
  function (`fallbackCopy`) to touch.
- **Markdown body containing a literal line that is just `+++`** will be
  misread as a message boundary. Rare in practice, but if you hit it, the
  fix is to change `messageDelim` in `posts/message.go` to something even
  less likely to collide (e.g. a UUID-based delimiter).
- **`render.ToHTML`'s `&lt;`/`&gt;` unescaping** (inherited from the
  original `md_to_HTML`) is a blunt global replace - it also un-escapes
  any literal `<`/`>` a user typed in prose, not just the ref-link tags it's
  meant to restore. Works fine in practice, just not bulletproof against
  someone typing raw HTML-like text.
- **`refs.Resolver` does a linear scan over every post** on each reference
  lookup. Fine at personal-notes scale; if this ever gets slow, add an
  index (e.g. a sqlite table mapping ID → post ID) rather than changing how
  `Resolve` is called from everywhere else.
- **No CSRF protection, no rate limiting on login/register.** Fine for a
  personal/trusted-network tool; add `gorilla/csrf` or similar if this is
  ever exposed publicly.
- **Sections were dropped** (per your call) - `meta.json` has no Sections
  field. If you want them back later as a tag on messages, add a `Section
  string` field to `posts.Message` and a section filter/grouping step in
  `templates/post_page.templ`.

## Things to sanity-check on your machine (I traced by hand, didn't compile)

1. `go.mod` versions - run `go mod tidy`, don't hand-edit version numbers.
2. The `render` package vs the local `render()` helper function in
   `render_helper.go` - I aliased the import as `renderpkg` in `main.go`
   to avoid a name collision; if you rename things, watch for this again.
3. `modernc.org/sqlite` is pure-Go (no cgo) - if you'd rather use
   `mattn/go-sqlite3` (cgo-based, needs a C compiler), swap the import in
   `store/db.go` and update `go.mod`.