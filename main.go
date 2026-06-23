package main

import (
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"

	"BetterOrg/auth"
	"BetterOrg/live"
	"BetterOrg/posts"
	renderpkg "BetterOrg/render"
	"BetterOrg/store"
	// "BetterOrg/templates"
)

// initDataDir makes sure data/posts exists. Users/sessions are handled
// by sqlite now (see store package), so there's no users.json to set up
// any more.
func initDataDir() error {
	return os.MkdirAll("data/posts", 0755)
}

func main() {
	if err := initDataDir(); err != nil {
		panic(err)
	}

	db, err := store.Open("data/app.db")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	authSvc := auth.New(db)

	// Wire the refs resolver: lets #id references inside message bodies
	// turn into links. See posts/resolver.go and render/render.go.
	renderpkg.SetResolver(posts.RefResolver{})

	// One shared broker for the whole process - see live/broker.go.
	// registerPostRoutes both publishes to it (after a message/comment
	// is saved) and exposes it via SSE routes for browsers to subscribe to.
	broker := live.NewBroker()

	r := chi.NewRouter()
	r.Use(authSvc.Middleware)

	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir("static")))
	r.Get("/static/*", func(w http.ResponseWriter, r *http.Request) {
		fileServer.ServeHTTP(w, r)
	})

	registerAuthRoutes(r, authSvc)
	registerPostRoutes(r, authSvc, broker)

	log.Println("Listening on :8377")
	if err := http.ListenAndServe(":8377", r); err != nil {
		log.Fatal(err)
	}
}

