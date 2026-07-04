package posts

import "fmt"

// RIDIndexer is the interface the posts package needs from the store
// to assign and index RIDs. Satisfied by *store.DB, but defined here
// to avoid an import cycle (posts must not import store).
type RIDIndexer interface {
	NextCounter(name string) (int, error)
	IndexRID(ridKey, postID, msgID, commentID, kind string) error
}

// AssignThreadRID gets the next global thread RID, indexes it, and
// returns the number. Called during CreatePost.
func AssignThreadRID(idx RIDIndexer, postID string) (int, error) {
	rid, err := idx.NextCounter("thread")
	if err != nil {
		return 0, err
	}

	key := fmt.Sprintf("t%d", rid)
	if err := idx.IndexRID(key, postID, "", "", "thread"); err != nil {
		return 0, err
	}
	return rid, nil
}

// NextMessageRID calculates the next message RID for a thread file
// by counting existing messages. Returns 1 for the first message.
func NextMessageRID(threadPath string) int {
	msgs, err := LoadThread(threadPath)
	if err != nil {
		return 1
	}
	return len(msgs) + 1
}

// IndexMessageRID records the RID mapping for a message in the DB.
// Best-effort: errors are silently ignored since the message is already
// written to disk.
func IndexMessageRID(idx RIDIndexer, postID string, threadRID int, msgID string, msgRID int) {
	if idx == nil || threadRID == 0 {
		return
	}
	key := fmt.Sprintf("t%d-m%d", threadRID, msgRID)
	_ = idx.IndexRID(key, postID, msgID, "", "message")
}

// NextCommentRIDs calculates both the per-thread and per-message
// comment RIDs by counting existing comments. Call this BEFORE creating
// the comment (before the file is written).
func NextCommentRIDs(postID, parentMsgID string) (threadCRID, msgCRID int) {
	allComments, _ := ListComments(postID)
	threadCRID = len(allComments) + 1

	msgCRID = 1
	for _, c := range allComments {
		if ParentOf(c.ID) == parentMsgID {
			msgCRID++
		}
	}
	return threadCRID, msgCRID
}

// IndexCommentRIDs records the RID mappings for a comment in the DB.
// Best-effort: errors are silently ignored.
func IndexCommentRIDs(idx RIDIndexer, postID, commentID string, threadRID, parentMsgRID, threadCRID, msgCRID int) {
	if idx == nil || threadRID == 0 {
		return
	}

	// Per-thread: t1-c3
	key := fmt.Sprintf("t%d-c%d", threadRID, threadCRID)
	_ = idx.IndexRID(key, postID, "", commentID, "comment")

	// Per-message: t1-m2-c1
	if parentMsgRID > 0 {
		key = fmt.Sprintf("t%d-m%d-c%d", threadRID, parentMsgRID, msgCRID)
		_ = idx.IndexRID(key, postID, "", commentID, "comment")
	}
}
