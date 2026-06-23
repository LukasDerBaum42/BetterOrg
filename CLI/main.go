// Command grant-html is the ONLY way to grant or revoke permission for a
// user to write raw HTML in their top-level messages (see
// render.ToHTML's allowHTML parameter and store.User.TrustedHTML).
//
// This is deliberately a separate CLI binary, not a web route or an
// admin page, so granting this permission always requires direct access
// to the server's filesystem/shell - never reachable over HTTP by
// anyone, including an otherwise-fully-privileged web user.
//
// Usage (run from the same directory main.go runs from, so it finds the
// same data/app.db the server uses):
//
//	go run ./cmd/grant-html -user alice -grant
//	go run ./cmd/grant-html -user alice -revoke
//	go run ./cmd/grant-html -list
package main

import (
	"flag"
	"fmt"
	"os"

	"BetterOrg/store"
)

func main() {
	var (
		username = flag.String("user", "", "username to grant/revoke trusted-HTML permission for")
		grant    = flag.Bool("grant", false, "grant permission to write raw HTML in top-level messages")
		revoke   = flag.Bool("revoke", false, "revoke permission to write raw HTML in top-level messages")
		list     = flag.Bool("list", false, "list every user and their current trusted-HTML status")
		dbPath   = flag.String("db", "data/app.db", "path to the sqlite database (must match the running server's)")
	)
	flag.Parse()

	db, err := store.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: opening database at %q: %v\n", *dbPath, err)
		os.Exit(1)
	}
	defer db.Close()

	switch {
	case *list:
		runList(db)

	case *grant && *revoke:
		fmt.Fprintln(os.Stderr, "error: pass only one of -grant or -revoke, not both")
		os.Exit(1)

	case *grant:
		runSet(db, *username, true)

	case *revoke:
		runSet(db, *username, false)

	default:
		fmt.Fprintln(os.Stderr, "error: pass -grant, -revoke, or -list")
		flag.Usage()
		os.Exit(1)
	}
}

func runSet(db *store.DB, username string, trusted bool) {
	if username == "" {
		fmt.Fprintln(os.Stderr, "error: -user is required with -grant/-revoke")
		os.Exit(1)
	}

	if err := db.SetTrustedHTML(username, trusted); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	verb := "granted to"
	if !trusted {
		verb = "revoked from"
	}
	fmt.Printf("Trusted-HTML permission %s %q.\n", verb, username)
	fmt.Println("This takes effect immediately, including for that user's PAST top-level")
	fmt.Println("messages: trust is checked fresh every time a post page is rendered, not")
	fmt.Println("recorded per-message at the time it was written.")
}

func runList(db *store.DB) {
	usernames, err := db.ListUsernames()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if len(usernames) == 0 {
		fmt.Println("No users registered yet.")
		return
	}

	fmt.Println("USERNAME            TRUSTED-HTML")
	for _, u := range usernames {
		trusted := "no"
		if db.IsTrustedHTML(u) {
			trusted = "yes"
		}
		fmt.Printf("%-20s %s\n", u, trusted)
	}
}