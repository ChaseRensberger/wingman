package protocols

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

// Chat implements the OpenAI-compatible Chat Completions protocol.
type Chat struct{}

// ID returns the protocol identifier.
func (Chat) ID() string { return "openai_chat" }

// LoweredOptions reports protocol-calculated request flags.
func (Chat) LoweredOptions(models.Request) models.LoweredOptions { return models.LoweredOptions{} }

// Body converts a common request into a Chat Completions request.
func (Chat) Body(info models.ModelInfo, req models.Request) (map[string]any, error) {
	messages := []any{}
	if req.System != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.System})
	}
	for _, msg := range replayMessages(info, req.Messages) {
		switch msg.Role {
		case models.RoleUser:
			var content any = joinText(msg.Content)
			parts := []any{}
			image := false
			for _, part := range msg.Content {
				switch p := part.(type) {
				case models.TextPart:
					parts = append(parts, map[string]any{"type": "text", "text": p.Text})
				case models.ImagePart:
					image = true
					if url := imageURL(p); url != "" {
						parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}})
					}
				}
			}
			if image {
				content = parts
			}
			messages = append(messages, map[string]any{"role": "user", "content": content})
		case models.RoleAssistant:
			message := map[string]any{"role": "assistant", "content": joinText(msg.Content)}
			calls := []any{}
			for _, call := range toolCalls(msg.Content) {
				item := map[string]any{"id": call.CallID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": encodeJSON(call.Input)}}
				if extra := call.ProviderMetadata["extra_content"]; extra != nil {
					item["extra_content"] = extra
				}
				calls = append(calls, item)
			}
			if len(calls) > 0 {
				message["tool_calls"] = calls
			}
			var reasoning strings.Builder
			var native []any
			hasNative := false
			scalar := false
			var details []any
			field := "reasoning_content"
			kimi := strings.Contains(strings.ToLower(info.ID), "kimi")
			for _, part := range msg.Content {
				if t, ok := part.(models.TextPart); ok {
					native = append(native, map[string]any{"type": "text", "text": t.Text})
				}
				if p, ok := part.(models.ReasoningPart); ok {
					meta, _ := p.ProviderMetadata["chat"].(map[string]any)
					if meta["thinking"] != nil {
						native = append(native, map[string]any{"type": "thinking", "thinking": meta["thinking"], "closed": true})
						hasNative = true
						continue
					}
					reasoning.WriteString(p.Reasoning)
					if meta == nil && p.Reasoning != "" {
						scalar = true
					}
					if name, ok := meta["field"].(string); ok {
						field, scalar = name, true
					}
					items, _ := meta["details"].([]any)
					if items != nil && details == nil {
						details = []any{}
					}
					for _, item := range items {
						d, _ := item.(map[string]any)
						if d["type"] == "summary" || d["type"] == "encrypted" {
							key := d["type"].(string)
							item = map[string]any{"type": key, key: d[key]}
							kimi = true
						}
						details = append(details, item)
					}
				}
			}
			if hasNative {
				message["content"] = native
			}
			if details != nil {
				message["reasoning_details"] = details
			}
			if kimi || (len(calls) > 0 && (info.Provider == "deepseek" || strings.Contains(strings.ToLower(info.ID), "deepseek"))) {
				message["reasoning_content"] = reasoning.String()
			} else if (scalar || len(details) == 0) && reasoning.Len() > 0 {
				message[field] = reasoning.String()
			}
			messages = append(messages, message)
		case models.RoleTool:
			var attachments []any
			for _, result := range toolResults(msg.Content) {
				result, images := splitToolImages(result)
				messages = append(messages, map[string]any{"role": "tool", "tool_call_id": result.CallID, "content": toolResultText(result)})
				for _, part := range images {
					switch p := part.(type) {
					case models.TextPart:
						attachments = append(attachments, map[string]any{"type": "text", "text": p.Text})
					case models.ImagePart:
						attachments = append(attachments, map[string]any{"type": "image_url", "image_url": map[string]any{"url": imageURL(p)}})
					}
				}
			}
			if len(attachments) > 0 {
				messages = append(messages, map[string]any{"role": "user", "content": attachments})
			}
		}
	}
	body := map[string]any{"model": info.ID, "messages": messages, "stream": true, "stream_options": map[string]any{"include_usage": true}}
	if len(req.Tools) > 0 {
		tools := []any{}
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.InputSchema}})
		}
		body["tools"] = tools
	}
	switch req.ToolChoice {
	case "", models.ToolChoiceAuto:
	case models.ToolChoiceNone, models.ToolChoiceRequired:
		body["tool_choice"] = string(req.ToolChoice)
	default:
		body["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": string(req.ToolChoice)}}
	}
	format := outputFormat(req)
	if format.Type != "" {
		value := map[string]any{"type": format.Type}
		if format.Type == "json_schema" {
			value["json_schema"] = map[string]any{"name": defaultName(format.Name), "schema": format.Schema, "strict": format.Strict}
		}
		body["response_format"] = value
	}
	maxKey := "max_tokens"
	if info.API == models.APIOpenAICompletions || info.Provider == "openai" {
		maxKey = "max_completion_tokens"
	}
	addGeneration(body, req, maxKey)
	if req.Generation.ReasoningEffort != "" {
		body["reasoning_effort"] = req.Generation.ReasoningEffort
	}
	if info.Provider == "openrouter" {
		body["usage"] = map[string]any{"include": true}
		if req.Capabilities.PromptCache && strings.HasPrefix(strings.TrimPrefix(info.ID, "~"), "anthropic/") {
			cache := map[string]any{"type": "ephemeral"}
			if tools, ok := body["tools"].([]any); ok && len(tools) > 0 {
				tools[len(tools)-1].(map[string]any)["cache_control"] = cache
			}
			for i, m := range messages {
				message := m.(map[string]any)
				if message["role"] != "system" && i != len(messages)-1 {
					continue
				}
				switch v := message["content"].(type) {
				case string:
					if v != "" {
						message["content"] = []any{map[string]any{"type": "text", "text": v, "cache_control": cache}}
					}
				case []any:
					if len(v) > 0 {
						v[len(v)-1].(map[string]any)["cache_control"] = cache
					}
				}
			}
		}
	}
	return body, nil
}

// NewParser creates isolated state for one Chat stream.
func (Chat) NewParser(info models.ModelInfo) route.Parser {
	return &chatParser{state: state{info: info}, calls: map[int]*chatCall{}}
}

type chatParser struct {
	state
	lastIndex int
	scalar    bool
	calls     map[int]*chatCall
	reason    models.FinishReason
}

func (p *chatParser) chatReasoning(text, alternate string, details []map[string]any) {
	id := p.segment("reasoning")
	block := p.block("reasoning", id)
	meta, _ := block.metadata["chat"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	if text == "" && alternate != "" {
		text = alternate
		meta["field"] = "reasoning"
	} else if text != "" && (details != nil || meta["details"] != nil) {
		meta["field"] = "reasoning_content"
	}
	if text != "" {
		p.scalar = true
		p.reasoningDelta(id, text)
	}
	items, _ := meta["details"].([]any)
	if p.scalar && details != nil && meta["field"] == nil {
		meta["field"] = "reasoning_content"
	}
	for _, d := range details {
		kind, _ := d["type"].(string)
		switch kind {
		case "summary", "reasoning.summary", "reasoning.text", "reasoning.encrypted", "encrypted":
		default:
			continue
		}
		if !p.scalar && (strings.HasPrefix(kind, "reasoning.") || kind == "summary") {
			for _, key := range []string{"text", "summary"} {
				if s, ok := d[key].(string); ok {
					p.reasoningDelta(id, s)
				}
			}
		}
		if kind == "reasoning.summary" && len(items) > 0 {
			prev := items[len(items)-1].(map[string]any)
			if prev["type"] == kind && reflect.DeepEqual(prev["index"], d["index"]) && reflect.DeepEqual(prev["format"], d["format"]) && reflect.DeepEqual(prev["id"], d["id"]) {
				a, _ := prev["summary"].(string)
				b, _ := d["summary"].(string)
				prev["summary"] = a + b
				continue
			}
		}
		if index, ok := d["index"].(float64); kind == "summary" && ok {
			merged := false
			for _, item := range items {
				prev := item.(map[string]any)
				if prev["type"] == "summary" && prev["index"] == index {
					a, _ := prev["summary"].(string)
					b, _ := d["summary"].(string)
					prev["summary"] = a + b
					merged = true
					break
				}
			}
			if merged {
				continue
			}
		}
		items = append(items, d)
	}
	if details != nil && len(details) == 0 && items == nil {
		items = []any{}
	}
	if items != nil {
		meta["details"] = items
	}
	if len(meta) > 0 {
		block.metadata = models.Meta{"chat": meta}
	}
}

type chatCall struct {
	metadata models.Meta
	id, name string
	args     strings.Builder
	started  bool
}
type chatUsage struct {
	Prompt        int `json:"prompt_tokens"`
	Completion    int `json:"completion_tokens"`
	Total         int `json:"total_tokens"`
	PromptDetails struct {
		Cached int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails struct {
		Reasoning int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

func (u chatUsage) usage() models.Usage {
	return models.Usage{InputTokens: u.Prompt, OutputTokens: u.Completion, TotalTokens: u.Total, CachedInputTokens: u.PromptDetails.Cached, ReasoningTokens: u.CompletionDetails.Reasoning}
}

type chatEvent struct {
	Error   *json.RawMessage `json:"error"`
	Usage   *chatUsage       `json:"usage"`
	Choices []struct {
		FinishReason string     `json:"finish_reason"`
		Usage        *chatUsage `json:"usage"`
		Delta        struct {
			Content   json.RawMessage  `json:"content"`
			Reasoning string           `json:"reasoning_content"`
			Alternate string           `json:"reasoning"`
			Details   []map[string]any `json:"reasoning_details"`
			ToolCalls []struct {
				Index    *int           `json:"index"`
				Extra    map[string]any `json:"extra_content"`
				ID       string         `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func (p *chatParser) Step(frame route.Frame) ([]models.StreamPart, error) {
	p.parts = nil
	if frame.Data == "[DONE]" {
		if len(p.calls) > 0 {
			return nil, p.invalid("incomplete tool call at end of stream", nil)
		}
		reason := p.reason
		if reason == "" {
			return nil, p.invalid("Chat stream ended without finish_reason", nil)
		}
		p.complete(reason)
		return p.parts, nil
	}
	var event chatEvent
	if err := p.decode(frame.Data, &event); err != nil {
		return nil, err
	}
	if event.Error != nil {
		return nil, models.ClassifyProviderFailure(p.info.Provider, 0, frame.Data)
	}
	if len(event.Choices) > 0 {
		choice := event.Choices[0]
		if choice.Usage != nil && !choice.Usage.usage().Empty() {
			p.usage = choice.Usage.usage()
		}
		d := choice.Delta
		if d.Reasoning != "" || d.Alternate != "" || d.Details != nil {
			p.chatReasoning(d.Reasoning, d.Alternate, d.Details)
		}
		if len(d.Content) > 0 {
			if err := p.chatContent(d.Content); err != nil {
				return p.parts, err
			}
		}
		if choice.FinishReason == "content_filter" || choice.FinishReason == "sensitive" {
			p.calls = nil
			p.reason = models.FinishReasonBlocked
			if event.Usage != nil && !event.Usage.usage().Empty() {
				p.usage = event.Usage.usage()
			}
			return p.parts, nil
		}
		if p.reason != "" && len(d.ToolCalls) > 0 {
			return nil, p.invalid("tool data after Chat finish", nil)
		}
		indices := map[string]int{}
		for i, acc := range p.calls {
			if acc.id != "" {
				indices[acc.id] = i
			}
		}
		next := len(p.calls)
		for i := range d.ToolCalls {
			call := &d.ToolCalls[i]
			if call.Index == nil {
				index, known := indices[call.ID]
				if call.ID == "" {
					if next == 0 {
						return p.parts, p.invalid("missing Chat tool identity", nil)
					}
					index = p.lastIndex
				} else if !known {
					index = next
				}
				call.Index = &index
			}
			if *call.Index < 0 || *call.Index > 1<<20 {
				return p.parts, p.invalid("invalid Chat tool call index", nil)
			}
			p.lastIndex = *call.Index
			next = max(next, p.lastIndex+1)
			if call.ID != "" {
				if prev, ok := indices[call.ID]; ok && prev != p.lastIndex {
					return nil, p.invalid("duplicate Chat tool identity", nil)
				}
				indices[call.ID] = p.lastIndex
			}
		}
		sort.SliceStable(choice.Delta.ToolCalls, func(i, j int) bool {
			return *choice.Delta.ToolCalls[i].Index < *choice.Delta.ToolCalls[j].Index
		})
		for _, call := range choice.Delta.ToolCalls {
			acc := p.calls[*call.Index]
			if acc == nil {
				acc = &chatCall{}
				p.calls[*call.Index] = acc
			}
			if call.ID != "" {
				if acc.id != "" && acc.id != call.ID {
					return nil, p.invalid("changed Chat tool identity", nil)
				}
				acc.id = call.ID
			}
			if call.Extra != nil {
				acc.metadata = models.Meta{"extra_content": call.Extra}
			}
			if call.Function.Name != "" {
				acc.name = call.Function.Name
			}
			if !acc.started && acc.id != "" {
				p.toolStart(acc.id, acc.name, acc.metadata)
				acc.started = true
				if acc.args.Len() > 0 {
					p.toolDelta(acc.id, acc.args.String())
				}
			}
			if fragment := call.Function.Arguments; fragment != "" {
				acc.args.WriteString(fragment)
				if acc.started {
					p.toolDelta(acc.id, fragment)
				}
			}
		}
		if choice.FinishReason != "" {
			var ordered []*contentBlock
			for index := 0; len(p.calls) > 0; index++ {
				acc := p.calls[index]
				if acc == nil {
					return p.parts, p.invalid("non-contiguous Chat tool call indices", nil)
				}
				input, err := decodeArgs(acc.args.String())
				if err != nil {
					return p.parts, p.invalid("invalid tool arguments", err)
				}
				if acc.id == "" || acc.name == "" {
					return p.parts, p.invalid("missing Chat tool identity", nil)
				}
				p.tool(models.ToolCallPart{CallID: acc.id, Name: acc.name, Input: input, ProviderMetadata: acc.metadata}, acc.args.String(), acc.started)
				ordered = append(ordered, p.blockByID["tool:"+acc.id])
				delete(p.calls, index)
			}
			// Tool deltas can arrive out of index order. Keep their native order
			// without moving the surrounding text and reasoning blocks.
			next := 0
			for i, block := range p.blocks {
				if block.kind == "tool" && next < len(ordered) {
					p.blocks[i] = ordered[next]
					next++
				}
			}
			switch choice.FinishReason {
			case "stop", "end":
				p.reason = models.FinishReasonStop
			case "length", "model_context_window_exceeded":
				p.reason = models.FinishReasonMaxTokens
			case "tool_calls", "function_call":
				p.reason = models.FinishReasonToolCalls
			default:
				return p.parts, p.invalid("invalid Chat finish reason", fmt.Errorf("finish reason %q", choice.FinishReason))
			}
			if len(p.tools) > 0 && p.reason == models.FinishReasonStop {
				p.reason = models.FinishReasonToolCalls
			}
		}
	}
	if event.Usage != nil && !event.Usage.usage().Empty() {
		p.usage = event.Usage.usage()
	}
	return p.parts, nil
}

func (p *chatParser) chatContent(raw json.RawMessage) error {
	if raw[0] != '[' {
		var text string
		if err := p.decode(string(raw), &text); err != nil {
			return err
		}
		if text != "" {
			p.textDelta(p.segment("text"), text)
		}
		return nil
	}
	var parts []struct {
		Type, Text string
		Thinking   []map[string]any
	}
	if err := p.decode(string(raw), &parts); err != nil {
		return err
	}
	for _, part := range parts {
		switch part.Type {
		case "text":
			p.textDelta(p.segment("text"), part.Text)
		case "thinking":
			id := p.segment("reasoning")
			b := p.block("reasoning", id)
			meta, _ := b.metadata["chat"].(map[string]any)
			chunks, _ := meta["thinking"].([]map[string]any)
			for _, chunk := range part.Thinking {
				text, _ := chunk["text"].(string)
				p.reasoningDelta(id, text)
			}
			b.metadata = models.Meta{"chat": map[string]any{"thinking": append(chunks, part.Thinking...)}}
		default:
			return p.invalid("unsupported Chat content part", nil)
		}
	}
	return nil
}

func (p *chatParser) End() ([]models.StreamPart, error) {
	p.parts = nil
	// Compatible endpoints can end after finish_reason; usage may arrive after that frame.
	if p.finish == "" && p.reason != "" && len(p.calls) == 0 {
		p.complete(p.reason)
	}
	return p.parts, nil
}
