package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/store"
	"github.com/chaserensberger/wingman/store/memory"
)

func TestClientEvents(t *testing.T) {
	s, data, session := testEventServer(t)
	defer s.Close(t.Context())
	other, err := data.CreateClientWithID("cli_other", "Other")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rec := newStreamRecorder(0)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/events", nil))
	}()
	awaitEvent(t, rec, "sync.ready")
	s.changes.notify(other.ID, "session.deleted", "private")
	for _, kind := range []string{"session.text.delta", "session.run.started", "session.permission.requested", "session.question.pending"} {
		s.events.publish(store.SessionEvent{SessionID: session.ID, Type: kind, DataJSON: []byte(`{"secret":true}`)})
	}
	post := func(path string, body any, code int) []byte {
		res := httptest.NewRecorder()
		s.ServeHTTP(res, jsonRequest(http.MethodPost, path, body))
		if res.Code != code {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body)
		}
		return res.Body.Bytes()
	}
	var created api.Session
	if err := json.Unmarshal(post("/sessions", map[string]string{"title": "hidden"}, 201), &created); err != nil {
		t.Fatal(err)
	}
	post("/sessions/"+created.ID+"/rename", map[string]any{"title": "renamed", "expected_version": 1}, 200)
	res := httptest.NewRecorder()
	s.ServeHTTP(res, httptest.NewRequest("DELETE", "/sessions/"+created.ID+"?expected_version=2", nil))
	if res.Code != 200 {
		t.Fatal(res.Body)
	}
	post("/projects", map[string]string{"name": "hidden"}, 201)
	s.changes.shared("provider.updated")
	awaitEvent(t, rec, "provider.updated")
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stream did not close")
	}
	for _, want := range []string{"session.created", "session.updated", "session.deleted", "session.status", "permission.requested", "question.pending", "project.created", created.ID, session.ID} {
		if !strings.Contains(rec.String(), want) {
			t.Errorf("missing %s: %s", want, rec.String())
		}
	}
	for _, excluded := range []string{"secret", "private", "hidden", "renamed", "session.text.delta"} {
		if strings.Contains(rec.String(), excluded) {
			t.Errorf("unexpected %s in %s", excluded, rec.String())
		}
	}
}

func TestClientEventsAuthentication(t *testing.T) {
	s := New(Config{Store: memory.NewStore(), Password: "secret"})
	defer s.Close(t.Context())
	for _, code := range []int{401, 400} {
		req := httptest.NewRequest("GET", "/events", nil)
		req.Header.Set("X-Wingman-Client", "cli_unknown")
		if code == 400 {
			req.SetBasicAuth("wingman", "secret")
		}
		res := httptest.NewRecorder()
		s.ServeHTTP(res, req)
		if res.Code != code {
			t.Errorf("status %d, want %d", res.Code, code)
		}
	}
}

func TestClientEventsSlowSubscriber(t *testing.T) {
	var bus clientEvents
	slow, stop := bus.subscribe("client")
	defer stop()
	fast, finish := bus.subscribe("client")
	defer finish()
	for range cap(slow) + 1 {
		bus.notify("client", "session.status", "id")
		if event := <-fast; event.ID != "id" {
			t.Fatal(event)
		}
	}
	for range cap(slow) {
		<-slow
	}
	select {
	case _, ok := <-slow:
		if ok {
			t.Fatal("overflowed subscription still active")
		}
	default:
		t.Fatal("client cannot detect missed events")
	}
}
