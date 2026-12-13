package protocols

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

// Responses implements the reusable Responses wire protocol.
type Responses struct{}

// ID returns the protocol identifier.
func (Responses) ID() string { return "openai_responses" }

// LoweredOptions reports automatic reasoning summaries.
func (Responses) LoweredOptions(req models.Request) models.LoweredOptions {
	return models.LoweredOptions{ReasoningSummaryAuto: req.Capabilities.Thinking}
}

func freeformField(tool models.ToolDef) string {
	var schema struct {
		Type       string
		Properties map[string]struct{ Type string }
		Required   []string
	}
	data, err := json.Marshal(tool.InputSchema)
	if err != nil || json.Unmarshal(data, &schema) != nil || schema.Type != "object" || len(schema.Properties) != 1 || len(schema.Required) != 1 {
		return ""
	}
	field := schema.Required[0]
	if schema.Properties[field].Type != "string" {
		return ""
	}
	return field
}

// Body converts a common request into a Responses request.
func (Responses) Body(info models.ModelInfo, req models.Request) (map[string]any, error) {
	custom := map[string]bool{}
	freeform := map[string]string{}
	for _, tool := range req.Tools {
		if tool.Freeform {
			field := freeformField(tool)
			if field == "" {
				return nil, fmt.Errorf("freeform tool %q requires exactly one required string parameter", tool.Name)
			}
			freeform[tool.Name] = field
		}
	}
	input := make([]any, 0, len(req.Messages)+1)
	if req.System != "" {
		input = append(input, map[string]any{"role": "system", "content": req.System})
	}
	for _, msg := range replayMessages(info, req.Messages) {
		switch msg.Role {
		case models.RoleUser:
			content := []any{}
			for _, part := range msg.Content {
				switch p := part.(type) {
				case models.TextPart:
					content = append(content, map[string]any{"type": "input_text", "text": p.Text})
				case models.ImagePart:
					if url := imageURL(p); url != "" {
						content = append(content, map[string]any{"type": "input_image", "image_url": url})
					}
				}
			}
			input = append(input, map[string]any{"role": "user", "content": content})
		case models.RoleAssistant:
			texts := []any{}
			phase := ""
			flushText := func() {
				if len(texts) > 0 {
					item := map[string]any{"role": "assistant", "content": texts}
					if phase != "" {
						item["phase"] = phase
					}
					input = append(input, item)
					texts = nil
				}
			}
			for _, part := range msg.Content {
				switch p := part.(type) {
				case models.TextPart:
					meta, _ := p.ProviderMetadata["openai"].(map[string]any)
					next, _ := meta["phase"].(string)
					if next != phase {
						flushText()
						phase = next
					}
					texts = append(texts, map[string]any{"type": "output_text", "text": p.Text})
				case models.ReasoningPart:
					flushText()
					metadata, _ := p.ProviderMetadata["openai"].(map[string]any)
					if metadata["compaction"] == true && p.Encrypted != "" {
						input = append(input, map[string]any{"type": "compaction", "encrypted_content": p.Encrypted})
						continue
					}
					if id, _ := metadata["item_id"].(string); id == "" || p.Encrypted == "" || metadata["reasoning_encrypted_content"] != p.Encrypted {
						continue
					}
					summary := []any{}
					if p.Reasoning != "" {
						summary = append(summary, map[string]any{"type": "summary_text", "text": p.Reasoning})
					}
					input = append(input, map[string]any{"type": "reasoning", "summary": summary, "encrypted_content": p.Encrypted})
				case models.ToolCallPart:
					flushText()
					meta, _ := p.ProviderMetadata["openai"].(map[string]any)
					if field := freeform[p.Name]; meta["custom"] == true || field != "" {
						if saved, _ := meta["field"].(string); saved != "" {
							field = saved
						} else if field == "" {
							field = "input"
						}
						raw, ok := p.Input[field].(string)
						if !ok {
							return nil, fmt.Errorf("freeform tool %q requires string input %q", p.Name, field)
						}
						custom[p.CallID] = true
						input = append(input, map[string]any{"type": "custom_tool_call", "call_id": p.CallID, "name": p.Name, "input": raw})
						continue
					}
					input = append(input, map[string]any{"type": "function_call", "call_id": p.CallID, "name": p.Name, "arguments": encodeJSON(p.Input)})
				}
			}
			flushText()
		case models.RoleTool:
			for _, result := range toolResults(msg.Content) {
				var output any = toolResultText(result)
				parts := []any{}
				hasImage := false
				for _, part := range result.Output {
					switch p := part.(type) {
					case models.TextPart:
						parts = append(parts, map[string]any{"type": "input_text", "text": p.Text})
					case models.ImagePart:
						if imageURL(p) != "" {
							hasImage = true
							parts = append(parts, map[string]any{"type": "input_image", "image_url": imageURL(p)})
						}
					}
				}
				if hasImage {
					if result.Structured != nil {
						parts = append(parts, map[string]any{"type": "input_text", "text": encodeJSON(result.Structured)})
					}
					output = parts
				}
				kind := "function_call_output"
				if custom[result.CallID] {
					kind = "custom_tool_call_output"
				}
				input = append(input, map[string]any{"type": kind, "call_id": result.CallID, "output": output})
			}
		}
	}
	body := map[string]any{"model": info.ID, "input": input, "stream": true}
	if req.Capabilities.Thinking {
		body["reasoning"] = map[string]any{"summary": "auto"}
		body["include"] = []string{"reasoning.encrypted_content"}
	}
	if req.Generation.ReasoningEffort != "" {
		body = route.Overlay(body, map[string]any{"reasoning": map[string]any{"effort": req.Generation.ReasoningEffort}})
	}
	if len(req.Tools) > 0 {
		tools := []any{}
		for _, tool := range req.Tools {
			if tool.Freeform {
				tools = append(tools, map[string]any{"type": "custom", "name": tool.Name, "description": tool.Description})
				continue
			}
			tools = append(tools, map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": tool.InputSchema})
		}
		body["tools"] = tools
	}
	switch req.ToolChoice {
	case "", models.ToolChoiceAuto:
	case models.ToolChoiceNone, models.ToolChoiceRequired:
		body["tool_choice"] = string(req.ToolChoice)
	default:
		kind := "function"
		if freeform[string(req.ToolChoice)] != "" {
			kind = "custom"
		}
		body["tool_choice"] = map[string]any{"type": kind, "name": string(req.ToolChoice)}
	}
	format := outputFormat(req)
	if format.Type != "" {
		value := map[string]any{"type": format.Type}
		if format.Type == "json_schema" {
			value["name"], value["schema"], value["strict"] = defaultName(format.Name), format.Schema, format.Strict
		}
		body["text"] = map[string]any{"format": value}
	}
	addGeneration(body, req, "max_output_tokens")
	delete(body, "stop")
	return body, nil
}

// NewParser creates isolated state for one Responses stream.
func (Responses) NewParser(info models.ModelInfo) route.Parser {
	return &responsesParser{state: state{info: info}, arguments: map[string]*strings.Builder{}, calls: map[string]string{}}
}

type responsesParser struct {
	state
	freeform  map[string]string
	slots     map[int]string
	phases    map[string]string
	refused   bool
	arguments map[string]*strings.Builder
	calls     map[string]string
}

func (p *responsesParser) SetTools(tools []models.ToolDef) {
	for _, tool := range tools {
		if tool.Freeform {
			if p.freeform == nil {
				p.freeform = map[string]string{}
			}
			p.freeform[tool.Name] = freeformField(tool)
		}
	}
}

type responseContent struct{ Type, Text, Refusal string }
type responsesEvent struct {
	Error         json.RawMessage
	Status        any
	StatusCode    any  `json:"status_code"`
	OutputIndex   *int `json:"output_index"`
	Text, Refusal string
	Type          string          `json:"type"`
	Delta         string          `json:"delta"`
	ItemID        string          `json:"item_id"`
	ContentIndex  int             `json:"content_index"`
	Part          responseContent `json:"part"`
	Item          struct {
		Phase            string
		Input            *string
		Content          []responseContent
		Summary          []responseContent
		Type             string `json:"type"`
		ID               string `json:"id"`
		CallID           string `json:"call_id"`
		Name             string `json:"name"`
		Arguments        string `json:"arguments"`
		EncryptedContent string `json:"encrypted_content"`
	} `json:"item"`
	Response struct {
		IncompleteDetails struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
			InputDetails struct {
				Cached int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			OutputDetails struct {
				Reasoning int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	} `json:"response"`
}

func reasoningText(parts []responseContent, kind string) string {
	var texts []string
	for _, part := range parts {
		if part.Type == kind && part.Text != "" {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

func (p *responsesParser) reconcile(kind, id, text string) {
	b := p.block(kind, id)
	if b.text.String() == text {
		return
	}
	if b.text.Len() == 0 {
		if kind == "text" {
			p.textDelta(id, text)
		} else {
			p.reasoningDelta(id, text)
		}
		return
	}
	b.text.Reset()
	b.text.WriteString(text)
	b.replacement = &text
}

func (p *responsesParser) responseText(item string, index int, text string, done bool) {
	id := responsesTextID(item, index)
	if done && text == "" && p.blockByID["text:"+id] == nil {
		return
	}
	block := p.block("text", id)
	if phase := p.phases[item]; phase != "" {
		block.metadata = models.Meta{"openai": map[string]any{"phase": phase}}
	}
	if done {
		p.reconcile("text", id, text)
		return
	}
	p.textDelta(id, text)
}

func (p *responsesParser) Step(frame route.Frame) ([]models.StreamPart, error) {
	p.parts = nil
	if frame.Data == "[DONE]" {
		return nil, nil
	}
	var event responsesEvent
	if err := p.decode(frame.Data, &event); err != nil {
		return nil, err
	}
	if event.Type == "" && len(event.Error) != 0 && string(event.Error) != "null" {
		event.Type = "error"
	}
	if event.OutputIndex != nil {
		index := *event.OutputIndex
		if event.Type == "response.output_item.added" && event.Item.ID != "" {
			if p.slots == nil {
				p.slots = map[int]string{}
			}
			p.slots[index] = event.Item.ID
		}
		if event.Item.ID == "" {
			event.Item.ID = p.slots[index]
		}
		if event.ItemID == "" {
			event.ItemID = p.slots[index]
		}
	}
	if phase := event.Item.Phase; phase == "commentary" || phase == "final_answer" {
		if p.phases == nil {
			p.phases = map[string]string{}
		}
		p.phases[event.Item.ID] = phase
	}
	switch event.Type {
	case "response.failed", "error":
		for _, v := range []any{event.StatusCode, event.Status} {
			if status, err := strconv.Atoi(fmt.Sprint(v)); err == nil && status >= 400 && status < 600 {
				return nil, models.ClassifyProviderFailure(p.info.Provider, status, frame.Data)
			}
		}
		return nil, models.ClassifyProviderFailure(p.info.Provider, 0, frame.Data)
	case "response.output_item.added":
		switch item := event.Item; item.Type {
		case "reasoning":
			p.block("reasoning", responsesReasoningID(item.ID))
		case "function_call", "custom_tool_call":
			if item.ID == "" || item.CallID == "" || p.arguments[item.ID] != nil || p.blockByID["tool:"+item.CallID] != nil {
				return nil, p.invalid("invalid Responses tool identity", nil)
			}
			p.calls[item.ID] = item.CallID
			p.arguments[item.ID] = &strings.Builder{}
			p.toolStart(item.CallID, item.Name, nil)
		}
	case "response.content_part.added", "response.content_part.done":
		if event.Part.Type == "output_text" || event.Part.Type == "refusal" {
			done := event.Type == "response.content_part.done"
			if event.Part.Type == "refusal" {
				p.refused = true
			}
			if b := p.blockByID["text:"+responsesTextID(event.ItemID, event.ContentIndex)]; !done || b == nil || b.text.Len() == 0 {
				p.responseText(event.ItemID, event.ContentIndex, event.Part.Text+event.Part.Refusal, done)
			}
		}
	case "response.output_text.delta", "response.refusal.delta", "response.output_text.done", "response.refusal.done":
		if strings.HasPrefix(event.Type, "response.refusal.") {
			p.refused = true
		}
		done := strings.HasSuffix(event.Type, ".done")
		if b := p.blockByID["text:"+responsesTextID(event.ItemID, event.ContentIndex)]; !done || b == nil || b.text.Len() == 0 {
			p.responseText(event.ItemID, event.ContentIndex, event.Delta+event.Text+event.Refusal, done)
		}
	case "response.reasoning_summary_text.done", "response.reasoning_text.done":
		id := responsesReasoningID(event.ItemID)
		if b := p.blockByID["reasoning:"+id]; b == nil || b.text.Len() == 0 {
			p.reasoningDelta(id, event.Text)
		}
	case "response.reasoning_text.delta", "response.reasoning_summary.delta", "response.reasoning_summary_text.delta":
		p.reasoningDelta(responsesReasoningID(event.ItemID), event.Delta)
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if event.ItemID == "" {
			break
		}
		if p.arguments[event.ItemID] == nil {
			p.arguments[event.ItemID] = &strings.Builder{}
		}
		p.arguments[event.ItemID].WriteString(event.Delta)
		if callID, ok := p.calls[event.ItemID]; ok {
			p.toolDelta(callID, event.Delta)
		}
	case "response.output_item.done":
		item := event.Item
		if item.Type == "function_call" || item.Type == "custom_tool_call" {
			if id := p.calls[item.ID]; id != "" {
				if item.CallID != "" && item.CallID != id {
					return nil, p.invalid("changed Responses call ID", nil)
				}
				item.CallID = id
				if item.Name == "" {
					item.Name = p.blockByID["tool:"+id].call.Name
				}
			}
			if item.CallID == "" || item.Name == "" {
				return nil, p.invalid("missing Responses tool identity", nil)
			}
			if b := p.blockByID["tool:"+item.CallID]; b != nil && b.closed {
				return nil, p.invalid("duplicate Responses tool call", nil)
			}
		}
		if item.Type == "message" {
			for i, c := range item.Content {
				if c.Type != "output_text" && c.Type != "refusal" {
					continue
				}
				if c.Type == "refusal" {
					p.refused = true
				}
				p.responseText(item.ID, i, c.Text+c.Refusal, true)
				p.endBlock("text", responsesTextID(item.ID, i))
			}
		}
		if item.Type == "compaction" {
			if item.EncryptedContent == "" {
				return p.parts, p.invalid("missing compaction content", nil)
			}
			id := responsesReasoningID(item.ID)
			p.reasoningState(id, item.EncryptedContent, models.Meta{"openai": map[string]any{"compaction": true, "item_id": item.ID}})
			p.endBlock("reasoning", id)
		}
		if item.Type == "custom_tool_call" {
			raw := ""
			if item.Input != nil {
				raw = *item.Input
			} else if p.arguments[item.ID] != nil {
				raw = p.arguments[item.ID].String()
			}
			_, started := p.calls[item.ID]
			if started && p.arguments[item.ID].Len() == 0 && raw != "" {
				p.toolDelta(item.CallID, raw)
			}
			field := p.freeform[item.Name]
			if field == "" {
				field = "input"
			}
			meta := models.Meta{"openai": map[string]any{"custom": true, "field": field}}
			p.tool(models.ToolCallPart{CallID: item.CallID, Name: item.Name, Input: map[string]any{field: raw}, ProviderMetadata: meta}, raw, started)
			delete(p.arguments, item.ID)
			delete(p.calls, item.ID)
		}
		if item.Type == "reasoning" {
			id := responsesReasoningID(item.ID)
			text := reasoningText(item.Summary, "summary_text")
			if text == "" {
				text = reasoningText(item.Content, "reasoning_text")
			}
			if text != "" {
				p.reconcile("reasoning", id, text)
			}
			p.reasoningState(id, item.EncryptedContent, models.Meta{"openai": map[string]any{"item_id": item.ID, "reasoning_encrypted_content": item.EncryptedContent}})
			p.endBlock("reasoning", id)
		}
		if item.Type == "function_call" {
			raw := item.Arguments
			if raw == "" && p.arguments[item.ID] != nil {
				raw = p.arguments[item.ID].String()
			}
			input, err := decodeArgs(raw)
			if err != nil {
				return p.parts, p.invalid("invalid tool arguments", err)
			}
			_, started := p.calls[item.ID]
			if started && p.arguments[item.ID].Len() == 0 && raw != "" {
				p.toolDelta(item.CallID, raw)
			}
			p.tool(models.ToolCallPart{CallID: item.CallID, Name: item.Name, Input: input}, raw, started)
			delete(p.arguments, item.ID)
			delete(p.calls, item.ID)
		}
	case "response.completed", "response.incomplete":
		usage := event.Response.Usage
		p.usage = models.Usage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, TotalTokens: usage.TotalTokens, CachedInputTokens: usage.InputDetails.Cached, ReasoningTokens: usage.OutputDetails.Reasoning}
		if len(p.arguments) > 0 {
			return p.parts, p.invalid("incomplete tool call at end of stream", nil)
		}
		reason := models.FinishReasonStop
		if p.refused {
			reason = models.FinishReasonBlocked
		}
		if event.Type == "response.incomplete" {
			reason = models.FinishReasonError
		}
		switch event.Response.IncompleteDetails.Reason {
		case "reasoning_deadline_exceeded":
			reason = models.FinishReasonStop
		case "max_output_tokens":
			reason = models.FinishReasonMaxTokens
		case "content_filter":
			reason = models.FinishReasonBlocked
		}
		if len(p.tools) > 0 && reason == models.FinishReasonStop {
			reason = models.FinishReasonToolCalls
		}
		p.complete(reason)
	}
	return p.parts, nil
}

func responsesTextID(itemID string, index int) string {
	return fmt.Sprintf("text-%s-%d", itemID, index)
}

func responsesReasoningID(itemID string) string {
	if itemID == "" {
		return "reasoning-0"
	}
	return itemID
}
