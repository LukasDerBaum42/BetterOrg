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

	// Wire the refs resolver: lets #id and #tN-mN references inside
	// message bodies turn into links. The LookupRIDFunc closure bridges
	// store.DB into the posts package without an import cycle.
	renderpkg.SetResolver(posts.RefResolver{
		LookupRIDFunc: func(ridKey string) (postID, msgID, commentID, kind string, ok bool) {
			entry, found, err := db.LookupRID(ridKey)
			if err != nil || !found {
				return "", "", "", "", false
			}
			return entry.PostID, entry.MsgID, entry.CommentID, entry.Kind, true
		},
	})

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
	registerPostRoutes(r, authSvc, broker, db)

	log.Println("Listening on :8377")
	if err := http.ListenAndServe(":8377", r); err != nil {
		log.Fatal(err)
	}
}
