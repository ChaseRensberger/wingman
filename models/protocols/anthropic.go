package protocols

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

// Anthropic implements the Messages protocol.
type Anthropic struct{}

// ID returns the protocol identifier.
func (Anthropic) ID() string { return "anthropic_messages" }

// LoweredOptions reports protocol-calculated request flags.
func (Anthropic) LoweredOptions(models.Request) models.LoweredOptions { return models.LoweredOptions{} }

// Body converts a common request into a Messages request.
func (Anthropic) Body(info models.ModelInfo, req models.Request) (map[string]any, error) {
	messages := []any{}
	for _, msg := range replayMessages(info, req.Messages) {
		role := string(msg.Role)
		content := anthropicBlocks(msg.Content)
		if msg.Role == models.RoleTool {
			role, content = "user", []any{}
			var attachments models.Content
			for _, result := range toolResults(msg.Content) {
				if result.IsError {
					var images models.Content
					result, images = splitToolImages(result)
					attachments = append(attachments, images...)
				}
				blocks := anthropicBlocks(result.Output)
				if result.Structured != nil {
					blocks = append(blocks, map[string]any{"type": "text", "text": encodeJSON(result.Structured)})
				}
				var output any = blocks
				if len(blocks) == 1 {
					block := blocks[0].(map[string]any)
					if block["type"] == "text" {
						output = block["text"]
					}
				}
				block := map[string]any{"type": "tool_result", "tool_use_id": result.CallID, "content": output}
				if result.IsError {
					block["is_error"] = true
				}
				content = append(content, block)
			}
			content = append(content, anthropicBlocks(attachments)...)
		}
		if msg.Role == models.RoleAssistant && len(content) == 0 {
			continue
		}
		messages = append(messages, map[string]any{"role": role, "content": content})
	}
	fallback := info.MaxOutput
	if fallback == 0 {
		fallback = 4096
	}
	body := map[string]any{"model": info.ID, "messages": messages, "stream": true, "max_tokens": maxOutput(req, fallback)}
	if req.System != "" {
		body["system"] = []any{map[string]any{"type": "text", "text": req.System}}
	}
	if len(req.Tools) > 0 && req.ToolChoice != models.ToolChoiceNone {
		tools := []any{}
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": tool.InputSchema})
		}
		body["tools"] = tools
		switch req.ToolChoice {
		case "", models.ToolChoiceAuto:
		case models.ToolChoiceRequired:
			body["tool_choice"] = map[string]any{"type": "any"}
		default:
			body["tool_choice"] = map[string]any{"type": "tool", "name": string(req.ToolChoice)}
		}
	}
	output := map[string]any{}
	if effort := req.Generation.ReasoningEffort; effort != "" {
		output["effort"] = effort
	}
	if format := outputFormat(req); format.Type == "json_schema" {
		output["format"] = map[string]any{"type": "json_schema", "schema": format.Schema}
	}
	if len(output) > 0 {
		body["output_config"] = output
	}
	if req.Capabilities.PromptCache {
		body["cache_control"] = map[string]any{"type": "ephemeral"}
	}
	if req.Capabilities.Thinking || req.Generation.ReasoningEffort != "" {
		body["thinking"] = map[string]any{"type": "adaptive"}
	}
	addGeneration(body, req, "max_tokens")
	if stop, ok := body["stop"]; ok {
		body["stop_sequences"] = stop
		delete(body, "stop")
	}
	return body, nil
}
func anthropicBlocks(content models.Content) []any {
	out := []any{}
	for _, part := range content {
		switch p := part.(type) {
		case models.TextPart:
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			out = append(out, map[string]any{"type": "text", "text": p.Text})
		case models.ImagePart:
			if p.Base64 != "" {
				out = append(out, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": imageMediaType(p), "data": p.Base64}})
			} else if p.URL != "" {
				out = append(out, map[string]any{"type": "image", "source": map[string]any{"type": "url", "url": p.URL}})
			}
		case models.ReasoningPart:
			if meta, _ := p.ProviderMetadata["anthropic"].(map[string]any); meta["compaction"] == true {
				out = append(out, map[string]any{"type": "compaction", "content": p.Encrypted})
				continue
			}
			if metadata, _ := p.ProviderMetadata["anthropic"].(map[string]any); metadata["redacted_data"] != nil {
				out = append(out, map[string]any{"type": "redacted_thinking", "data": metadata["redacted_data"]})
				continue
			}
			if p.Encrypted != "" {
				out = append(out, map[string]any{"type": "thinking", "thinking": p.Reasoning, "signature": p.Encrypted})
			}
		case models.ToolCallPart:
			out = append(out, map[string]any{"type": "tool_use", "id": p.CallID, "name": p.Name, "input": p.Input})
		}
	}
	return out
}

// NewParser creates isolated state for one Messages stream.
func (Anthropic) NewParser(info models.ModelInfo) route.Parser {
	return &anthropicParser{state: state{info: info}, calls: map[int]*anthropicCall{}}
}

type anthropicParser struct {
	state
	calls       map[int]*anthropicCall
	serverTools map[int]bool
	reason      models.FinishReason
	usageNative anthropicUsage
}
type anthropicCall struct {
	id, name string
	input    map[string]any
	args     strings.Builder
}
type anthropicUsage struct {
	Details struct {
		Thinking *int `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
	Input      *int `json:"input_tokens"`
	Output     *int `json:"output_tokens"`
	Cached     *int `json:"cache_read_input_tokens"`
	CacheWrite *int `json:"cache_creation_input_tokens"`
}
type anthropicEvent struct {
	Type    string           `json:"type"`
	Index   int              `json:"index"`
	Error   *json.RawMessage `json:"error"`
	Message struct {
		Usage anthropicUsage `json:"usage"`
	} `json:"message"`
	Usage        anthropicUsage `json:"usage"`
	ContentBlock struct {
		Content   json.RawMessage `json:"content"`
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     map[string]any  `json:"input"`
		Text      string          `json:"text"`
		Thinking  string          `json:"thinking"`
		Signature string          `json:"signature"`
		Data      string          `json:"data"`
	} `json:"content_block"`
	Delta struct {
		Content     string `json:"content"`
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
}

func (p *anthropicParser) updateUsage(u anthropicUsage) {
	if u.Details.Thinking != nil {
		p.usageNative.Details = u.Details
	}
	if u.Input != nil {
		p.usageNative.Input = u.Input
	}
	if u.Output != nil {
		p.usageNative.Output = u.Output
	}
	if u.Cached != nil {
		p.usageNative.Cached = u.Cached
	}
	if u.CacheWrite != nil {
		p.usageNative.CacheWrite = u.CacheWrite
	}
	value := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	u = p.usageNative
	p.usage = models.Usage{InputTokens: value(u.Input) + value(u.Cached) + value(u.CacheWrite), OutputTokens: value(u.Output), CachedInputTokens: value(u.Cached), CacheWriteTokens: value(u.CacheWrite)}
	p.usage.ReasoningTokens = value(u.Details.Thinking)
	p.usage.TotalTokens = p.usage.InputTokens + p.usage.OutputTokens
}
func (p *anthropicParser) Step(frame route.Frame) ([]models.StreamPart, error) {
	p.parts = nil
	var event anthropicEvent
	if err := p.decode(frame.Data, &event); err != nil {
		return nil, err
	}
	if event.Type == "error" || event.Error != nil {
		return nil, models.ClassifyProviderFailure(p.info.Provider, 0, frame.Data)
	}
	switch event.Type {
	case "message_start":
		p.updateUsage(event.Message.Usage)
	case "content_block_start":
		block := event.ContentBlock
		switch block.Type {
		case "server_tool_use":
			if p.serverTools == nil {
				p.serverTools = map[int]bool{}
			}
			p.serverTools[event.Index] = true
		case "compaction":
			var content string
			if len(block.Content) > 0 && json.Unmarshal(block.Content, &content) != nil {
				return nil, p.invalid("invalid compaction content", nil)
			}
			p.reasoningState(fmt.Sprintf("reasoning-%d", event.Index), content, models.Meta{"anthropic": map[string]any{"compaction": true}})
		case "text":
			p.block("text", fmt.Sprintf("text-%d", event.Index))
		case "thinking":
			id := fmt.Sprintf("reasoning-%d", event.Index)
			p.block("reasoning", id)
			if block.Signature != "" {
				p.reasoningState(id, block.Signature, nil)
			}
		case "redacted_thinking":
			p.reasoningState(fmt.Sprintf("reasoning-%d", event.Index), "", models.Meta{"anthropic": map[string]any{"redacted_data": block.Data}})
		}
		p.textDelta(fmt.Sprintf("text-%d", event.Index), block.Text)
		p.reasoningDelta(fmt.Sprintf("reasoning-%d", event.Index), block.Thinking)
		if block.Type == "tool_use" {
			if block.ID == "" || block.Name == "" || p.calls[event.Index] != nil || p.blockByID["tool:"+block.ID] != nil {
				return nil, p.invalid("invalid Messages tool identity", nil)
			}
			p.calls[event.Index] = &anthropicCall{id: block.ID, name: block.Name, input: block.Input}
			p.toolStart(block.ID, block.Name, nil)
		}
	case "content_block_delta":
		if event.Delta.Type == "compaction_delta" {
			id := fmt.Sprintf("reasoning-%d", event.Index)
			block := p.block("reasoning", id)
			p.reasoningState(id, block.encrypted+event.Delta.Content, models.Meta{"anthropic": map[string]any{"compaction": true}})
		}
		p.textDelta(fmt.Sprintf("text-%d", event.Index), event.Delta.Text)
		p.reasoningDelta(fmt.Sprintf("reasoning-%d", event.Index), event.Delta.Thinking)
		if event.Delta.Signature != "" {
			id := fmt.Sprintf("reasoning-%d", event.Index)
			block := p.block("reasoning", id)
			p.reasoningState(id, block.encrypted+event.Delta.Signature, block.metadata)
		}
		if event.Delta.Type == "input_json_delta" && !p.serverTools[event.Index] {
			acc := p.calls[event.Index]
			if acc == nil {
				return p.parts, p.invalid("tool argument delta without a tool block", nil)
			}
			acc.args.WriteString(event.Delta.PartialJSON)
			p.toolDelta(acc.id, event.Delta.PartialJSON)
		}
	case "content_block_stop":
		delete(p.serverTools, event.Index)
		p.endBlock("text", fmt.Sprintf("text-%d", event.Index))
		p.endBlock("reasoning", fmt.Sprintf("reasoning-%d", event.Index))
		if acc := p.calls[event.Index]; acc != nil {
			input := acc.input
			if acc.args.Len() > 0 || input == nil {
				var err error
				input, err = decodeArgs(acc.args.String())
				if err != nil {
					return p.parts, p.invalid("invalid tool arguments", err)
				}
			}
			p.tool(models.ToolCallPart{CallID: acc.id, Name: acc.name, Input: input}, acc.args.String(), true)
			delete(p.calls, event.Index)
		}
	case "message_delta":
		p.updateUsage(event.Usage)
		switch event.Delta.StopReason {
		case "":
		case "end_turn", "stop_sequence", "pause_turn":
			p.reason = models.FinishReasonStop
		case "max_tokens", "model_context_window_exceeded":
			p.reason = models.FinishReasonMaxTokens
		case "tool_use":
			p.reason = models.FinishReasonToolCalls
		case "refusal":
			p.reason = models.FinishReasonBlocked
		default:
			return p.parts, p.invalid("invalid Messages stop reason", nil)
		}
	case "message_stop":
		if len(p.calls) > 0 {
			return p.parts, p.invalid("incomplete tool call at end of stream", nil)
		}
		reason := p.reason
		if reason == "" {
			reason = models.FinishReasonStop
		}
		p.complete(reason)
	}
	return p.parts, nil
}
