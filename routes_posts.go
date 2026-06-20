package main

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"BetterOrg/auth"
	"BetterOrg/posts"
	"BetterOrg/templates"
)

// registerPostRoutes wires up everything related to posts, the main
// thread, and comment-threads. This file is the natural place to add a
// new route later, e.g. "delete a post" or "edit a message" - follow the
// same shape as the handlers below: load data, check permissions, do the
// thing, redirect or render.
func registerPostRoutes(r chi.Router, authSvc *auth.Service) {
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

		usernames, _ := authSvc.DB.ListUsernames() // best-effort; empty list is fine if this fails
		allTags, _ := posts.ListTags()             // best-effort; empty list just means no filter options shown

		data := templates.PostListData{
			Posts:            filtered,
			Usernames:        usernames,
			AllTags:          allTags,
			SelectedTags:     selectedTags,
			SelectedAssignee: selectedAssignee,
			CurrentUser:      auth.CurrentUser(r),
		}

		render(w, r, "Notes", templates.PostList(data))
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
		assigned := r.Form["assigned"] // values from the <select multiple>

		// Tags come from two inputs that both feed the same list: a
		// dropdown of existing tags (multi-select, name="tags") and a
		// free-text box for new ones (comma-separated, name="new_tags").
		tags := append(r.Form["tags"], posts.SplitTagInput(r.FormValue("new_tags"))...)

		p, err := posts.CreatePost(title, currentUser, assigned, tags)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		if content != "" {
			err = posts.AppendMessage(posts.ThreadPath(p.ID), posts.Message{
				Author: currentUser,
				Body:   content,
			})
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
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

		currentUser := auth.CurrentUser(r)

		data := templates.PostPageData{
			Post:          post,
			Messages:      messages,
			CommentsByMsg: commentsByMsg,
			AllTags:       allTags,
			CurrentUser:   currentUser,
			CanEdit:       post.CanEdit(currentUser),
		}

		render(w, r, post.Title, templates.PostPage(data))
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

		err = posts.AppendMessage(posts.ThreadPath(id), posts.Message{
			Author: currentUser,
			Body:   content,
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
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
		if err := post.SetTags(tags); err != nil {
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
			if err := post.AddAssigned(newAssignee); err != nil {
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

		if _, err := posts.LoadPost(id); err != nil {
			http.NotFound(w, r)
			return
		}

		_, err := posts.CreateComment(id, msgID, currentUser, content)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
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

	// --- reply within a comment-thread (anyone logged in) --------------

	r.Post("/post/{id}/comment/{commentID}/reply", authSvc.RequireLogin(func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		commentID := chi.URLParam(r, "commentID")
		currentUser := auth.CurrentUser(r)

		content := r.FormValue("content")
		if strings.TrimSpace(content) != "" {
			if err := posts.AddReply(id, commentID, currentUser, content); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}

		http.Redirect(w, r, "/post/"+id+"/comment/"+commentID, http.StatusSeeOther)
	}))
}