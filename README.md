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

## Concurrency

- **Appends** (new top-level messages, new comments, replies) are safe
  under concurrent requests with no locking needed - `AppendMessage` in
  `posts/message.go` just opens the file with `O_APPEND` and writes,
  which the OS guarantees won't interleave into a corrupted message even
  if two people post at the same instant.
- **`meta.json` updates** (assigning a user, changing tags) are a
  load-modify-save sequence, which is NOT safe by default - two
  concurrent edits to the same post could otherwise silently clobber each
  other. This is closed by `posts/lock.go`: a per-post `sync.Mutex`
  (created lazily, one per post ID) that `AddAssigned` and `SetTags` both
  acquire before reloading `meta.json` fresh from disk, mutating, and
  saving. Editing two different posts at the same time never blocks on
  each other - only two edits to the *same* post serialize.
- **If you add a new function that does `LoadPost -> mutate -> SaveMeta`**
  (e.g. renaming a post, changing its external ref), route it through
  `withPostLock` the same way - see the comment at the top of
  `posts/lock.go` for the exact pattern to copy. Skipping the lock
  reintroduces the same race.

## Package map (where to make changes)

| Package | Owns |
|---|---|
| `posts/` | Post/Message/CommentThread structs, all file I/O, permissions (`Post.CanEdit`), tags (`posts/tags.go`: normalize, filter, list) |
| `refs/` | Parsing `#id` patterns in text, turning them into links |
| `render/` | Markdown rendering + wiring refs into rendered HTML |
| `store/` | SQLite: users, sessions |
| `auth/` | Password hashing, login/session cookies, the `RequireLogin` middleware |
| `live/` | The SSE pub/sub broker - topics, subscribe/publish, the `/events` HTTP handler |
| `templates/` | All `.templ` pages |
| `routes_*.go`, `main.go` | HTTP routing only - should stay thin |

## Live updates (no reload, no polling)

When someone posts a message, starts a comment thread, replies, or
creates a post, everyone else who already has the relevant page open
sees it appear immediately - no manual reload needed. This uses
Server-Sent Events (SSE), not WebSockets or polling: a one-way HTTP
stream from server to browser, built into every browser as
`EventSource`, no library needed on either side.

**How it fits together:**

1. A page that wants live updates renders one root element with
   `data-events-url="..."` (see `post_page.templ`, `comment_page.templ`,
   `post_list.templ`) and loads `/static/live.js`.
2. `live.js` opens `new EventSource(thatURL)`, which hits one of the
   `GET .../events` routes in `routes_posts.go`. Each of those calls
   `live.ServeSSE`, which subscribes the connection to a topic (see
   `live/topics.go`: one topic per post, one per comment-thread, one
   for the homepage) and streams whatever gets published to it.
3. When a route handler saves a new message/comment/reply/post, it
   renders that one piece through the *same* templ component a normal
   page load would use (`templates.RenderToString` + `MessageBlock` /
   `CommentHead` / `CommentMessageBlock` / `PostCard`), then calls
   `broker.Publish(topic, live.Event{...})` with that HTML plus a CSS
   selector for where it goes and how (`append`/`prepend`/`before`).
4. `live.js` receives the event, finds the selector, inserts the HTML.
   No markdown/ref rendering happens in JS - the server already did it,
   the same way it would for a fresh page load.

**Why a per-post/per-comment topic instead of one global stream:**
so a hundred people watching a hundred different posts don't all wake up
on every single message anywhere in the app - each browser only
subscribes to the one topic it actually cares about.

**The homepage is filter-aware on the client side:** since `?tag=`/`?assigned=`
filters are per-browser (the server has no way to know which filter a
given connected client currently has applied), `live.js` only
auto-inserts a new post card when the current URL has no query string.
With a filter active, a new post just won't appear until the page is
reloaded or the filter changes - that's intentional, not a bug, since
auto-inserting it could show a card that doesn't match the active filter.

**If you add a new kind of live update later** (e.g. live tag/assignment
changes), the pattern to copy is: pick or add a topic in
`live/topics.go`, render the changed piece with an existing or new templ
component, `broker.Publish` it with the right target selector + action
from the route handler that made the change. Nothing in `live/broker.go`
or `static/live.js` needs to change for a new event of the same
shape (HTML + selector + action) - only add a new `eventName` to the
list in `live.js` if the new event needs a different SSE `event:` name.

- Tags live on `Post.Tags` (`[]string`, lowercased + deduped automatically
  by `posts.normalizeTags`).
- Entered via checkbox pills for existing tags + a free-text "comma-separated new tags" box - both feed the same backend list, see
  `posts.SplitTagInput` and the `tags`/`new_tags` form fields in
  `routes_posts.go`.
- The homepage filter bar (`templates.FilterBar`) is a plain GET form -
  filtering happens via `?tag=x&tag=y&assigned=user` query params, so
  filtered views are bookmarkable/shareable links. `posts.Filter` does
  AND-matching on tags (a post must have every selected tag).
- To change tag matching to OR, or add more filter dimensions, see
  `posts.Filter` in `posts/tags.go` - the comment there explains the
  intended extension point.
- All multi-select pickers ("assign to," tag picker, tag filter) use the
  same `templates.CheckboxGroup` component - checkbox pills instead of a
  native `<select multiple>`, since native multi-selects make it hard to
  see what's selected and require ctrl-click to deselect. They submit
  identically (`r.Form[name]` reads every checked value the same way it
  would read every selected `<option>`), so no backend changes were
  needed when this replaced the old dropdowns. To restyle every picker
  at once, edit `CheckboxGroup` in `templates/post_list.templ` and/or the
  `.checkbox-pill` rules in `static/style.css`.

## Getting an ID to reference (#id)

Every post title, top-level message, and comment head has a small `#id`
button next to it (`templates.RefBadge`) - click it to copy `#id` to your
clipboard, ready to paste into any message/comment body. The copy
behavior is one small JS file, `static/ref-badge.js`, loaded once
site-wide from `base_layout.templ`.

## Homepage card previews

Each post card on `/` shows a short plain-text excerpt of the post's
opening message (`posts.FirstMessage` + `render.Excerpt`, wired up in
the homepage handler in `routes_posts.go`). It's deliberately plain text,
not rendered HTML - markdown punctuation and `#id` refs are stripped
rather than rendered, since a truncated mid-tag HTML snippet would risk
breaking the page. To change the preview length, edit the `160` passed
to `renderpkg.Excerpt` in `routes_posts.go`; to change which markdown
syntax gets stripped, edit the `markdownSyntax` replacer in
`render/render.go`.

## Known limitations (intentionally not fixed, flagging instead of guessing)

- **The SSE broker is in-process memory, not persisted anywhere.** If you
  ever run more than one server process/instance behind a load balancer,
  a browser connected to instance A won't see events published by
  instance B - you'd need a shared pub/sub (Redis, NATS, etc.) instead of
  `live.Broker`. For a single-process personal/small-team deployment
  (the assumption everywhere else in this app too), this is fine as-is.
- **No reconnection backoff tuning.** `EventSource` retries automatically
  on disconnect with the browser's default backoff - this isn't
  configured or overridden anywhere, so a flaky connection will retry at
  whatever interval the browser picks.
- **A slow/stuck client can silently miss a live update** (see the
  buffered-channel-with-non-blocking-send comment in `live/broker.go`) -
  the tradeoff is deliberate (one slow client shouldn't block every other
  subscriber), but it means live updates are "best effort," not
  guaranteed delivery. A manual page reload always shows the true current
  state regardless.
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