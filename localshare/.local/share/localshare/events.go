package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	headerClientID = "X-Client-ID"
	actionUploaded = "uploaded"
	actionDeleted  = "deleted"
	actionCreated  = "created"
)

type changeEvent struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	Client string `json:"client,omitempty"`
}

type eventHub struct {
	mu   sync.Mutex
	subs map[chan changeEvent]struct{}
}

func newEventHub() *eventHub {
	return &eventHub{subs: make(map[chan changeEvent]struct{})}
}

func (h *eventHub) subscribe() chan changeEvent {
	ch := make(chan changeEvent, 16)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *eventHub) unsubscribe(ch chan changeEvent) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *eventHub) publish(ev changeEvent) {
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	h.mu.Unlock()
}

func (s *Server) publishChange(r *http.Request, action, rel string) {
	s.events.publish(changeEvent{
		Action: action,
		Path:   rel,
		Client: r.Header.Get(headerClientID),
	})
}

// handleEvents streams folder changes to connected browser pages.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "Streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := s.events.subscribe()
	defer s.events.unsubscribe(ch)
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.stop:
			return
		case ev := <-ch:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: change\ndata: %s\n\n", data)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
