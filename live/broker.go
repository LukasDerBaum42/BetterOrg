// Package live implements a minimal Server-Sent Events (SSE) broker so
// connected browsers find out about new messages/comments/replies/posts
// without polling. Each event carries pre-rendered HTML plus where to
// insert it (see Event below) - the server does all rendering through
// the normal templ components, the client just drops the HTML into the
// DOM (see static/live.js). Nothing is duplicated client-side; the
// browser never re-implements markdown/ref rendering.
package live

import (
	"encoding/json"
	"sync"
)

// Event is one SSE message. Name becomes the SSE "event:" field (so
// client-side JS can addEventListener for a specific type rather than
// the generic "message" event); Data is marshaled to JSON for the
// "data:" field.
type Event struct {
	Name string
	Data EventData
}

// EventData is what the client receives and acts on: a blob of
// server-rendered HTML, a CSS selector for where it goes, and how to
// place it there. See static/live.js for the insertion logic that reads
// these three fields.
//
// HOW TO EXTEND THIS LATER: if some future event needs to do something
// other than insert HTML (e.g. "remove this element," "update this
// post's preview text"), add a new field here or a new struct - keep
// each event's shape simple and specific to what the client actually
// needs to do with it.
type EventData struct {
	HTML           string `json:"html"`
	TargetSelector string `json:"targetSelector"`
	Action         string `json:"action"` // "append", "prepend", "before", or "append-comment"
}

// Broker tracks subscribers per topic (a topic is just a string key -
// see topics.go for the keys this app uses) and lets callers publish an
// event to every subscriber of a topic at once.
type Broker struct {
	mu   sync.Mutex
	subs map[string]map[chan Event]struct{} // topic -> set of subscriber channels
}

// NewBroker creates an empty Broker. One Broker is shared for the whole
// process (see main.go) - topics keep different posts/comments from
// seeing each other's events, so one shared Broker is simpler than one
// per post with no real downside.
func NewBroker() *Broker {
	return &Broker{subs: make(map[string]map[chan Event]struct{})}
}

// Subscribe registers a new listener for topic and returns a channel
// that receives every Event published to topic from now on. The
// returned func must be called when the subscriber disconnects
// (typically via defer in the SSE handler) to remove it and avoid
// leaking channels/goroutines forever.
func (b *Broker) Subscribe(topic string) (ch chan Event, unsubscribe func()) {
	ch = make(chan Event, 4) // small buffer: a slow client missing an event just means it's stale until next reload, not a deadlock

	b.mu.Lock()
	if b.subs[topic] == nil {
		b.subs[topic] = make(map[chan Event]struct{})
	}
	b.subs[topic][ch] = struct{}{}
	b.mu.Unlock()

	unsubscribe = func() {
		b.mu.Lock()
		delete(b.subs[topic], ch)
		if len(b.subs[topic]) == 0 {
			delete(b.subs, topic)
		}
		b.mu.Unlock()
	}

	return ch, unsubscribe
}

// Publish sends ev to every current subscriber of topic. Callers that
// aren't ready to receive (slow/stuck) are skipped rather than blocking
// the publisher - see the buffered channel + non-blocking send below.
func (b *Broker) Publish(topic string, ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for ch := range b.subs[topic] {
		select {
		case ch <- ev:
		default:
			// subscriber's buffer is full - drop this event for them
			// rather than block every other subscriber on one slow client.
		}
	}
}

// encodeData marshals an EventData to JSON for the SSE wire format. Used
// by ServeSSE in sse.go.
func encodeData(d EventData) (string, error) {
	b, err := json.Marshal(d)
	return string(b), err
}