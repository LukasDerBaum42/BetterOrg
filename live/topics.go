package live

// Topic names are plain strings, built only through these functions so
// every publisher and subscriber agrees on the exact format - changing
// the scheme later (e.g. adding a separator-safe encoding) only means
// editing this file.

// HomeTopic is the topic for the homepage post list: new posts publish
// here so anyone with "/" open sees new cards appear without reloading.
func HomeTopic() string {
	return "home"
}

// PostTopic is the topic for a post's main page: new top-level messages
// AND new comment threads both publish here, since both show up inline
// on the post page.
func PostTopic(postID string) string {
	return "post:" + postID
}

// CommentTopic is the topic for a single comment-thread's own page: new
// replies within that thread publish here.
func CommentTopic(postID, commentID string) string {
	return "comment:" + postID + ":" + commentID
}
