package live

import (
	"fmt"
	"net/http"
	"time"
)

// ServeSSE writes the SSE headers, subscribes to topic, and streams
// events to w until the client disconnects (request context canceled)
// or the server shuts down. Call this directly from a route handler:
//
//	r.Get("/post/{id}/events", func(w http.ResponseWriter, r *http.Request) {
//	    live.ServeSSE(w, r, broker, live.PostTopic(chi.URLParam(r, "id")))
//	})
//
// Each Event is written as "event: <name>\ndata: <json>\n\n" - the
// json-encoded EventData is always a single line (json.Marshal escapes
// any newlines inside the HTML as "\n" within the string), so no
// multi-line "data:" handling is needed even though the HTML payload
// itself spans multiple lines once decoded client-side.
func ServeSSE(w http.ResponseWriter, r *http.Request, broker *Broker, topic string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, unsubscribe := broker.Subscribe(topic)
	defer unsubscribe()

	// Periodic comment keeps the connection alive through proxies/load
	// balancers that close idle connections, and also lets us notice a
	// dead client promptly via the write error below rather than only
	// finding out next time something is actually published.
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			// client disconnected (closed tab, navigated away, etc.)
			return

		case ev := <-ch:
			data, err := encodeData(ev.Data)
			if err != nil {
				continue // skip a malformed event rather than killing the whole connection
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Name, data); err != nil {
				return
			}
			flusher.Flush()

		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
