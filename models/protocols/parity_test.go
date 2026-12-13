package protocols

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

func TestBedrockReplayConstraints(t *testing.T) {
	info := models.ModelInfo{Provider: "aws", API: models.APIBedrockConverse, ID: "us.mistral.pixtral-large-2502-v1:0"}
	origin := &models.MessageOrigin{Provider: info.Provider, API: info.API, ModelID: info.ID}
	input := map[string]any{"items": []any{map[string]any{"": "invalid", "key": "value"}}}
	request := models.Request{Messages: []models.Message{
		{Role: models.RoleAssistant, Origin: origin, Content: models.Content{
			models.ReasoningPart{Reasoning: "unsigned"},
			models.ToolCallPart{CallID: "a", Name: "browser.open", Input: input},
			models.ToolCallPart{CallID: "w00000001", Name: "read"},
		}},
		{Role: models.RoleTool, Content: models.Content{models.ToolResultPart{CallID: "w00000001"}, models.ToolResultPart{CallID: "a"}}},
	}}
	before := encodeJSON(request)
	body, err := (Bedrock{}).Body(info, request)
	if err != nil {
		t.Fatal(err)
	}
	wire := encodeJSON(body)
	if strings.Count(wire, "w00000002") != 2 || strings.Count(wire, "w00000001") != 2 || !strings.Contains(wire, "browser_open") || strings.Contains(wire, "unsigned") || strings.Contains(wire, "invalid") || before != encodeJSON(request) {
		t.Fatal(wire)
	}
}

func TestGoogleSchemaProjection(t *testing.T) {
	schema := map[string]any{
		"type": "object", "required": []string{"parent", "missing"},
		"properties": map[string]any{
			"parent":   map[string]any{"$ref": "#"},
			"optional": map[string]any{"$ref": "#"},
			"ttl":      map[string]any{"minimum": 0, "exclusiveMinimum": true, "maximum": 5, "exclusiveMaximum": false},
			"pair":     map[string]any{"items": []any{map[string]any{"type": "integer"}}, "additionalItems": false},
			"required": map[string]any{"default": map[string]any{"items": []string{"a"}}},
		},
	}
	before := encodeJSON(schema)
	wire := encodeJSON(googleSchema(schema))
	for _, expected := range []string{`"parent":{}`, `"optional":{"$ref":"#"}`, `"required":["parent"]`, `"exclusiveMinimum":0,"maximum":5`, `"items":false,"prefixItems"`, `"default":{"items":["a"]}`} {
		if !strings.Contains(wire, expected) {
			t.Fatalf("missing %s in %s", expected, wire)
		}
	}
	if before != encodeJSON(schema) {
		t.Fatal("schema mutated")
	}
}

func TestCheckpointSafety(t *testing.T) {
	for _, tc := range []struct {
		protocol route.Protocol
		frames   []string
	}{
		{Gemini{}, []string{
			`{"candidates":[{"continuationToken":"a","content":{"parts":[{"text":"first"}]}}]}`,
			`{"candidates":[{"content":{"parts":[{"text":"second"}]}}]}`,
		}},
		{Interactions{}, []string{
			`{"event_type":"step.start","step":{"type":"model_output"}}`,
			`{"event_type":"interaction.status_update","continuation_token":"a"}`,
			`{"event_type":"step.delta","delta":{"type":"text","text":"after"}}`,
			`{"event_type":"interaction.status_update","continuation_token":"a"}`,
		}},
	} {
		parser := tc.protocol.NewParser(models.ModelInfo{})
		for _, f := range tc.frames {
			if _, err := parser.Step(route.Frame{Data: f}); err != nil {
				t.Fatal(err)
			}
		}
		if next, _ := parser.(interface {
			Recover(map[string]any) (map[string]any, []models.StreamPart)
		}).Recover(nil); next != nil {
			t.Fatal("stale checkpoint", tc.protocol.ID())
		}
	}
}

func TestNativeFailureContracts(t *testing.T) {
	for _, tc := range []struct {
		protocol    route.Protocol
		event, data string
		category    models.ErrorCategory
		retry       bool
	}{
		{Responses{}, "", `{"type":"error","status_code":429,"message":"slow"}`, models.ErrorRateLimit, true},
		{Responses{}, "", `{"error":{"code":"invalid_request_error"}}`, models.ErrorInvalidRequest, false},
		{Bedrock{}, "modelStreamErrorException", `{"originalStatusCode":403,"originalMessage":"blocked"}`, models.ErrorAuthorization, false},
		{Interactions{}, "", `{"event_type":"error","error":{"code":"safety"}}`, models.ErrorContentPolicy, false},
		{Interactions{}, "", `{"event_type":"interaction.completed","interaction":{"status":"failed","errors":[{"code":"missing_thought_signature"}]}}`, models.ErrorInvalidRequest, false},
		{Interactions{}, "", `{"event_type":"error","error":{"code":"malformed_tool_call"}}`, models.ErrorProvider, true},
	} {
		_, err := tc.protocol.NewParser(models.ModelInfo{}).Step(route.Frame{Event: tc.event, Data: tc.data})
		var failure *models.ProviderError
		if !errors.As(err, &failure) || failure.Category != tc.category || failure.Retryable != tc.retry {
			t.Fatalf("%s: %+v", tc.data, failure)
		}
	}
}

func TestGoogleStreamFailures(t *testing.T) {
	for _, tc := range []struct {
		protocol       route.Protocol
		frame          string
		category       models.ErrorCategory
		classification string
		retry          bool
	}{
		{Interactions{}, `{"event_type":"error","error":"prompt is too long"}`, models.ErrorInvalidRequest, "context-overflow", false},
		{Interactions{}, `{"event_type":"error","error":"Rate limit exceeded"}`, models.ErrorRateLimit, "", true},
		{Gemini{}, `{"candidates":[{"finishReason":"MALFORMED_RESPONSE"}]}`, models.ErrorProvider, "incomplete-stream", true},
		{Gemini{}, `{"candidates":[{"finishReason":"MALFORMED_FUNCTION_CALL"}]}`, models.ErrorProvider, "incomplete-stream", true},
		{Gemini{}, `{"candidates":[{"finishReason":"UNEXPECTED_TOOL_CALL"}]}`, models.ErrorProvider, "incomplete-stream", true},
		{Gemini{}, `{"candidates":[{"finishReason":"TOO_MANY_TOOL_CALLS"}]}`, models.ErrorInvalidRequest, "", false},
		{Gemini{}, `{"candidates":[{"finishReason":"MISSING_THOUGHT_SIGNATURE"}]}`, models.ErrorInvalidRequest, "", false},
		{Gemini{}, `{"candidates":[{"finishReason":"NO_IMAGE"}]}`, models.ErrorInvalidRequest, "", false},
	} {
		msg, err := streamModel(tc.protocol, "data: "+tc.frame+"\n\n").Generate(t.Context(), models.Request{})
		var failure *models.ProviderError
		if !errors.As(err, &failure) || failure.Category != tc.category || failure.Classification != tc.classification || failure.Retryable != tc.retry || msg.FinishReason != "" {
			t.Errorf("%s: %+v, %+v", tc.frame, msg, failure)
		}
	}
}

func TestBedrockThinkingByModel(t *testing.T) {
	for _, tc := range []struct{ id, mode string }{
		{"us.anthropic.claude-sonnet-4-5-20250929-v1:0", "enabled"},
		{"anthropic.claude-3-7-sonnet-20250219-v1:0", "enabled"},
		{"anthropic.claude-sonnet-4-6", "adaptive"},
		{"anthropic.claude-opus-5-5", "adaptive"},
	} {
		body, err := (Bedrock{}).Body(models.ModelInfo{ID: tc.id}, models.Request{MaxOutputTokens: 2048, Generation: models.Generation{ReasoningEffort: "high"}})
		if err != nil {
			t.Fatal(err)
		}
		fields := body["additionalModelRequestFields"].(map[string]any)
		if _, ok := fields["output_config"]; ok != (tc.mode == "adaptive") {
			t.Errorf("%s: %v", tc.id, fields)
		}
		thinking := fields["thinking"].(map[string]any)
		budget, _ := thinking["budget_tokens"].(int)
		if thinking["type"] != tc.mode || tc.mode == "enabled" && (budget < 1024 || budget >= 2048) || tc.mode == "adaptive" && budget != 0 {
			t.Errorf("%s: %v", tc.id, thinking)
		}
	}
}

func TestCacheTargets(t *testing.T) {
	for _, tc := range []struct {
		protocol          route.Protocol
		provider, id, key string
		count             int
	}{
		{Bedrock{}, "aws", "us.anthropic.claude-sonnet-4-6", "cachePoint", 3},
		{Bedrock{}, "aws", "amazon.nova-lite-v1:0", "cachePoint", 0},
		{Chat{}, "openrouter", "anthropic/claude-sonnet-5.5", "cache_control", 3},
		{Chat{}, "openrouter", "openai/gpt-6.1-terra", "cache_control", 0},
	} {
		req := models.Request{System: "system", Messages: []models.Message{models.NewUserText("hi")}, Tools: []models.ToolDef{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}}, Capabilities: models.Capabilities{PromptCache: true}}
		body, err := tc.protocol.Body(models.ModelInfo{ID: tc.id, Provider: tc.provider}, req)
		if err != nil || strings.Count(encodeJSON(body), tc.key) != tc.count {
			t.Fatal(tc.id, body, err)
		}
	}
}

func TestStreamReplayContracts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		protocol route.Protocol
		frames   []string
		reason   models.FinishReason
		text     string
		calls    int
		wire     []string
	}{
		{"filtered", Chat{}, []string{
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"content_filter"}]}`, `[DONE]`,
		}, models.FinishReasonBlocked, "", 0, nil},
		{"mixed reasoning", Chat{}, []string{
			`{"choices":[{"delta":{"reasoning":"think","reasoning_details":[{"type":"reasoning.encrypted","data":"sig"}],"content":"ok"},"finish_reason":"stop"}]}`, `[DONE]`,
		}, models.FinishReasonStop, "ok", 0, []string{`"reasoning":"think"`, `"data":"sig"`}},
		{"parallel", Chat{}, []string{
			`{"choices":[{"delta":{"tool_calls":[{"id":"p","extra_content":{"google":{"thought_signature":"sig"}},"function":{"name":"weather","arguments":"{\"city\":\""}},{"id":"l","function":{"name":"weather","arguments":"{\"city\":\""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"London\"}"}},{"id":"p","function":{"arguments":"Paris\"}"}}]},"finish_reason":"tool_calls"}]}`, `[DONE]`,
		}, models.FinishReasonToolCalls, "", 2, []string{`"thought_signature":"sig"`, `Paris`, `London`}},
		{"mistral", Chat{}, []string{
			`{"choices":[{"delta":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"calc"}],"closed":true}]}}]}`,
			`{"choices":[{"delta":{"content":"391"},"finish_reason":"stop"}]}`, `[DONE]`,
		}, models.FinishReasonStop, "391", 0, []string{`"thinking":[{"text":"calc","type":"text"}]`}},
		{"final correction", Responses{}, []string{
			`{"type":"response.output_text.delta","item_id":"m","delta":"draft"}`,
			`{"type":"response.output_text.done","item_id":"m","text":"part final"}`,
			`{"type":"response.output_item.done","item":{"type":"message","id":"m","phase":"final_answer","content":[{"type":"output_text","text":"corrected"}]}}`,
			`{"type":"response.completed"}`,
		}, models.FinishReasonStop, "corrected", 0, []string{`"phase":"final_answer"`}},
		{"empty correction", Responses{}, []string{
			`{"type":"response.output_text.delta","item_id":"m","delta":"draft"}`,
			`{"type":"response.output_item.done","item":{"type":"message","id":"m","content":[{"type":"output_text","text":""}]}}`,
			`{"type":"response.completed"}`,
		}, models.FinishReasonStop, "", 0, nil},
		{"server result", Anthropic{}, []string{
			`{"type":"content_block_start","content_block":{"type":"server_tool_use","id":"s","name":"web_search"}}`,
			`{"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"{}"}}`,
			`{"type":"content_block_stop"}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","content":[]}}`,
			`{"type":"content_block_start","index":2,"content_block":{"type":"web_fetch_tool_result","content":{"type":"web_fetch_tool_result_error"}}}`,
			`{"type":"content_block_start","index":3,"content_block":{"type":"text","text":"found"}}`,
			`{"type":"message_stop"}`,
		}, models.FinishReasonStop, "found", 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, events := parseBlocks(t, tc.protocol, tc.frames...)
			finishes, calls := 0, 0
			for i, e := range events {
				switch e.(type) {
				case models.ToolCallPart_:
					calls++
				case models.FinishPart:
					finishes++
					if i != len(events)-1 {
						t.Fatal("event after finish")
					}
				}
			}
			if finishes != 1 || calls != tc.calls || len(toolCalls(msg.Content)) != tc.calls || msg.FinishReason != tc.reason || joinText(msg.Content) != tc.text {
				t.Fatalf("message: %+v events: %+v", msg, events)
			}
			var saved models.Message
			if err := json.Unmarshal([]byte(encodeJSON(msg)), &saved); err != nil {
				t.Fatal(err)
			}
			body, err := tc.protocol.Body(replayModel(tc.protocol).Info_, models.Request{Messages: []models.Message{saved}})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.wire {
				if !strings.Contains(encodeJSON(body), want) {
					t.Fatalf("missing %s in %s", want, encodeJSON(body))
				}
			}
		})
	}
}

func TestStoredCheckpoint(t *testing.T) {
	p := (Interactions{}).NewParser(models.ModelInfo{}).(*interactionsParser)
	for _, s := range []string{
		`{"event_type":"interaction.status_update","interaction_id":"owner","status":"requires_continuation","continuation_token":"token"}`,
		`{"event_type":"interaction.completed","interaction":{"status":"requires_continuation"}}`,
	} {
		if _, err := p.Step(route.Frame{Data: s}); err != nil {
			t.Fatal(err)
		}
	}
	next := p.Continuation(map[string]any{"store": true, "input": "in"})
	if next["continuation_token"] != "token" || next["previous_interaction_id"] != "owner" || next["input"] != nil {
		t.Fatal(next)
	}
}
