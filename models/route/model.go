package route

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/chaserensberger/wingman/models"
)

// Prepare converts a common request without dispatching it or resolving secrets.
func (m *Model) Prepare(ctx context.Context, req models.Request) (*models.PreparedRequest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req.Messages = models.ExpandToolMessages(models.NormalizeMessages(req.Messages))
	body, err := m.Route.Protocol.Body(m.Info_, req)
	if err != nil {
		return nil, err
	}
	body = Overlay(body, m.Variant.ProviderOptions)
	body = Overlay(body, m.Variant.HTTP.Body)
	body = Overlay(body, req.ProviderOptions[m.Info_.Provider])
	body = Overlay(body, req.HTTP.Body)
	if m.Route.Body != nil {
		body = m.Route.Body(body)
	}
	headers := mergeHeaders(map[string]string{"content-type": "application/json"}, m.Variant.HTTP.Headers, req.HTTP.Headers, m.Route.Headers)
	if m.Info_.API == models.APIAnthropicMessages {
		betas := []string{}
		if headers["anthropic-beta"] != "" {
			betas = append(betas, headers["anthropic-beta"])
		}
		if m.Info_.Provider == "anthropic" {
			betas = append(betas, "interleaved-thinking-2025-05-14")
		}
		if body["context_management"] != nil || hasCompaction(req.Messages) {
			betas = append(betas, "compact-2026-01-12")
		}
		if len(betas) > 0 {
			headers["anthropic-beta"] = strings.Join(betas, ",")
		}
	}
	return &models.PreparedRequest{
		Model: models.ModelRef{Provider: m.Info_.Provider, ID: m.Info_.ID, Variant: m.Variant.ID, API: m.Info_.API, BaseURL: m.Route.Endpoint.BaseURL, Env: m.Info_.Env, ContextWindow: m.Info_.ContextWindow, MaxOutput: m.Info_.MaxOutput, Capabilities: m.Info_.Capabilities},
		API:   m.Info_.API, URL: m.Route.URL(MergeStrings(m.Variant.HTTP.Query, req.HTTP.Query)), Headers: headers, Body: body,
		Metadata: map[string]any{"route": m.Route.ID, "protocol": m.Route.Protocol.ID()},
	}, nil
}

func hasCompaction(messages []models.Message) bool {
	for _, msg := range messages {
		for _, part := range msg.Content {
			if r, ok := part.(models.ReasoningPart); ok {
				meta, _ := r.ProviderMetadata["anthropic"].(map[string]any)
				if meta["compaction"] == true {
					return true
				}
			}
		}
	}
	return false
}

// Stream dispatches a request and validates the normalized protocol lifecycle.
func (m *Model) Stream(ctx context.Context, req models.Request) (*models.EventStream[models.StreamPart, *models.Message], error) {
	prepared, err := m.Prepare(ctx, req)
	if err != nil {
		failure := &models.ProviderError{Provider: m.Info_.Provider, Category: models.ErrorInvalidRequest, Message: "provider request preparation failed", Cause: err}
		if ctx.Err() != nil {
			failure = transportError(m.Info_.Provider, ctx.Err())
		}
		captureDiagnostic(failure, nil, nil, nil, "prepare", "", false)
		return nil, failure
	}
	resp, err := m.Route.Transport.Open(ctx, m.Route, prepared)
	if err != nil {
		var failure *models.ProviderError
		if errors.As(err, &failure) && failure.Diagnostic == nil {
			captureDiagnostic(err, prepared, nil, nil, "request", "", false)
		}
		return nil, err
	}
	parser := m.Route.Protocol.NewParser(m.Info_)
	if p, ok := parser.(interface{ SetTools([]models.ToolDef) }); ok {
		p.SetTools(req.Tools)
	}
	stream := models.NewEventStream[models.StreamPart, *models.Message](64)
	stream.BindContext(ctx)
	go func() {
		closed := false
		defer func() {
			if !closed {
				resp.Body.Close()
			}
		}()
		stream.Push(models.StreamStartPart{})
		requestID := responseRequestID(resp.Header)
		if requestID != "" {
			stream.Push(models.ResponseMetadataPart{Meta: map[string]any{"request_id": requestID}})
		}
		terminal := false
		outputStarted := false
		var finish *models.FinishPart
		emit := func(parts []models.StreamPart) error {
			for _, part := range parts {
				if terminal {
					return decodingError(m.Info_.Provider, "provider emitted data after completion", nil)
				}
				switch p := part.(type) {
				case models.FinishPart:
					terminal, finish = true, &p
				case models.ErrorPart:
					return &models.ProviderError{Provider: m.Info_.Provider, Category: models.ErrorProvider, Message: p.Error}
				default:
					switch part.(type) {
					case models.TextDeltaPart, models.ReasoningDeltaPart, models.ToolInputStartPart, models.ToolCallPart_:
						outputStarted = true
					}
					stream.Push(part)
				}
			}
			return nil
		}
		var failure error
		var failureData string
		var failureEvent string
		reader := &diagnosticReader{Reader: resp.Body}
		for {
			var next map[string]any
			disconnected := false
			for frame, err := range m.Route.Framing(ctx, reader) {
				if err != nil {
					disconnected = true
					failure = transportError(m.Info_.Provider, err)
					break
				}
				parts, err := parser.Step(frame)
				if failure = emit(parts); failure != nil {
					failureData, failureEvent = frame.Data, frame.Event
					break
				}
				if err != nil {
					failure = err
					failureData, failureEvent = frame.Data, frame.Event
					break
				}
				if terminal {
					break
				}
				if c, ok := parser.(interface {
					Continuation(map[string]any) map[string]any
				}); ok {
					next = c.Continuation(prepared.Body)
					if next != nil {
						break
					}
				}
			}
			if next == nil && !terminal && ctx.Err() == nil && (failure == nil || disconnected) {
				if c, ok := parser.(interface {
					Recover(map[string]any) (map[string]any, []models.StreamPart)
				}); ok {
					var parts []models.StreamPart
					next, parts = c.Recover(prepared.Body)
					if next != nil {
						if failure = emit(parts); failure != nil {
							break
						}
					}
				}
			}
			if next == nil {
				break
			}
			resp.Body.Close()
			closed = true
			followup := *prepared
			followup.Body = next
			res, err := m.Route.Transport.Open(ctx, m.Route, &followup)
			if err != nil {
				stream.Push(models.ErrorPart{Error: err.Error()})
				stream.Close(parser.Message(), err)
				return
			}
			resp = res
			closed = false
			requestID = responseRequestID(resp.Header)
			reader = &diagnosticReader{Reader: resp.Body}
		}
		if failure == nil && !terminal {
			parts, err := parser.End()
			failure = emit(parts)
			if failure == nil {
				failure = err
			}
		}
		if failure == nil && ctx.Err() != nil {
			failure = transportError(m.Info_.Provider, ctx.Err())
		}
		if failure == nil && !terminal {
			incomplete := decodingError(m.Info_.Provider, "provider response ended without a completion event", nil)
			incomplete.Classification = "incomplete-stream"
			failure = incomplete
		}
		msg := parser.Message()
		if failure != nil {
			msg.FinishReason = ""
			var providerErr *models.ProviderError
			if errors.As(failure, &providerErr) {
				providerErr.RequestID = requestID
				if providerErr.Status == 0 {
					providerErr.Status = resp.StatusCode
				}
				providerErr.RetryAfter = retryAfter(resp.Header)
			}
			bodyKind := "event"
			if failureData == "" {
				failureData, bodyKind = string(reader.prefix), "stream"
			}
			if providerErr != nil {
				if providerErr.Diagnostic == nil {
					providerErr.Diagnostic = models.ClassifyProviderFailure(m.Info_.Provider, resp.StatusCode, failureData).Diagnostic
				}
				providerErr.Diagnostic.BodyKind = bodyKind
				if failureEvent != "" {
					providerErr.Diagnostic.Event = failureEvent
				}
			}
			captureDiagnostic(failure, prepared, resp.Request, resp.Header, "stream", failureData, outputStarted)
			stream.Push(models.ErrorPart{Error: failure.Error()})
			stream.Close(msg, failure)
			return
		}
		if socket, ok := resp.Body.(*socketBody); ok {
			socket.accept(m, prepared, msg)
		}
		resp.Body.Close()
		closed = true
		stream.Push(*finish)
		stream.Close(msg, nil)
	}()
	return stream, nil
}

// Generate drains Stream and returns its final result.
func (m *Model) Generate(ctx context.Context, req models.Request) (*models.Message, error) {
	return models.Generate(ctx, m, req)
}

// Info returns the selected model's metadata.
func (m *Model) Info() models.ModelInfo { return m.Info_ }

// LoweredOptions reports request flags calculated by the selected protocol.
func (m *Model) LoweredOptions(ctx context.Context, req models.Request) models.LoweredOptions {
	return m.Route.Protocol.LoweredOptions(req)
}

// CountTokens estimates text tokens using a local characters-per-token heuristic.
func (m *Model) CountTokens(ctx context.Context, msgs []models.Message) (int, error) {
	total := 0
	for _, msg := range msgs {
		for _, part := range msg.Content {
			if text, ok := part.(models.TextPart); ok {
				total += len(text.Text)
			}
		}
	}
	return total / 4, nil
}

func responseRequestID(headers http.Header) string {
	for _, name := range []string{"x-request-id", "request-id", "openai-request-id", "x-goog-request-id"} {
		if id := strings.TrimSpace(headers.Get(name)); id != "" {
			return id
		}
	}
	return ""
}

func mergeHeaders(layers ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, layer := range layers {
		for name, value := range layer {
			out[strings.ToLower(name)] = value
		}
	}
	return out
}

// Overlay merges a request overlay without mutating either input's nested maps.
func Overlay(base, patch map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range patch {
		if next, ok := v.(map[string]any); ok {
			previous, _ := out[k].(map[string]any)
			out[k] = Overlay(previous, next)
		} else {
			out[k] = v
		}
	}
	return out
}

// MergeStrings combines maps with later values taking precedence.
func MergeStrings(base, patch map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out
}
