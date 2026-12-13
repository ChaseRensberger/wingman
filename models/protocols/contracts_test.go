package protocols

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

func TestNativeGenerationFields(t *testing.T) {
	req := models.Request{Generation: models.Generation{ReasoningEffort: "high", MaxTokens: 100, Stop: []string{"end"}}, Capabilities: models.Capabilities{PromptCache: true}, Tools: []models.ToolDef{{Name: "lookup", InputSchema: map[string]any{"type": "object"}}}, OutputSchema: &models.OutputSchema{Schema: map[string]any{"type": "object"}}}
	for _, tc := range []struct {
		p      route.Protocol
		want   []string
		reject string
	}{
		{Anthropic{}, []string{`"stop_sequences":["end"]`, `"effort":"high"`, `"format":{"schema":{"type":"object"},"type":"json_schema"}`, `"cache_control":{"type":"ephemeral"}`}, `"stop":`},
		{Gemini{}, []string{`"thinkingLevel":"HIGH"`, `"parametersJsonSchema"`, `"responseJsonSchema"`}, `"parameters":`},
		{Chat{}, []string{`"max_completion_tokens":100`, `"reasoning_effort":"high"`}, `"max_tokens":`},
		{Responses{}, []string{`"max_output_tokens":100`, `"effort":"high"`}, `"stop":`},
	} {
		body, err := tc.p.Body(replayModel(tc.p).Info_, req)
		if err != nil {
			t.Fatal(err)
		}
		wire := encodeJSON(body)
		for _, key := range tc.want {
			if !strings.Contains(wire, key) {
				t.Errorf("%s: missing %s in %s", tc.p.ID(), key, wire)
			}
		}
		if strings.Contains(wire, tc.reject) {
			t.Errorf("%s: unexpected %s", tc.p.ID(), wire)
		}
	}
}

func TestResponsesFinalContentAndCustomReplay(t *testing.T) {
	msg, _ := parseBlocks(t, Responses{},
		`{"type":"response.output_item.added","item":{"type":"message","id":"m","phase":"commentary"}}`,
		`{"type":"response.output_text.delta","item_id":"m","delta":"Hel"}`,
		`{"type":"response.output_text.done","item_id":"m","text":"Hello"}`,
		`{"type":"response.output_item.done","item":{"type":"message","id":"m","content":[{"type":"output_text","text":"Hello"}]}}`,
		`{"type":"response.output_item.done","item":{"type":"compaction","id":"c","encrypted_content":"sealed"}}`,
		`{"type":"response.output_item.added","item":{"type":"custom_tool_call","id":"a","call_id":"x","name":"patch"}}`,
		`{"type":"response.custom_tool_call_input.delta","item_id":"a","delta":"raw text"}`,
		`{"type":"response.output_item.done","item":{"type":"custom_tool_call","id":"a","call_id":"x","name":"patch"}}`,
		`{"type":"response.completed"}`)
	if msg.Content[0].(models.TextPart).Text != "Hello" || msg.FinishReason != models.FinishReasonToolCalls {
		t.Fatal(msg)
	}
	info := replayModel(Responses{}).Info_
	body, err := (Responses{}).Body(info, models.Request{Messages: []models.Message{*msg, {Role: models.RoleTool, Content: models.Content{models.ToolResultPart{CallID: "x"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"phase":"commentary"`, `"type":"compaction"`, `"input":"raw text"`, `"type":"custom_tool_call_output"`} {
		if !strings.Contains(encodeJSON(body), key) {
			t.Fatalf("missing %s: %v", key, body)
		}
	}
	refused, _ := parseBlocks(t, Responses{}, `{"type":"response.refusal.done","item_id":"m","refusal":"declined"}`, `{"type":"response.completed"}`)
	if refused.FinishReason != models.FinishReasonBlocked || refused.Content[0].(models.TextPart).Text != "declined" {
		t.Fatal(refused)
	}
}

func TestResponsesFreeformField(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{"code": map[string]any{"type": "string"}}, "required": []string{"code"}}
	req := models.Request{Tools: []models.ToolDef{{Name: "run", Freeform: true, InputSchema: schema}}}
	for _, tc := range []struct{ name, final, want string }{
		{"omitted", "", "draft"},
		{"cleared", `,"input":""`, ""},
		{"corrected", `,"input":"final"`, "final"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := streamModel(Responses{}, `data: {"type":"response.output_item.added","item":{"type":"custom_tool_call","id":"ct","call_id":"c","name":"run"}}

data: {"type":"response.custom_tool_call_input.delta","item_id":"ct","delta":"draft"}

data: {"type":"response.output_item.done","item":{"type":"custom_tool_call","id":"ct"`+tc.final+`}}

data: {"type":"response.completed"}

`)
			msg, err := m.Generate(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			call := msg.Content[0].(models.ToolCallPart)
			if len(call.Input) != 1 || call.Input["code"] != tc.want {
				t.Fatalf("input = %#v", call.Input)
			}
			history := []models.Message{*msg, {Role: models.RoleTool, Content: models.Content{models.ToolResultPart{CallID: "c", Name: "run"}}}}
			for _, tools := range [][]models.ToolDef{req.Tools, nil} {
				wire, err := m.Prepare(t.Context(), models.Request{Tools: tools, Messages: history})
				if err != nil {
					t.Fatal(err)
				}
				input := wire.Body["input"].([]any)
				if input[0].(map[string]any)["input"] != tc.want || input[1].(map[string]any)["type"] != "custom_tool_call_output" {
					t.Fatal(input)
				}
			}
		})
	}
	for _, invalid := range []map[string]any{
		nil,
		{"type": "object", "properties": schema["properties"]},
		{"type": "object", "properties": map[string]any{"code": map[string]any{"type": "number"}}, "required": []any{"code"}},
		{"type": "object", "properties": map[string]any{"code": map[string]any{"type": "string"}, "timeout": map[string]any{"type": "number"}}, "required": []any{"code"}},
	} {
		req.Tools[0].InputSchema = invalid
		if _, err := replayModel(Responses{}).Prepare(t.Context(), req); err == nil {
			t.Errorf("accepted schema %v", invalid)
		}
	}
}

func TestResponsesReasoningFinals(t *testing.T) {
	for _, tc := range []struct{ summary, raw, want string }{
		{`[{"type":"summary_text","text":"First"},{"type":"summary_text","text":"Second"}]`, "Raw", "First\n\nSecond"},
		{`[{"type":"summary_text","text":""}]`, "Raw", "Raw"},
		{`[{"type":"summary_text","text":""}]`, "", "Draft"},
	} {
		msg, parts := parseBlocks(t, Responses{},
			`{"type":"response.reasoning_summary_text.delta","item_id":"rs","delta":"Draft"}`,
			`{"type":"response.output_item.done","item":{"type":"reasoning","id":"rs","summary":`+tc.summary+`,"content":[{"type":"reasoning_text","text":"`+tc.raw+`"}]}}`,
			`{"type":"response.completed"}`)
		end := parts[len(parts)-2].(models.ReasoningEndPart)
		if got := msg.Content[0].(models.ReasoningPart).Reasoning; got != tc.want || (got != "Draft" && (end.Reasoning == nil || *end.Reasoning != got)) {
			t.Errorf("got %q (%v), want %q", got, end, tc.want)
		}
	}
}

func TestChatReasoningDialects(t *testing.T) {
	for _, tc := range []struct{ delta, want string }{
		{`{"reasoning":"abc"}`, `"reasoning":"abc"`},
		{`{"reasoning_details":[{"type":"reasoning.encrypted","data":"sealed","index":2}]}`, `"reasoning_details":[{"data":"sealed","index":2,"type":"reasoning.encrypted"}]`},
		{`{"reasoning_content":"abc","reasoning_details":[{"type":"summary","index":0,"summary":"a"},{"type":"summary","index":0,"summary":"b"}]}`, `"reasoning_details":[{"summary":"ab","type":"summary"}]`},
	} {
		msg, _ := parseBlocks(t, Chat{}, `{"choices":[{"delta":`+tc.delta+`,"finish_reason":"model_context_window_exceeded"}]}`, `[DONE]`)
		if msg.FinishReason != models.FinishReasonMaxTokens {
			t.Fatal(msg)
		}
		var saved models.Message
		if err := json.Unmarshal([]byte(encodeJSON(msg)), &saved); err != nil {
			t.Fatal(err)
		}
		body, err := (Chat{}).Body(replayModel(Chat{}).Info_, models.Request{Messages: []models.Message{saved}})
		if err != nil || !strings.Contains(encodeJSON(body), tc.want) {
			t.Fatalf("%v %v", body, err)
		}
	}
}

func TestInteractionsToolReplay(t *testing.T) {
	msg, _ := parseBlocks(t, Interactions{},
		`{"event_type":"step.start","index":0,"step":{"type":"thought"}}`,
		`{"event_type":"step.delta","index":0,"delta":{"type":"thought_summary","content":{"text":"look up"}}}`,
		`{"event_type":"step.delta","index":0,"delta":{"type":"thought_signature","signature":"sig"}}`,
		`{"event_type":"step.stop","index":0}`,
		`{"event_type":"step.start","index":1,"step":{"type":"function_call","id":"call1","name":"lookup"}}`,
		`{"event_type":"step.delta","index":1,"delta":{"type":"arguments_delta","arguments":"{\"q\":1}"}}`,
		`{"event_type":"step.stop","index":1}`,
		`{"event_type":"interaction.completed","interaction":{"status":"requires_action","usage":{"total_input_tokens":8,"total_thought_tokens":3,"total_output_tokens":2,"total_tokens":13}}}`)
	if msg.FinishReason != models.FinishReasonToolCalls || msg.Usage.OutputTokens != 5 || msg.Content[1].(models.ToolCallPart).Input["q"] != float64(1) {
		t.Fatal(msg)
	}
	body, err := (Interactions{}).Body(replayModel(Interactions{}).Info_, models.Request{Messages: []models.Message{*msg}})
	if err != nil || !strings.Contains(encodeJSON(body), `"signature":"sig"`) || strings.Contains(encodeJSON(body), "skip_thought") {
		t.Fatal(body, err)
	}
}

func TestRejectIncompleteNativeTools(t *testing.T) {
	for _, tc := range []struct {
		p          route.Protocol
		start, end route.Frame
	}{
		{Bedrock{}, route.Frame{Event: "contentBlockStart", Data: `{"start":{"toolUse":{"name":"f","toolUseId":"c"}}}`}, route.Frame{Event: "messageStop", Data: `{"stopReason":"tool_use"}`}},
		{Interactions{}, route.Frame{Data: `{"event_type":"step.start","step":{"type":"function_call","id":"c","name":"f"}}`}, route.Frame{Data: `{"event_type":"interaction.completed","interaction":{"status":"completed"}}`}},
	} {
		p := tc.p.NewParser(models.ModelInfo{})
		if _, err := p.Step(tc.start); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Step(tc.end); err == nil {
			t.Fatalf("%s accepted unfinished call", tc.p.ID())
		}
	}
}
