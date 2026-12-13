package route

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/chaserensberger/wingman/models"
	"github.com/coder/websocket"
)

type ResponsesSocket struct{}
type socketKey struct{}
type socketSession struct {
	mu         sync.Mutex
	key        [32]byte
	idle       *websocket.Conn
	checkpoint socketCheckpoint
	closed     bool
}

func WithResponsesSession(ctx context.Context) (context.Context, func()) {
	s := &socketSession{}
	return context.WithValue(ctx, socketKey{}, s), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closed = true
		if s.idle != nil {
			s.idle.CloseNow()
			s.idle = nil
		}
	}
}

type socketBody struct {
	ctx         context.Context
	conn        *websocket.Conn
	session     *socketSession
	key         [32]byte
	data        bytes.Buffer
	done        bool
	created     bool
	reusable    bool
	incremental bool
	reused      bool
	id          string
	checkpoint  socketCheckpoint
	full        []byte
	dial        func() (*websocket.Conn, error)
}

type socketCheckpoint struct {
	id    string
	count int
	hash  [32]byte
}

func socketHash(body map[string]any, input []any) [32]byte {
	settings := Overlay(body, map[string]any{"input": input})
	if _, set := settings["max_output_tokens"]; set {
		settings["max_output_tokens"] = true
	}
	data, _ := json.Marshal(settings)
	return sha256.Sum256(data)
}

func (b *socketBody) accept(m *Model, prepared *models.PreparedRequest, msg *models.Message) {
	if !b.done || b.session == nil {
		return
	}
	b.reusable = true
	if b.id == "" || prepared.Body["previous_response_id"] != nil || (msg.FinishReason != models.FinishReasonStop && msg.FinishReason != models.FinishReasonToolCalls) {
		return
	}
	input, ok := prepared.Body["input"].([]any)
	if !ok {
		return
	}
	body, err := m.Route.Protocol.Body(m.Info_, models.Request{Messages: []models.Message{*msg}})
	if err != nil {
		return
	}
	output, ok := body["input"].([]any)
	if !ok || len(output) == 0 {
		return
	}
	history := append(input[:len(input):len(input)], output...)
	b.checkpoint = socketCheckpoint{id: b.id, count: len(history), hash: socketHash(prepared.Body, history)}
}

func (b *socketBody) reconnect() error {
	b.conn.CloseNow()
	b.incremental, b.reused = false, false
	conn, err := b.dial()
	if err != nil {
		return err
	}
	b.conn = conn
	return conn.Write(b.ctx, websocket.MessageText, b.full)
}

func staleResponse(raw json.RawMessage) bool {
	var e struct {
		Code                 any
		Message, Param, Type string
	}
	if json.Unmarshal(raw, &e) != nil {
		return false
	}
	return e.Code == "previous_response_not_found" || e.Param == "previous_response_id" ||
		e.Type == "invalid_request_error" && strings.Contains(e.Message, "previous_response_id")
}

func (b *socketBody) Read(dst []byte) (int, error) {
	if b.data.Len() > 0 {
		return b.data.Read(dst)
	}
	if b.done {
		return 0, io.EOF
	}
	for {
		kind, data, err := b.conn.Read(b.ctx)
		if err != nil {
			if b.reused && !b.created && b.ctx.Err() == nil && websocket.CloseStatus(err) != -1 {
				if err := b.reconnect(); err != nil {
					return 0, err
				}
				continue
			}
			return 0, err
		}
		if kind != websocket.MessageText {
			return 0, fmt.Errorf("expected Responses text frame")
		}
		var event struct {
			Type       string
			ResponseID string `json:"response_id"`
			Response   struct {
				ID    string
				Error json.RawMessage
			}
			Error json.RawMessage
		}
		if err := json.Unmarshal(data, &event); err != nil {
			return 0, err
		}
		if event.Type == "" && len(event.Error) > 0 && string(event.Error) != "null" {
			event.Type = "error"
		}
		switch event.Type {
		case "error", "response.failed":
			if b.incremental && !b.created && (staleResponse(event.Error) || staleResponse(event.Response.Error)) {
				b.incremental, b.reused = false, false
				if err := b.conn.Write(b.ctx, websocket.MessageText, b.full); err != nil {
					return 0, err
				}
				continue
			}
			b.done = true
		case "response.created":
			if b.created {
				return 0, fmt.Errorf("duplicate response.created")
			}
			b.created, b.id = true, event.Response.ID
			if b.id == "" {
				b.id = event.ResponseID
			}
		default:
			if !strings.HasPrefix(event.Type, "response.") {
				if event.Type == "session.closed" {
					return 0, fmt.Errorf("Responses session ended")
				}
				continue
			}
			if !b.created {
				return 0, fmt.Errorf("received %s before response.created", event.Type)
			}
			if event.Type == "response.cancelled" {
				return 0, fmt.Errorf("Responses request cancelled")
			}
			b.done = event.Type == "response.completed" || event.Type == "response.incomplete"
		}
		for _, id := range []string{event.ResponseID, event.Response.ID} {
			if id != "" && b.id != "" && id != b.id {
				return 0, fmt.Errorf("Responses response ID changed")
			}
		}
		if b.done && (event.Type != "response.completed" || event.Response.ID == "") {
			b.id = ""
		}
		for _, line := range bytes.Split(data, []byte("\n")) {
			b.data.WriteString("data: ")
			b.data.Write(line)
			b.data.WriteByte('\n')
		}
		b.data.WriteByte('\n')
		return b.data.Read(dst)
	}
}

func (b *socketBody) Close() error {
	if b.session != nil && b.reusable && b.ctx.Err() == nil {
		s := b.session
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.closed && s.idle == nil {
			s.key, s.idle, s.checkpoint = b.key, b.conn, b.checkpoint
			b.reusable = false
			b.conn = nil
			return nil
		}
	}
	if b.conn != nil {
		return b.conn.CloseNow()
	}
	return nil
}

func (ResponsesSocket) Open(ctx context.Context, r Route, p *models.PreparedRequest) (*http.Response, error) {
	if hooks, _ := ctx.Value(httpHooksKey{}).(HTTPHooks); hooks.Request != nil || hooks.Response != nil {
		return HTTP{}.Open(ctx, r, p)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return nil, transportError(p.Model.Provider, err)
	}
	for k, v := range p.Headers {
		req.Header.Set(k, v)
	}
	if err := r.Apply(req); err != nil {
		return nil, &models.ProviderError{Provider: p.Model.Provider, Category: models.ErrorAuthentication, Message: "provider authentication failed", Cause: err}
	}
	payload := Overlay(p.Body, map[string]any{"type": "response.create"})
	for _, key := range []string{"stream", "stream_options", "background"} {
		delete(payload, key)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, &models.ProviderError{Provider: p.Model.Provider, Category: models.ErrorInvalidRequest, Message: "invalid Responses request", Cause: err}
	}
	headers, _ := json.Marshal(req.Header)
	key := sha256.Sum256(append([]byte(p.URL+"\n"), headers...))
	s, _ := ctx.Value(socketKey{}).(*socketSession)
	b := &socketBody{ctx: ctx, session: s, key: key, full: data}
	var saved socketCheckpoint
	if s != nil {
		s.mu.Lock()
		if s.idle != nil {
			if s.key == key {
				b.conn, saved, b.reused = s.idle, s.checkpoint, true
			} else {
				s.idle.CloseNow()
			}
			s.idle = nil
		}
		s.mu.Unlock()
	}
	b.dial = func() (*websocket.Conn, error) {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		conn, _, err := websocket.Dial(ctx, p.URL, &websocket.DialOptions{HTTPHeader: req.Header, HTTPClient: client})
		if err != nil {
			return nil, err
		}
		conn.SetReadLimit(1024 * 1024)
		return conn, nil
	}
	if b.conn == nil {
		b.conn, err = b.dial()
		if err != nil {
			if ctx.Err() != nil {
				return nil, transportError(p.Model.Provider, ctx.Err())
			}
			return HTTP{}.Open(ctx, r, p)
		}
	} else if input, ok := p.Body["input"].([]any); ok && saved.id != "" && len(input) > saved.count && p.Body["previous_response_id"] == nil && socketHash(p.Body, input[:saved.count]) == saved.hash {
		payload["input"] = input[saved.count:]
		payload["previous_response_id"] = saved.id
		data, err = json.Marshal(payload)
		if err != nil {
			b.Close()
			return nil, err
		}
		b.incremental = true
	}
	err = b.conn.Write(ctx, websocket.MessageText, data)
	if err != nil && b.reused && ctx.Err() == nil {
		err = b.reconnect()
	}
	if err != nil {
		b.Close()
		return nil, transportError(p.Model.Provider, err)
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: req, Body: b}, nil
}
