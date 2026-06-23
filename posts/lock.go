package posts

import "sync"

// postLocks holds one *sync.Mutex per post ID, created on first use and
// kept for the life of the process. This gives load-modify-save
// sequences on a single post's meta.json atomicity without serializing
// unrelated posts against each other - editing post A and editing post B
// at the same time never blocks on each other, only two edits to the
// *same* post do.
//
// HOW TO EXTEND THIS LATER: any new function that does
// "LoadPost -> mutate -> SaveMeta" needs to go through withPostLock,
// the same way AddAssigned/SetTags do below - otherwise it reintroduces
// the same read-modify-write race this file exists to close. The lock
// only protects meta.json; thread.md/comments files don't need it since
// they're pure appends (see message.go's AppendMessage), which are
// already safe without locking.
var (
	postLocksMu sync.Mutex
	postLocks   = make(map[string]*sync.Mutex)
)

// lockFor returns the mutex for a given post ID, creating one on first
// use. postLocksMu guards the map itself (map writes aren't safe for
// concurrent use in Go), not the per-post mutex it returns.
func lockFor(postID string) *sync.Mutex {
	postLocksMu.Lock()
	defer postLocksMu.Unlock()

	m, ok := postLocks[postID]
	if !ok {
		m = &sync.Mutex{}
		postLocks[postID] = m
	}
	return m
}

// withPostLock runs fn while holding the lock for postID, guaranteeing
// no other goroutine is in the middle of its own load-modify-save
// sequence on the same post's meta.json at the same time. fn should do
// its own fresh LoadPost call inside the closure rather than trusting
// any Post value the caller loaded before acquiring the lock - that's
// what actually closes the race, not just serializing the writes.
func withPostLock(postID string, fn func() error) error {
	m := lockFor(postID)
	m.Lock()
	defer m.Unlock()
	return fn()
}
