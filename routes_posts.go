package main

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"BetterOrg/auth"
	"BetterOrg/live"
	"BetterOrg/posts"
	renderpkg "BetterOrg/render"
	"BetterOrg/store"
	"BetterOrg/templates"
)

// registerPostRoutes wires up everything related to posts, the main
// thread, and comment-threads. This file is the natural place to add a
// new route later, e.g. "delete a post" or "edit a message" - follow the
// same shape as the handlers below: load data, check permissions, do the
// thing, redirect or render.
//
// broker is the shared SSE broker (see live/broker.go) - every handler
// that adds a post/message/comment/reply renders the new piece through
// the same templ components used for normal page loads, then publishes
// that HTML to whoever's subscribed; the .../events routes are what
// subscribes browsers to those publishes. See LiveScript in
// templates/ref_badge.templ for how the client inserts the HTML once it
// arrives.
func registerPostRoutes(r chi.Router, authSvc *auth.Service, broker *live.Broker, db *store.DB) {
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		allPosts, err := posts.ListPosts()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		query := r.URL.Query()
		selectedTags := query["tag"]
		selectedAssignee := query.Get("assigned")

		filtered := posts.Filter(allPosts, selectedTags, selectedAssignee)

		// Build a short preview of each post's opening message for the
		// card list. Only done for the posts actually being shown
		// (after filtering), not every post in the system, since this
		// means one extra file read per visible card.
		previews := make(map[string]string, len(filtered))
		for _, p := range filtered {
			if msg, ok, err := posts.FirstMessage(p.ID); err == nil && ok {
				previews[p.ID] = renderpkg.Excerpt(msg.Body, 160)
			}
		}

		usernames, _ := authSvc.DB.ListUsernames() // best-effort; empty list is fine if this fails
		allTags, _ := posts.ListTags()             // best-effort; empty list just means no filter options shown

		data := templates.PostListData{
			Posts:            filtered,
			Previews:         previews,
			Usernames:        usernames,
			AllTags:          allTags,
			SelectedTags:     selectedTags,
			SelectedAssignee: selectedAssignee,
			CurrentUser:      auth.CurrentUser(r),
		}

		render(w, r, "Notes", templates.PostList(data))
	})

	// --- live updates for the homepage post list ------------------------

	r.Get("/events", func(w http.ResponseWriter, r *http.Request) {
		live.ServeSSE(w, r, broker, live.HomeTopic())
	})

	// --- create a post -----------------------------------------------

	r.Post("/post/new", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}

		currentUser := auth.CurrentUser(r)
		title := r.FormValue("title")
		content := r.FormValue("content")
		assigned := r.Form["assigned"] // values from the checkbox pills

		// Tags come from two inputs that both feed the same list: a
		// dropdown of existing tags (multi-select, name="tags") and a
		// free-text box for new ones (comma-separated, name="new_tags").
		tags := append(r.Form["tags"], posts.SplitTagInput(r.FormValue("new_tags"))...)

		p, err := posts.CreatePost(title, currentUser, assigned, tags, db)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		if content != "" {
			threadPath := posts.ThreadPath(p.ID)
			msgRID := posts.NextMessageRID(threadPath)

			msg, err := posts.AppendMessage(threadPath, posts.Message{
				Author: currentUser,
				Body:   content,
				RID:    msgRID,
			})
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}

			posts.IndexMessageRID(db, p.ID, p.RID, msg.ID, msgRID)
		}

		// Publish to the homepage, not the post's own topic - nobody can
		// be subscribed to a post's topic before the post exists, so a
		// publish there would always have zero listeners. The thing
		// that's actually new to anyone already on "/" is the card itself.
		preview := ""
		if msg, ok, _ := posts.FirstMessage(p.ID); ok {
			preview = renderpkg.Excerpt(msg.Body, 160)
		}
		if html, err := templates.RenderToString(templates.PostCard(p, preview)); err == nil {
			broker.Publish(live.HomeTopic(), live.Event{
				Name: "post",
				Data: live.EventData{
					HTML:           html,
					TargetSelector: ".post-list",
					Action:         "prepend",
				},
			})
		}

		http.Redirect(w, r, "/post/"+p.ID, http.StatusSeeOther)
	}))

	// --- view a post ---------------------------------------------------

	r.Get("/post/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		messages, err := posts.LoadThread(posts.ThreadPath(id))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		commentsByMsg, err := posts.CommentsByParent(id)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		allTags, _ := posts.ListTags() // best-effort; empty list just means no dropdown options shown

		// One DB lookup per distinct author, not per message - several
		// messages from the same person shouldn't mean repeated queries.
		trustedAuthors := make(map[string]bool)
		for _, msg := range messages {
			if _, checked := trustedAuthors[msg.Author]; !checked {
				trustedAuthors[msg.Author] = authSvc.DB.IsTrustedHTML(msg.Author)
			}
		}

		currentUser := auth.CurrentUser(r)

		data := templates.PostPageData{
			Post:           post,
			Messages:       messages,
			CommentsByMsg:  commentsByMsg,
			AllTags:        allTags,
			CurrentUser:    currentUser,
			CanEdit:        post.CanEdit(currentUser),
			TrustedAuthors: trustedAuthors,
		}

		render(w, r, post.Title, templates.PostPage(data))
	})

	// --- live updates for a post page -----------------------------------

	r.Get("/post/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		live.ServeSSE(w, r, broker, live.PostTopic(id))
	})

	// --- add a message to the main thread (author/assigned only) ------

	r.Post("/post/{id}/message", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		currentUser := auth.CurrentUser(r)

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		if !post.CanEdit(currentUser) {
			http.Error(w, "only the author and assigned users can post here", http.StatusForbidden)
			return
		}

		content := r.FormValue("content")
		if strings.TrimSpace(content) == "" {
			http.Redirect(w, r, "/post/"+id, http.StatusSeeOther)
			return
		}

		threadPath := posts.ThreadPath(id)
		msgRID := posts.NextMessageRID(threadPath)

		msg, err := posts.AppendMessage(threadPath, posts.Message{
			Author: currentUser,
			Body:   content,
			RID:    msgRID,
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		posts.IndexMessageRID(db, post.ID, post.RID, msg.ID, msgRID)

		// Render with a non-empty placeholder, not the sender's own
		// currentUser: this HTML is broadcast to every viewer of the
		// post, not just the sender, and MessageBlock's currentUser
		// param only controls whether to show the "start a comment"
		// form - which is fine to show to everyone, since the form's
		// own route (RequireLogin) still enforces login at submit time
		// regardless of who's looking at a given broadcast copy.
		//
		// authorTrustedHTML is looked up here, server-side, from the
		// poster's OWN account (currentUser == msg.Author, since they
		// just posted it) - never from anything the request itself
		// claims, which is what keeps this safe against someone trying
		// to inject raw HTML via this path.
		authorTrustedHTML := authSvc.DB.IsTrustedHTML(currentUser)
		if html, err := templates.RenderToString(templates.MessageBlock(id, msg, nil, "viewer", authorTrustedHTML)); err == nil {
			broker.Publish(live.PostTopic(id), live.Event{
				Name: "message",
				Data: live.EventData{
					HTML:           html,
					TargetSelector: ".thread",
					Action:         "append",
				},
			})
		}

		http.Redirect(w, r, "/post/"+id, http.StatusSeeOther)
	}))

	// --- update tags (author/assigned only) ----------------------------

	r.Post("/post/{id}/tags", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}

		id := chi.URLParam(r, "id")
		currentUser := auth.CurrentUser(r)

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		if !post.CanEdit(currentUser) {
			http.Error(w, "only the author and assigned users can edit tags", http.StatusForbidden)
			return
		}

		tags := append(r.Form["tags"], posts.SplitTagInput(r.FormValue("new_tags"))...)
		if _, err := posts.SetTags(id, tags); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		http.Redirect(w, r, "/post/"+id, http.StatusSeeOther)
	}))

	// --- delegate: add another assigned user (author/assigned only) ---

	r.Post("/post/{id}/assign", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		currentUser := auth.CurrentUser(r)

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		if !post.CanEdit(currentUser) {
			http.Error(w, "only the author and assigned users can assign others", http.StatusForbidden)
			return
		}

		newAssignee := strings.TrimSpace(r.FormValue("username"))
		if newAssignee != "" {
			if _, err := posts.AddAssigned(id, newAssignee); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}

		http.Redirect(w, r, "/post/"+id, http.StatusSeeOther)
	}))

	// --- start a comment thread under a message (anyone logged in) ----

	r.Post("/post/{id}/message/{msgID}/comment", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		msgID := chi.URLParam(r, "msgID")
		currentUser := auth.CurrentUser(r)

		content := r.FormValue("content")
		if strings.TrimSpace(content) == "" {
			http.Redirect(w, r, "/post/"+id, http.StatusSeeOther)
			return
		}

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		// Calculate comment RIDs before creating (file write).
		threadCRID, msgCRID := posts.NextCommentRIDs(id, msgID)

		// Find the parent message's RID for indexing.
		parentMsgRID := 0
		if msgs, err := posts.LoadThread(posts.ThreadPath(id)); err == nil {
			for _, m := range msgs {
				if m.ID == msgID {
					parentMsgRID = m.RID
					break
				}
			}
		}

		comment, err := posts.CreateComment(id, msgID, currentUser, content, threadCRID, msgCRID)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		posts.IndexCommentRIDs(db, id, comment.ID, post.RID, parentMsgRID, threadCRID, msgCRID)

		if html, err := templates.RenderToString(templates.CommentHead(id, comment)); err == nil {
			broker.Publish(live.PostTopic(id), live.Event{
				Name: "comment",
				Data: live.EventData{
					HTML: html,
					// Targets the message's own [data-msg-id] section, not
					// .comments directly - a message starting from zero
					// comments has no .comments div yet (see MessageBlock
					// in post_page.templ), so "append-comment" finds or
					// creates it client-side. See appendComment in
					// templates/ref_badge.templ's LiveScript.
					TargetSelector: `[data-msg-id="` + msgID + `"]`,
					Action:         "append-comment",
				},
			})
		}

		http.Redirect(w, r, "/post/"+id+"#msg-"+msgID, http.StatusSeeOther)
	}))

	// --- view a single comment-thread's full page ----------------------

	r.Get("/post/{id}/comment/{commentID}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		commentID := chi.URLParam(r, "commentID")

		post, err := posts.LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		comment, err := posts.LoadComment(id, commentID)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		data := templates.CommentPageData{
			PostID:      id,
			PostTitle:   post.Title,
			Comment:     comment,
			CurrentUser: auth.CurrentUser(r),
		}

		render(w, r, "Comment", templates.CommentPage(data))
	})

	// --- live updates for a comment-thread page -------------------------

	r.Get("/post/{id}/comment/{commentID}/events", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		commentID := chi.URLParam(r, "commentID")
		live.ServeSSE(w, r, broker, live.CommentTopic(id, commentID))
	})

	// --- reply within a comment-thread (anyone logged in) --------------

	r.Post("/post/{id}/comment/{commentID}/reply", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		commentID := chi.URLParam(r, "commentID")
		currentUser := auth.CurrentUser(r)

		content := r.FormValue("content")
		if strings.TrimSpace(content) != "" {
			commentPath := posts.CommentPath(id, commentID)
			replyRID := posts.NextMessageRID(commentPath)

			msg, err := posts.AddReply(id, commentID, currentUser, content, replyRID)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}

			if html, err := templates.RenderToString(templates.CommentMessageBlock(id, msg)); err == nil {
				broker.Publish(live.CommentTopic(id, commentID), live.Event{
					Name: "reply",
					Data: live.EventData{
						HTML:           html,
						TargetSelector: ".thread",
						Action:         "append",
					},
				})
			}
		}

		http.Redirect(w, r, "/post/"+id+"/comment/"+commentID, http.StatusSeeOther)
	}))
}
