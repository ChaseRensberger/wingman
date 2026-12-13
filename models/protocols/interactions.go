package protocols

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

type Interactions struct{}

func (Interactions) ID() string { return string(models.APIGoogleInteractions) }
func (Interactions) LoweredOptions(models.Request) models.LoweredOptions {
	return models.LoweredOptions{}
}

func interactionContent(content models.Content) []any {
	var out []any
	for _, part := range content {
		switch p := part.(type) {
		case models.TextPart:
			out = append(out, map[string]any{"type": "text", "text": p.Text})
		case models.ImagePart:
			image := map[string]any{"type": "image", "mime_type": imageMediaType(p)}
			if p.Base64 != "" {
				image["data"] = p.Base64
			} else {
				image["uri"] = p.URL
			}
			out = append(out, image)
		}
	}
	return out
}

func (Interactions) Body(info models.ModelInfo, req models.Request) (map[string]any, error) {
	input := []any{}
	for _, msg := range replayMessages(info, req.Messages) {
		kind := "user_input"
		if msg.Role == models.RoleAssistant {
			kind = "model_output"
		}
		var content models.Content
		flush := func() {
			if len(content) > 0 {
				input = append(input, map[string]any{"type": kind, "content": interactionContent(content)})
				content = nil
			}
		}
		signed := false
		for _, part := range msg.Content {
			step := map[string]any{}
			switch p := part.(type) {
			case models.TextPart, models.ImagePart:
				content = append(content, part)
				continue
			case models.ReasoningPart:
				step["type"] = "thought"
				if p.Encrypted != "" {
					step["signature"] = p.Encrypted
					signed = true
				}
				if p.Reasoning != "" {
					step["summary"] = []any{map[string]any{"type": "text", "text": p.Reasoning}}
				}
			case models.ToolCallPart:
				step = map[string]any{"type": "function_call", "id": p.CallID, "name": p.Name, "arguments": p.Input}
				g, _ := p.ProviderMetadata["google"].(map[string]any)
				if sig, _ := g["interaction_signature"].(string); sig != "" {
					step["signature"] = sig
					signed = true
				} else if !signed {
					step["signature"] = "skip_thought_signature_validator"
				}
			case models.ToolResultPart:
				var result any = toolResultText(p)
				if p.Structured != nil && len(p.Output) == 0 {
					result = p.Structured
				}
				for _, v := range p.Output {
					if _, ok := v.(models.ImagePart); ok {
						parts := interactionContent(p.Output)
						if p.Structured != nil {
							parts = append(parts, map[string]any{"type": "text", "text": encodeJSON(p.Structured)})
						}
						result = parts
						break
					}
				}
				step = map[string]any{"type": "function_result", "call_id": p.CallID, "name": p.Name, "result": result}
				if p.IsError {
					step["is_error"] = true
				}
			default:
				continue
			}
			flush()
			input = append(input, step)
		}
		flush()
	}
	body := map[string]any{"model": info.ID, "input": input, "stream": true, "store": false}
	if req.System != "" {
		body["system_instruction"] = req.System
	}
	config := map[string]any{}
	addGeneration(config, req, "max_output_tokens")
	if stop, ok := config["stop"]; ok {
		config["stop_sequences"] = stop
		delete(config, "stop")
	}
	if req.Generation.ReasoningEffort != "" {
		config["thinking_level"] = req.Generation.ReasoningEffort
	}
	if req.Capabilities.Thinking {
		config["thinking_summaries"] = "auto"
	}
	if len(req.Tools) > 0 {
		tools := []any{}
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": googleSchema(tool.InputSchema)})
		}
		body["tools"] = tools
		switch req.ToolChoice {
		case "":
		case models.ToolChoiceNone, models.ToolChoiceAuto:
			config["tool_choice"] = string(req.ToolChoice)
		case models.ToolChoiceRequired:
			config["tool_choice"] = "any"
		default:
			config["tool_choice"] = map[string]any{"allowed_tools": map[string]any{"mode": "any", "tools": []string{string(req.ToolChoice)}}}
		}
	}
	if len(config) > 0 {
		body["generation_config"] = config
	}
	if f := outputFormat(req); f.Type == "json_schema" {
		body["response_format"] = map[string]any{"type": "text", "mime_type": "application/json", "schema": googleSchema(f.Schema)}
	}
	return body, nil
}

type interactionStep struct {
	Type, ID, Name, Signature string
	Content, Summary          []struct{ Type, Text string }
	Arguments                 map[string]any
	raw                       strings.Builder
}
type interactionsParser struct {
	state
	steps map[int]*interactionStep
	googleCheckpoint
	interactionID string
}

func (p *interactionsParser) Recover(original map[string]any) (map[string]any, []models.StreamPart) {
	p.parts = nil
	if !p.safe || p.hop >= 32 || p.closeSteps() != nil {
		return nil, nil
	}
	p.resume = true
	return p.Continuation(original), p.parts
}

func (p *interactionsParser) Continuation(original map[string]any) map[string]any {
	if !p.advance(p.usage) {
		return nil
	}
	p.interactionID = ""
	next := route.Overlay(original, map[string]any{"continuation_token": p.token})
	if original["store"] == true && p.owner != "" {
		delete(next, "input")
		next["previous_interaction_id"] = p.owner
	}
	return next
}

func (Interactions) NewParser(info models.ModelInfo) route.Parser {
	return &interactionsParser{state: state{info: info}, steps: map[int]*interactionStep{}}
}

type interactionUsage struct {
	Input   int `json:"total_input_tokens"`
	Output  int `json:"total_output_tokens"`
	Thought int `json:"total_thought_tokens"`
	Cached  int `json:"total_cached_tokens"`
	Total   int `json:"total_tokens"`
}

func (p *interactionsParser) Step(frame route.Frame) ([]models.StreamPart, error) {
	p.parts = nil
	var e struct {
		Type  string `json:"event_type"`
		Token string `json:"continuation_token"`
		Owner string `json:"interaction_id"`
		Error json.RawMessage
		Index int
		Step  *interactionStep
		Delta struct {
			Type, Text, Arguments, Signature string
			Content                          struct{ Text string }
		}
		Interaction struct {
			ID, Status string
			Token      string `json:"continuation_token"`
			Usage      *interactionUsage
			Errors     []struct{ Code any }
		}
		Usage *interactionUsage
	}
	if err := p.decode(frame.Data, &e); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("step-%d-%d", p.hop, e.Index)
	if e.Interaction.ID != "" {
		p.interactionID = e.Interaction.ID
	}
	if e.Owner != "" {
		p.interactionID = e.Owner
	}
	step := p.steps[e.Index]
	u := e.Interaction.Usage
	if u == nil {
		u = e.Usage
	}
	if u != nil {
		p.usage = p.combined(models.Usage{InputTokens: u.Input, OutputTokens: u.Output + u.Thought, ReasoningTokens: u.Thought, CachedInputTokens: u.Cached, TotalTokens: u.Total})
	}
	switch e.Type {
	case "interaction.status_update":
		p.remember(e.Token, p.interactionID)
	case "step.start":
		p.safe = false
		if step != nil || e.Step == nil {
			return nil, p.invalid("invalid Interactions step start", nil)
		}
		step = e.Step
		p.steps[e.Index] = step
		switch step.Type {
		case "model_output":
			p.block("text", id)
			for _, c := range step.Content {
				if c.Type != "text" {
					return nil, p.invalid("unsupported Interactions output", nil)
				}
				p.textDelta(id, c.Text)
			}
		case "thought":
			p.block("reasoning", id)
			for _, c := range step.Summary {
				p.reasoningDelta(id, c.Text)
			}
		case "function_call":
			if step.ID == "" || step.Name == "" || p.blockByID["tool:"+step.ID] != nil {
				return nil, p.invalid("invalid Interactions tool call", nil)
			}
			p.toolStart(step.ID, step.Name, nil)
			if len(step.Arguments) > 0 {
				step.raw.WriteString(encodeJSON(step.Arguments))
				p.toolDelta(step.ID, step.raw.String())
			}
		default:
			return nil, p.invalid("unsupported Interactions step", nil)
		}
	case "step.delta":
		p.safe = false
		if step == nil {
			return nil, p.invalid("Interactions delta without step", nil)
		}
		d := e.Delta
		switch {
		case d.Type == "text" && step.Type == "model_output":
			p.textDelta(id, d.Text)
		case d.Type == "thought_summary" && step.Type == "thought":
			p.reasoningDelta(id, d.Content.Text)
		case d.Type == "thought_signature":
			step.Signature = d.Signature
		case d.Type == "arguments_delta" && step.Type == "function_call":
			step.raw.WriteString(d.Arguments)
			p.toolDelta(step.ID, d.Arguments)
		case d.Type == "text_annotation_delta":
		default:
			return nil, p.invalid("unexpected Interactions delta", nil)
		}
	case "step.stop":
		if step == nil {
			return nil, p.invalid("Interactions stop without step", nil)
		}
		delete(p.steps, e.Index)
		var meta models.Meta
		if step.Signature != "" {
			meta = models.Meta{"google": map[string]any{"interaction_signature": step.Signature}}
		}
		switch step.Type {
		case "model_output":
			p.block("text", id).metadata = meta
			p.endBlock("text", id)
		case "thought":
			if meta != nil {
				p.reasoningState(id, step.Signature, meta)
			}
			p.endBlock("reasoning", id)
		case "function_call":
			p.safe = false
			raw := step.raw.String()
			args, err := decodeArgs(raw)
			if err != nil {
				return nil, p.invalid("invalid Interactions tool arguments", err)
			}
			p.tool(models.ToolCallPart{CallID: step.ID, Name: step.Name, Input: args, ProviderMetadata: meta}, raw, true)
		}
	case "error":
		var detail struct {
			Code      any
			ErrorType string `json:"error_type"`
		}
		_ = json.Unmarshal(e.Error, &detail)
		code, _ := detail.Code.(string)
		if code == "" {
			code = detail.ErrorType
		}
		return nil, googleFailure(p.info.Provider, code, frame.Data)
	case "interaction.completed":
		reason := models.FinishReasonStop
		switch e.Interaction.Status {
		case "requires_continuation":
			if e.Interaction.Token != "" {
				if e.Interaction.Token != p.token && p.seen[e.Interaction.Token] {
					return nil, p.invalid("repeated Interactions continuation", nil)
				}
				p.remember(e.Interaction.Token, p.interactionID)
			}
			if !p.safe || p.hop >= 32 {
				return nil, p.invalid("invalid Interactions continuation", nil)
			}
			if err := p.closeSteps(); err != nil {
				return nil, err
			}
			p.resume = true
			return p.parts, nil
		case "failed", "cancelled":
			for _, detail := range e.Interaction.Errors {
				if code, _ := detail.Code.(string); code != "" {
					return nil, googleFailure(p.info.Provider, code, frame.Data)
				}
			}
			return nil, googleFailure(p.info.Provider, "", frame.Data)
		case "completed":
			if len(p.tools) > 0 {
				reason = models.FinishReasonToolCalls
			}
		case "requires_action":
			reason = models.FinishReasonToolCalls
		case "incomplete":
			reason = models.FinishReasonMaxTokens
		default:
			return nil, p.invalid("unexpected Interactions terminal status", nil)
		}
		if err := p.closeSteps(); err != nil {
			return nil, err
		}
		if e.Interaction.ID != "" {
			p.emit(models.ResponseMetadataPart{Meta: models.Meta{"interaction_id": e.Interaction.ID}})
		}
		p.complete(reason)
	}
	return p.parts, nil
}

func (p *interactionsParser) closeSteps() error {
	for _, step := range p.steps {
		if step.Type == "function_call" {
			return p.invalid("unfinished Interactions steps", nil)
		}
	}
	for index, step := range p.steps {
		if step.Signature != "" {
			id := fmt.Sprintf("step-%d-%d", p.hop, index)
			meta := models.Meta{"google": map[string]any{"interaction_signature": step.Signature}}
			if step.Type == "thought" {
				p.reasoningState(id, step.Signature, meta)
			} else {
				p.block("text", id).metadata = meta
			}
		}
	}
	for _, block := range p.blocks {
		if block.kind != "tool" {
			p.endBlock(block.kind, block.id)
		}
	}
	clear(p.steps)
	return nil
}

func googleFailure(provider, code, raw string) error {
	err := models.ClassifyProviderFailure(provider, 0, raw)
	switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(code)), "-", "_") {
	case "safety", "recitation", "prohibited_content", "spii", "blocklist", "image_safety", "image_prohibited_content", "image_recitation", "content_blocked":
		err.Category, err.Retryable, err.Message = models.ErrorContentPolicy, false, "provider content policy rejected the request"
	case "malformed_function_call", "malformed_tool_call", "unexpected_tool_call", "malformed_response":
		err.Category, err.Classification, err.Retryable, err.Message = models.ErrorProvider, "incomplete-stream", true, "provider returned malformed output"
	case "missing_thought_signature", "too_many_tool_calls", "no_image":
		err.Category, err.Retryable, err.Message = models.ErrorInvalidRequest, false, "provider rejected the requested output"
	}
	return err
}
