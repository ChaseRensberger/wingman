package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/chaserensberger/wingman/api"
)

type clientEvents struct {
	mu   sync.Mutex
	subs map[chan api.ClientEvent]string
}

func (b *clientEvents) subscribe(client string) (<-chan api.ClientEvent, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subs == nil {
		b.subs = make(map[chan api.ClientEvent]string)
	}
	ch := make(chan api.ClientEvent, 64)
	b.subs[ch] = client
	return ch, func() {
		b.mu.Lock()
		delete(b.subs, ch)
		b.mu.Unlock()
	}
}

func (b *clientEvents) notify(client, kind, id string) {
	if client == "" {
		return
	}
	b.publish(client, api.ClientEvent{Type: kind, ID: id})
}

func (b *clientEvents) shared(kind string) {
	b.publish("", api.ClientEvent{Type: kind})
}

func (b *clientEvents) publish(client string, change api.ClientEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch, owner := range b.subs {
		if client != "" && owner != client {
			continue
		}
		select {
		case ch <- change:
		default:
			delete(b.subs, ch)
			close(ch)
		}
	}
}

func (b *clientEvents) session(client, id, kind string) {
	switch api.SessionEventType(kind) {
	case api.SessionEventRunQueued, api.SessionEventRunStarted, api.SessionEventRunCompleted, api.SessionEventRunAborted, api.SessionEventRunFailed, api.SessionEventRunInput, api.SessionEventRunCompletion:
		b.notify(client, "session.status", id)
	case api.SessionEventPermissionRequested:
		b.notify(client, "permission.requested", id)
	case api.SessionEventPermissionResolved:
		b.notify(client, "permission.resolved", id)
	case api.SessionEventQuestionPending:
		b.notify(client, "question.pending", id)
	case api.SessionEventQuestionAnswered, api.SessionEventQuestionCancelled, api.SessionEventQuestionDismissed:
		b.notify(client, "question.resolved", id)
	}
}

func (s *Server) handleClientEvents(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	client, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	done := s.trackInflight()
	defer done()
	events, unsubscribe := s.changes.subscribe(client)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(event api.ClientEvent) error {
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		defer controller.SetWriteDeadline(time.Time{})
		frame := ": heartbeat\n\n"
		if event.Type != "" {
			data, err := json.Marshal(event)
			if err != nil {
				return err
			}
			frame = fmt.Sprintf("event: %s\ndata: %s\n\n", event.Type, data)
		}
		if _, err := fmt.Fprint(w, frame); err != nil {
			return err
		}
		return controller.Flush()
	}
	if write(api.ClientEvent{Type: "sync.ready"}) != nil {
		return
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-s.ShutdownCtx().Done():
			return
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if write(api.ClientEvent{}) != nil {
				return
			}
		case event, ok := <-events:
			if !ok || write(event) != nil {
				return
			}
		}
	}
}
