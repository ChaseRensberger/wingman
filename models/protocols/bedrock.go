package protocols

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

type Bedrock struct{}

func (Bedrock) ID() string                                          { return string(models.APIBedrockConverse) }
func (Bedrock) LoweredOptions(models.Request) models.LoweredOptions { return models.LoweredOptions{} }

func bedrockName(name string) string {
	if name == "" {
		return "_"
	}
	normalized := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' {
			return c
		}
		return '_'
	}, name)
	return normalized[:min(64, len(normalized))]
}

func bedrockInput(input any) any {
	switch v := input.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, value := range v {
			if key != "" {
				out[key] = bedrockInput(value)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, value := range v {
			out[i] = bedrockInput(value)
		}
		return out
	default:
		return v
	}
}

func bedrockContent(content models.Content) ([]any, error) {
	var blocks []any
	for _, part := range content {
		switch v := part.(type) {
		case models.TextPart:
			if strings.TrimSpace(v.Text) != "" {
				blocks = append(blocks, map[string]any{"text": v.Text})
			}
		case models.ImagePart:
			if v.Base64 == "" {
				return nil, fmt.Errorf("Bedrock requires inline image data")
			}
			format := strings.TrimPrefix(imageMediaType(v), "image/")
			switch format {
			case "png", "jpeg", "gif", "webp":
			default:
				return nil, fmt.Errorf("unsupported Bedrock image type %q", imageMediaType(v))
			}
			if _, err := base64.StdEncoding.DecodeString(v.Base64); err != nil {
				return nil, fmt.Errorf("invalid Bedrock image: %w", err)
			}
			blocks = append(blocks, map[string]any{"image": map[string]any{"format": format, "source": map[string]any{"bytes": v.Base64}}})
		case models.ReasoningPart:
			if strings.TrimSpace(v.Encrypted) == "" {
				continue
			}
			r := map[string]any{}
			if v.ProviderMetadata["redacted"] == true {
				r["redactedContent"] = v.Encrypted
			} else {
				r["reasoningText"] = map[string]any{"text": v.Reasoning, "signature": v.Encrypted}
			}
			blocks = append(blocks, map[string]any{"reasoningContent": r})
		case models.ToolCallPart:
			blocks = append(blocks, map[string]any{"toolUse": map[string]any{"toolUseId": v.CallID, "name": bedrockName(v.Name), "input": bedrockInput(v.Input)}})
		case models.ToolResultPart:
			output, err := bedrockContent(v.Output)
			if err != nil {
				return nil, err
			}
			if v.Structured != nil {
				output = append(output, map[string]any{"json": v.Structured})
			}
			if len(output) == 0 {
				output = []any{map[string]any{"text": "(no tool output)"}}
			}
			result := map[string]any{"toolUseId": v.CallID, "content": output, "status": "success"}
			if v.IsError {
				result["status"] = "error"
			}
			blocks = append(blocks, map[string]any{"toolResult": result})
		}
	}
	return blocks, nil
}

func bedrockCacheSupported(id string) bool {
	_, family, found := strings.Cut(id, "anthropic.claude-")
	if !found || strings.HasPrefix(family, "instant") || strings.HasPrefix(family, "v") {
		return false
	}
	return !strings.HasPrefix(family, "3-") || strings.HasPrefix(family, "3-5-haiku") ||
		strings.HasPrefix(family, "3-5-sonnet-20241022") || strings.HasPrefix(family, "3-7-")
}

var manualBedrockThinking = regexp.MustCompile(`anthropic\.claude-(3-7-sonnet|(?:haiku|sonnet|opus)-4(?:-[0-5])?)(?:-[0-9]{8}|-v|:|$)`)

func (Bedrock) Body(info models.ModelInfo, req models.Request) (map[string]any, error) {
	messages := []map[string]any{}
	for _, msg := range replayMessages(info, req.Messages) {
		role := "user"
		if msg.Role == models.RoleAssistant {
			role = "assistant"
		}
		content, err := bedrockContent(msg.Content)
		if err != nil {
			return nil, err
		}
		if len(content) == 0 {
			continue
		}
		if n := len(messages); n > 0 && messages[n-1]["role"] == role {
			last := messages[n-1]
			last["content"] = append(last["content"].([]any), content...)
		} else {
			messages = append(messages, map[string]any{"role": role, "content": content})
		}
	}
	body := map[string]any{"messages": messages}
	cacheEnabled := req.Capabilities.PromptCache && bedrockCacheSupported(info.ID)
	cache := map[string]any{"cachePoint": map[string]any{"type": "default"}}
	if cacheEnabled && len(messages) > 0 {
		last := messages[len(messages)-1]
		last["content"] = append(last["content"].([]any), cache)
	}
	if strings.TrimSpace(req.System) != "" {
		system := []any{map[string]any{"text": req.System}}
		if cacheEnabled {
			system = append(system, cache)
		}
		body["system"] = system
	}
	if len(req.Tools) > 0 && req.ToolChoice != models.ToolChoiceNone {
		tools := []any{}
		for _, def := range req.Tools {
			if bedrockName(def.Name) != def.Name {
				return nil, fmt.Errorf("invalid Bedrock tool name %q", def.Name)
			}
			spec := map[string]any{"name": def.Name, "inputSchema": map[string]any{"json": def.InputSchema}}
			if def.Description != "" {
				spec["description"] = def.Description
			}
			tools = append(tools, map[string]any{"toolSpec": spec})
		}
		if cacheEnabled {
			tools = append(tools, cache)
		}
		config := map[string]any{"tools": tools}
		switch req.ToolChoice {
		case "", models.ToolChoiceAuto:
		case models.ToolChoiceRequired:
			config["toolChoice"] = map[string]any{"any": map[string]any{}}
		default:
			config["toolChoice"] = map[string]any{"tool": map[string]any{"name": req.ToolChoice}}
		}
		body["toolConfig"] = config
	}
	gen := map[string]any{}
	if max := maxOutput(req, 0); max != 0 {
		gen["maxTokens"] = max
	}
	if req.Generation.Temperature != nil {
		gen["temperature"] = *req.Generation.Temperature
	}
	if req.Generation.TopP != nil {
		gen["topP"] = *req.Generation.TopP
	}
	if len(req.Generation.Stop) > 0 {
		gen["stopSequences"] = req.Generation.Stop
	}
	if len(gen) > 0 {
		body["inferenceConfig"] = gen
	}
	if strings.Contains(info.ID, "anthropic") && (req.Capabilities.Thinking || req.Generation.ReasoningEffort != "") {
		thinking := map[string]any{"type": "adaptive"}
		manual := manualBedrockThinking.MatchString(info.ID)
		if manual {
			const budget = 1024
			if limit := maxOutput(req, 0); limit != 0 && limit <= budget {
				return nil, fmt.Errorf("Bedrock extended thinking requires maxTokens above %d", budget)
			}
			thinking = map[string]any{"type": "enabled", "budget_tokens": budget}
		}
		fields := map[string]any{"thinking": thinking}
		if effort := req.Generation.ReasoningEffort; effort != "" && !manual {
			fields["output_config"] = map[string]any{"effort": effort}
		}
		body["additionalModelRequestFields"] = fields
	}
	if f := outputFormat(req); f.Type == "json_schema" {
		body["outputConfig"] = map[string]any{"textFormat": map[string]any{"type": "json_schema", "structure": map[string]any{"jsonSchema": map[string]any{"name": defaultName(f.Name), "schema": encodeJSON(f.Schema)}}}}
	}
	return body, nil
}

type bedrockParser struct {
	state
	calls  map[int]string
	reason models.FinishReason
}

func (Bedrock) NewParser(info models.ModelInfo) route.Parser {
	return &bedrockParser{state: state{info: info}, calls: map[int]string{}}
}
func (p *bedrockParser) Step(frame route.Frame) ([]models.StreamPart, error) {
	p.parts = nil
	if strings.HasSuffix(frame.Event, "Exception") || frame.Event == "error" {
		if frame.Event == "error" {
			return nil, models.ClassifyProviderFailure(p.info.Provider, 0, frame.Data)
		}
		var details struct {
			Message, OriginalMessage string
			OriginalStatusCode       int
		}
		if err := json.Unmarshal([]byte(frame.Data), &details); err != nil {
			details.Message = frame.Data
		}
		if details.Message == "" {
			details.Message = details.OriginalMessage
		}
		body := encodeJSON(map[string]any{"exception": map[string]any{"type": frame.Event, "message": details.Message}})
		failure := models.ClassifyProviderFailure(p.info.Provider, details.OriginalStatusCode, body)
		failure.Diagnostic.Body = frame.Data
		return nil, failure
	}
	var e struct {
		ContentBlockIndex int
		Start             struct {
			ToolUse *struct{ ToolUseId, Name string }
		}
		Delta struct {
			Text             string
			ToolUse          *struct{ Input string }
			ReasoningContent *struct{ Text, Signature, RedactedContent string }
		}
		StopReason string
		Usage      struct{ InputTokens, OutputTokens, TotalTokens, CacheReadInputTokens, CacheWriteInputTokens int }
	}
	if err := p.decode(frame.Data, &e); err != nil {
		return nil, err
	}
	index := e.ContentBlockIndex
	id := fmt.Sprintf("block-%d", index)
	switch frame.Event {
	case "contentBlockStart":
		if call := e.Start.ToolUse; call != nil {
			if call.ToolUseId == "" || bedrockName(call.Name) != call.Name || p.calls[index] != "" || p.blockByID["tool:"+call.ToolUseId] != nil {
				return nil, p.invalid("invalid Bedrock tool start", nil)
			}
			p.calls[index] = call.ToolUseId
			p.toolStart(call.ToolUseId, call.Name, nil)
		}
	case "contentBlockDelta":
		p.textDelta(id, e.Delta.Text)
		if r := e.Delta.ReasoningContent; r != nil {
			p.reasoningDelta(id, r.Text)
			if r.Signature != "" || r.RedactedContent != "" {
				b := p.block("reasoning", id)
				if r.RedactedContent != "" {
					data, err := base64.StdEncoding.DecodeString(r.RedactedContent)
					if err != nil {
						return nil, p.invalid("invalid Bedrock redacted content", err)
					}
					b.raw.Write(data)
					p.reasoningState(id, base64.StdEncoding.EncodeToString([]byte(b.raw.String())), models.Meta{"redacted": true})
				} else {
					p.reasoningState(id, b.encrypted+r.Signature, nil)
				}
			}
		}
		if t := e.Delta.ToolUse; t != nil {
			call := p.calls[index]
			if call == "" {
				return nil, p.invalid("Bedrock tool delta without start", nil)
			}
			p.toolDelta(call, t.Input)
		}
	case "contentBlockStop":
		p.endBlock("text", id)
		p.endBlock("reasoning", id)
		if call := p.calls[index]; call != "" {
			block := p.block("tool", call)
			raw := block.raw.String()
			args, err := decodeArgs(raw)
			if err != nil {
				return nil, p.invalid("invalid Bedrock tool arguments", err)
			}
			p.tool(models.ToolCallPart{CallID: call, Name: block.call.Name, Input: args}, raw, true)
			delete(p.calls, index)
		}
	case "messageStop":
		if len(p.calls) != 0 {
			return nil, p.invalid("unfinished Bedrock tool call", nil)
		}
		switch e.StopReason {
		case "end_turn", "stop_sequence":
			p.reason = models.FinishReasonStop
		case "tool_use":
			p.reason = models.FinishReasonToolCalls
		case "max_tokens", "model_context_window_exceeded":
			p.reason = models.FinishReasonMaxTokens
		case "content_filtered", "guardrail_intervened":
			p.reason = models.FinishReasonBlocked
		case "malformed_model_output", "malformed_tool_use":
			p.reason = models.FinishReasonError
		default:
			return nil, p.invalid("invalid Bedrock stop reason", nil)
		}
	case "metadata":
		u := e.Usage
		p.usage = models.Usage{InputTokens: u.InputTokens + u.CacheReadInputTokens + u.CacheWriteInputTokens, OutputTokens: u.OutputTokens, TotalTokens: u.TotalTokens, CachedInputTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheWriteInputTokens}
	}
	return p.parts, nil
}
func (p *bedrockParser) End() ([]models.StreamPart, error) {
	p.parts = nil
	if p.reason != "" && p.finish == "" {
		if p.reason == models.FinishReasonStop && len(p.tools) > 0 {
			p.reason = models.FinishReasonToolCalls
		}
		p.complete(p.reason)
	}
	return p.parts, nil
}
