package posts

import (
	"os"
	"strings"
)

// CommentThread is one comment under a post's main thread. The Head is
// the first message in the file (shown inline under the parent message);
// Replies are every message after that (shown only on the comment's own
// page). Anyone may add a reply, regardless of post permissions.
type CommentThread struct {
	ID      string
	RID     int // per-thread comment RID (c1, c2, ... within the post)
	MsgRID  int // per-message comment RID (c1, c2, ... under the parent message)
	Head    Message
	Replies []Message
}

// Comment-thread IDs encode which top-level message they were made
// under, as "<parentMessageID>_<uniqueSuffix>". This keeps the parent
// link visible directly from the filename, with no separate index file
// to keep in sync.
//
// HOW TO EXTEND THIS LATER: if you want richer parent linkage (e.g.
// comments-on-comments), give CommentThread its own JSON sidecar file
// instead of encoding the parent in the ID/filename.
const commentIDSep = "_"

// NewCommentID builds a comment-thread ID that records which top-level
// message it's attached to, plus a unique timestamp suffix.
func NewCommentID(parentMessageID string) string {
	return parentMessageID + commentIDSep + NewMessageID()
}

// ParentOf extracts the parent message ID a comment-thread ID was
// created under.
func ParentOf(commentID string) string {
	if i := strings.Index(commentID, commentIDSep); i != -1 {
		return commentID[:i]
	}
	return ""
}

// CreateComment starts a new comment-thread under parentMessageID with
// an initial head message, and returns the resulting CommentThread.
// threadCRID and msgCRID are the per-thread and per-message comment RIDs;
// pass 0 to skip RID assignment (for old content without RIDs).
func CreateComment(postID, parentMessageID, author, body string, threadCRID, msgCRID int) (CommentThread, error) {
	id := NewCommentID(parentMessageID)

	head, err := AppendMessage(CommentPath(postID, id), Message{
		Author: author,
		Body:   body,
		RID:    1, // first message in the comment thread
		CRID:   threadCRID,
		MCRID:  msgCRID,
	})
	if err != nil {
		return CommentThread{}, err
	}

	return CommentThread{ID: id, RID: threadCRID, MsgRID: msgCRID, Head: head}, nil
}

// AddReply appends a reply message to an existing comment-thread and
// returns the message as written (ID/Date filled in). Open to anyone -
// comment threads have no author/assigned restriction. replyRID is the
// message RID within the comment thread (pass 0 to skip).
func AddReply(postID, commentID, author, body string, replyRID int) (Message, error) {
	return AppendMessage(CommentPath(postID, commentID), Message{
		Author: author,
		Body:   body,
		RID:    replyRID,
	})
}

// LoadComment reads a single comment-thread (head + replies) by ID.
func LoadComment(postID, commentID string) (CommentThread, error) {
	msgs, err := LoadThread(CommentPath(postID, commentID))
	if err != nil {
		return CommentThread{}, err
	}
	if len(msgs) == 0 {
		return CommentThread{}, os.ErrNotExist
	}
	return CommentThread{
		ID:      commentID,
		RID:     msgs[0].CRID,
		MsgRID:  msgs[0].MCRID,
		Head:    msgs[0],
		Replies: msgs[1:],
	}, nil
}

// ListComments returns every comment-thread for a post, in directory
// listing order (lexicographic on most filesystems - since comment IDs
// are prefixed by their parent message's timestamp ID, this groups by
// parent and sorts oldest-first within each group).
func ListComments(postID string) ([]CommentThread, error) {
	dir := commentsDir(postID)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var out []CommentThread
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".md")
		ct, err := LoadComment(postID, id)
		if err != nil {
			continue
		}
		out = append(out, ct)
	}
	return out, nil
}

// CommentsByParent groups a post's comment-threads by which top-level
// message they were made under, for easy lookup when rendering thread.md
// (e.g. grouped[msg.ID] gives every comment under that message).
func CommentsByParent(postID string) (map[string][]CommentThread, error) {
	all, err := ListComments(postID)
	if err != nil {
		return nil, err
	}

	grouped := make(map[string][]CommentThread)
	for _, ct := range all {
		parent := ParentOf(ct.ID)
		grouped[parent] = append(grouped[parent], ct)
	}
	return grouped, nil
}
