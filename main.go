package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/go-chi/chi/v5"
	// "github.com/a-h/templ"
	"BetterOrg/src"
	"BetterOrg/templates"
)


func md_to_HTML(md string) string {
	var buf bytes.Buffer

	md_parser := goldmark.New(
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
	
    err := md_parser.Convert([]byte(md), &buf)
    if err != nil {
        panic(err)
    }

    var s string = buf.String()
    //fmt.Println(s)
    s = strings.ReplaceAll(s, "&lt;", "<")
    s = strings.ReplaceAll(s, "&gt;", ">")
    // fmt.Println(s)
    
    
    return s
}

func initDataDir() error {
	// create data directory
	if err := os.MkdirAll("data/posts", 0755); err != nil {
		return err
	}

	// config.json
	if _, err := os.Stat("data/config.json"); os.IsNotExist(err) {
		config := map[string]any{
			"port": 8080,
		}

		file, err := os.Create("data/config.json")
		if err != nil {
			return err
		}
		defer file.Close()

		if err := json.NewEncoder(file).Encode(config); err != nil {
			return err
		}
	}

	// users.json
	if _, err := os.Stat("data/users.json"); os.IsNotExist(err) {
		file, err := os.Create("data/users.json")
		if err != nil {
			return err
		}
		defer file.Close()

		if err := json.NewEncoder(file).Encode([]any{}); err != nil {
			return err
		}
	}

	return nil
}






func main() {

	if err := initDataDir(); err != nil {
		panic(err)
	}

	if _, err := LoadPosts("data/posts"); err != nil {
		panic(err)
	}

	r := chi.NewRouter()

	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir("static")))
	r.Get("/static/*", func(w http.ResponseWriter, r *http.Request) {
		fileServer.ServeHTTP(w, r)
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		posts, err := LoadPosts("data/posts")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		path := []string{}
		templates.BaseLayout("Home", path, src.PostList(posts)).Render(r.Context(), w)
	})

	// GET /post/new: fallback for anyone navigating here directly.
	r.Get("/post/new", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// POST /post/new: submitted by the inline create form on the homepage.
	r.Post("/post/new", func(w http.ResponseWriter, r *http.Request) {
		id := time.Now().Format("20060102-150405")

		post := Post{
			ID: id,
			FrontMatter: FrontMatter{
				Title:  r.FormValue("title"),
				Author: r.FormValue("author"),
				Date:   time.Now().Format("2006-01-02"),
			},
			Content: r.FormValue("content"),
		}

		if err := SavePost(post); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		http.Redirect(w, r, "/post/"+id+"/edit", http.StatusSeeOther)
	})

	// POST /post/{id}/save: this is what EditPost's
	// <form method="post" action="/post/{id}/save"> actually submits to.
	r.Post("/post/{id}/save", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		post := Post{
			ID: id,
			FrontMatter: FrontMatter{
				Title:  r.FormValue("title"),
				Author: r.FormValue("author"),
			},
			Content: r.FormValue("content"),
		}

		old, err := LoadPost(id)
		if err == nil {
			post.FrontMatter.Date = old.FrontMatter.Date
		}

		if post.FrontMatter.Date == "" {
			post.FrontMatter.Date = time.Now().Format("2006-01-02")
		}

		if err := SavePost(post); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}

		http.Redirect(w, r, "/post/"+id+"/edit", http.StatusSeeOther)
	})

	r.Get("/post/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		post, err := LoadPost(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		post.HTML = md_to_HTML(post.Content)

		templates.BaseLayout("Edit Post", nil, src.PostPage(post)).Render(r.Context(), w)
	})

	r.Get("/post/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		post, err := LoadPost(id)
		if err != nil {
			// Post doesn't exist yet (e.g. came from /post/new) -
			// render a blank editor for this ID instead of 404ing.
			post = Post{ID: id}
		}

		templates.BaseLayout("Edit Post", nil, src.EditPost(post)).
			Render(r.Context(), w)
	})

	log.Println("Listening on :8080")

	if err := http.ListenAndServe(":8080", r); err != nil {
		log.Fatal(err)
	}
}