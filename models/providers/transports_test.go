package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream"
	"github.com/chaserensberger/wingman/models"
	provider "github.com/chaserensberger/wingman/models/providers"
	"github.com/chaserensberger/wingman/models/route"
	"github.com/coder/websocket"
)

func TestBedrockStreamExceptions(t *testing.T) {
	for _, tc := range []struct {
		event    string
		category models.ErrorCategory
		retry    bool
	}{
		{"validationException", models.ErrorInvalidRequest, false},
		{"throttlingException", models.ErrorRateLimit, true},
		{"internalServerException", models.ErrorUnavailable, true},
	} {
		t.Run(tc.event, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				msg := eventstream.Message{Payload: []byte(`{"message":"plain message"}`)}
				msg.Headers.Set(":message-type", eventstream.StringValue("exception"))
				msg.Headers.Set(":exception-type", eventstream.StringValue(tc.event))
				if err := eventstream.NewEncoder().Encode(w, msg); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			_, err := provider.NewClient(map[string]string{"wire": "key"}).Generate(t.Context(), models.Request{Model: models.ModelRef{Provider: "wire", ID: "test", BaseURL: server.URL, API: models.APIBedrockConverse}, Messages: []models.Message{models.NewUserText("hi")}})
			var failure *models.ProviderError
			if !errors.As(err, &failure) || failure.Category != tc.category || failure.Retryable != tc.retry || failure.Diagnostic.Event != tc.event {
				t.Fatalf("%+v", failure)
			}
		})
	}
}

func TestGeminiCheckpointRecovery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		switch calls.Add(1) {
		case 1:
			w.Write([]byte(`data: {"candidates":[{"content":{"parts":[{"text":"one"}]},"continuationToken":"first"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1}}` + "\n\n"))
		case 2:
			if body["continuationToken"] != "first" || body["contents"] == nil {
				t.Error(body)
			}
			w.Write([]byte(`data: {"candidates":[{"finishReason":"CONTINUATION","continuationToken":"second"}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":2}}` + "\n\n"))
		case 3:
			if body["continuationToken"] != "second" {
				t.Error(body)
			}
			w.Write([]byte(`data: {"candidates":[{"content":{"parts":[{"text":" two"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":13,"candidatesTokenCount":3}}` + "\n\n"))
		default:
			t.Error("extra hop")
		}
	}))
	defer server.Close()
	msg, err := provider.NewClient(nil).Generate(t.Context(), models.Request{Model: models.ModelRef{Provider: "wire", ID: "test", BaseURL: server.URL, API: models.APIGeminiGenerate}, Messages: []models.Message{models.NewUserText("hi")}})
	if err != nil || len(msg.Content) != 1 || msg.Content[0].(models.TextPart).Text != "one two" || msg.Usage.TotalTokens != 16 {
		t.Fatal(msg, err)
	}
}

func TestSocketContinuationRecovery(t *testing.T) {
	for _, scenario := range []string{"reject", "reconnect", "rewrite", "add limit", "remove limit", "change limit", "mismatch", "out of order", "cancel", "fallback"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			ctx, closeSession := route.WithResponsesSession(ctx)
			defer closeSession()
			var sends atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if scenario == "fallback" {
					if r.Method == "GET" {
						http.Error(w, "unsupported", 405)
						return
					}
					w.Write([]byte("data: {\"type\":\"response.completed\"}\n\n"))
					return
				}
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.CloseNow()
				write := func(s string) { conn.Write(r.Context(), websocket.MessageText, []byte(s)) }
				for {
					_, data, err := conn.Read(r.Context())
					if err != nil {
						return
					}
					var req struct {
						Previous string `json:"previous_response_id"`
						Input    []any
					}
					if err := json.Unmarshal(data, &req); err != nil {
						t.Error(err)
						return
					}
					n := sends.Add(1)
					if n == 2 && scenario == "reject" {
						if req.Previous != "r1" || len(req.Input) != 1 {
							t.Errorf("not incremental: %s", data)
						}
						write(`{"type":"error","error":{"code":"previous_response_not_found"}}`)
						continue
					}
					if n == 2 && scenario == "change limit" {
						if req.Previous != "r1" || len(req.Input) != 1 || !strings.Contains(string(data), `"max_output_tokens":256`) {
							t.Errorf("expected incremental request with updated limit: %s", data)
						}
					} else if n > 1 && (req.Previous != "" || len(req.Input) != 3) {
						t.Errorf("expected full replay: %s", data)
					}
					if scenario == "cancel" {
						cancel()
						return
					}
					write(`{"type":"keepalive"}`)
					if scenario != "out of order" {
						write(`{"type":"response.created","response":{"id":"r1"}}`)
					}
					write(`{"type":"response.output_text.delta","item_id":"m","delta":"ok"}`)
					if scenario == "mismatch" {
						write(`{"type":"response.completed","response":{"id":"wrong"}}`)
						return
					}
					write(`{"type":"response.completed","response":{"id":"r1"}}`)
					if scenario == "reconnect" {
						conn.Close(websocket.StatusNormalClosure, "done")
						return
					}
				}
			}))
			defer server.Close()
			reg, err := provider.NewRegistry(map[string]provider.ProviderConfig{"wire": {Options: provider.ProviderOptions{BaseURL: server.URL, Transport: "websocket"}, Models: map[string]models.ModelInfo{"test": {API: models.APIOpenAIResponses}}}})
			if err != nil {
				t.Fatal(err)
			}
			client := reg.NewClient(map[string]string{"wire": "key"})
			req := models.Request{Model: models.ModelRef{Provider: "wire", ID: "test"}, Messages: []models.Message{models.NewUserText("hi")}}
			if scenario == "remove limit" || scenario == "change limit" {
				req.MaxOutputTokens = 128
			}
			first, err := client.Generate(ctx, req)
			switch scenario {
			case "out of order", "mismatch", "cancel":
				if err == nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
					t.Fatal("expected immediate failure", err)
				}
				return
			case "fallback":
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "rewrite" {
				req.Messages[0] = models.NewUserText("changed")
			}
			req.MaxOutputTokens = 0
			if scenario == "add limit" || scenario == "change limit" {
				req.MaxOutputTokens = 256
			}
			req.Messages = append(req.Messages, *first, models.NewUserText("next"))
			if _, err := client.Generate(ctx, req); err != nil {
				t.Fatal(err)
			}
			if scenario == "reject" && sends.Load() != 3 {
				t.Fatal(sends.Load())
			}
		})
	}
}

func TestBedrockConverseStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/model/test/converse-stream" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != nil || body["inferenceConfig"] == nil || body["toolConfig"] == nil {
			t.Errorf("bad request: %v %v", body, err)
		}
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		encoder := eventstream.NewEncoder()
		for _, f := range []route.Frame{
			{Event: "messageStart", Data: `{"role":"assistant"}`},
			{Event: "contentBlockStart", Data: `{"contentBlockIndex":0,"start":{"toolUse":{"toolUseId":"abc","name":"lookup"}}}`},
			{Event: "contentBlockDelta", Data: `{"contentBlockIndex":0,"delta":{"toolUse":{"input":"{\"id\":"}}}`},
			{Event: "contentBlockDelta", Data: `{"contentBlockIndex":0,"delta":{"toolUse":{"input":"42}"}}}`},
			{Event: "contentBlockStop", Data: `{"contentBlockIndex":0}`},
			{Event: "messageStop", Data: `{"stopReason":"tool_use"}`},
			{Event: "metadata", Data: `{"usage":{"inputTokens":2,"cacheReadInputTokens":7,"outputTokens":5,"totalTokens":14}}`},
		} {
			msg := eventstream.Message{Payload: []byte(f.Data)}
			msg.Headers.Set(":message-type", eventstream.StringValue("event"))
			msg.Headers.Set(":event-type", eventstream.StringValue(f.Event))
			if err := encoder.Encode(w, msg); err != nil {
				t.Error(err)
				return
			}
		}
	}))
	defer server.Close()
	client := provider.NewClient(map[string]string{"wire": "key"})
	msg, err := client.Generate(t.Context(), models.Request{Model: models.ModelRef{Provider: "wire", ID: "test", BaseURL: server.URL, API: models.APIBedrockConverse}, Generation: models.Generation{MaxTokens: 128}, Tools: []models.ToolDef{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}}, Messages: []models.Message{models.NewUserText("find")}})
	if err != nil {
		t.Fatal(err)
	}
	if msg.FinishReason != models.FinishReasonToolCalls || msg.Usage.InputTokens != 9 || msg.Usage.TotalTokens != 14 || msg.Content[0].(models.ToolCallPart).Input["id"] != float64(42) {
		t.Fatal(msg)
	}
}

func TestBedrockSigning(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "example")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "example")
	t.Setenv("AWS_PROFILE", "")
	req, err := http.NewRequestWithContext(t.Context(), "POST", "https://bedrock-runtime.us-west-2.amazonaws.com/model/test/converse-stream", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if err := route.BedrockAuth().Apply(req); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(req.Header.Get("Authorization"), "/us-west-2/bedrock/aws4_request") {
		t.Fatal("incorrect signing scope")
	}
}

func TestInteractionRecoveryPreservesOpenThought(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Write([]byte(`data: {"event_type":"step.start","index":0,"step":{"type":"thought"}}

data: {"event_type":"step.delta","index":0,"delta":{"type":"thought_signature","signature":"signed"}}

data: {"event_type":"interaction.status_update","status":"in_progress","continuation_token":"resume"}

`))
			return
		}
		w.Write([]byte(`data: {"event_type":"step.start","index":0,"step":{"type":"model_output","content":[{"type":"text","text":"answer"}]}}

data: {"event_type":"interaction.completed","interaction":{"status":"completed"}}

`))
	}))
	defer server.Close()
	client := provider.NewClient(nil)
	req := models.Request{Model: models.ModelRef{Provider: "wire", ID: "test", BaseURL: server.URL, API: models.APIGoogleInteractions}, Messages: []models.Message{models.NewUserText("hi")}}
	stream, err := client.Stream(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	ended := false
	for event := range stream.Iter() {
		switch p := event.(type) {
		case models.ReasoningEndPart:
			ended = p.Encrypted == "signed"
		case models.TextStartPart:
			if !ended {
				t.Error("resumed before closing signed thought")
			}
		}
	}
	msg, err := stream.Final()
	if err != nil || !ended || calls.Load() != 2 {
		t.Fatal(msg, err)
	}
	req.Messages = append(req.Messages, *msg, models.NewUserText("next"))
	prepared, err := client.Prepare(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if thought := prepared.Body["input"].([]any)[1].(map[string]any); thought["signature"] != "signed" {
		t.Fatal(thought)
	}
}

func TestInteractionContinuation(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		var frames []string
		switch calls.Add(1) {
		case 1:
			frames = []string{
				`{"event_type":"step.start","index":0,"step":{"type":"model_output","content":[{"type":"text","text":"first"}]}}`,
				`{"event_type":"step.stop","index":0}`,
				`{"event_type":"interaction.completed","interaction":{"id":"id1","status":"requires_continuation","continuation_token":"token1","usage":{"total_input_tokens":10,"total_output_tokens":2}}}`,
			}
		case 2:
			if body["continuation_token"] != "token1" || body["input"] == nil || body["store"] != false {
				t.Error("bad continuation request")
			}
			frames = []string{
				`{"event_type":"step.start","index":0,"step":{"type":"model_output"}}`,
				`{"event_type":"step.delta","index":0,"delta":{"type":"text","text":"second"}}`,
				`{"event_type":"step.stop","index":0}`,
				`{"event_type":"interaction.completed","interaction":{"status":"completed","usage":{"total_input_tokens":12,"total_output_tokens":3}}}`,
			}
		default:
			t.Error("extra continuation")
		}
		for _, frame := range frames {
			w.Write([]byte("data: " + frame + "\n\n"))
		}
	}))
	defer server.Close()
	msg, err := provider.NewClient(nil).Generate(t.Context(), models.Request{Model: models.ModelRef{Provider: "wire", ID: "test", BaseURL: server.URL, API: models.APIGoogleInteractions}, Messages: []models.Message{models.NewUserText("hello")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.Content) != 2 || msg.Content[1].(models.TextPart).Text != "second" || msg.Usage.TotalTokens != 15 {
		t.Fatal(msg)
	}
}

func TestResponsesSocketSessionAndHTTPHooks(t *testing.T) {
	var sockets, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer key" {
			t.Error("bad endpoint or auth")
		}
		if r.Method == "POST" {
			posts.Add(1)
			w.Write([]byte("data: {\"type\":\"response.completed\"}\n\n"))
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		sockets.Add(1)
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var body map[string]any
			if json.Unmarshal(data, &body) != nil || body["type"] != "response.create" || body["stream"] != nil || body["input"] == nil {
				t.Errorf("bad socket payload %s", data)
			}
			for _, f := range []string{`{"type":"response.created","response":{"id":"r"}}`, `{"type":"response.output_text.delta","item_id":"m","delta":"hello"}`, `{"type":"response.completed","response":{"id":"r"}}`} {
				if err := conn.Write(r.Context(), websocket.MessageText, []byte(f)); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}))
	defer server.Close()
	registry, err := provider.NewRegistry(map[string]provider.ProviderConfig{"socket": {Options: provider.ProviderOptions{BaseURL: server.URL, Transport: "websocket"}, Models: map[string]models.ModelInfo{"test": {API: models.APIOpenAIResponses}}}})
	if err != nil {
		t.Fatal(err)
	}
	client := registry.NewClient(map[string]string{"socket": "key"})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx, closeSession := route.WithResponsesSession(ctx)
	defer closeSession()
	req := models.Request{Model: models.ModelRef{Provider: "socket", ID: "test"}, Messages: []models.Message{models.NewUserText("hi")}}
	for range 2 {
		msg, err := client.Generate(ctx, req)
		if err != nil || len(msg.Content) != 1 || msg.Content[0].(models.TextPart).Text != "hello" {
			t.Fatalf("response %v %v", msg, err)
		}
	}
	ctx = route.WithHTTPHooks(ctx, route.HTTPHooks{Request: func(_ context.Context, _ models.ModelRef, r *http.Request) (*http.Request, error) { return r, nil }})
	if _, err := client.Generate(ctx, req); err != nil {
		t.Fatal(err)
	}
	if sockets.Load() != 1 || posts.Load() != 1 {
		t.Fatalf("sockets %d, posts %d", sockets.Load(), posts.Load())
	}
}
