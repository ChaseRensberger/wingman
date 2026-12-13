package protocols

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/route"
)

func TestOpenCodeRecordings(t *testing.T) {
	root := os.Getenv("OPENCODE_RECORDINGS")
	if root == "" {
		t.Skip("set OPENCODE_RECORDINGS to packages/ai/test/fixtures/recordings at f47ea316")
	}
	counts := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var record struct {
			Interactions []struct {
				Transport string
				Request   struct{ URL string }
				Response  struct {
					Headers map[string]string
					Body    string
				}
				Events []struct{ Direction, Body string }
			}
		}
		if err := json.Unmarshal(data, &record); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		name, _ := filepath.Rel(root, path)
		for i, exchange := range record.Interactions {
			title := fmt.Sprintf("%s/%d", name, i)
			if exchange.Transport == "websocket" {
				var groups []string
				for _, e := range exchange.Events {
					if e.Direction == "client" {
						groups = append(groups, "")
						continue
					}
					groups[len(groups)-1] += "data: " + strings.ReplaceAll(e.Body, "\n", "\ndata: ") + "\n\n"
				}
				for j, body := range groups {
					counts["websocket"]++
					t.Run(fmt.Sprintf("%s/%d", title, j), func(t *testing.T) {
						checkRecording(t, Responses{}, body, strings.Contains(body, "previous_response_not_found"))
					})
				}
				continue
			}
			if !strings.Contains(exchange.Response.Headers["content-type"], "stream") {
				continue
			}
			url, _, _ := strings.Cut(exchange.Request.URL, "?")
			var protocol route.Protocol
			switch filepath.Base(url) {
			case "completions":
				protocol = Chat{}
			case "responses":
				protocol = Responses{}
			case "messages":
				protocol = Anthropic{}
			case "interactions":
				protocol = Interactions{}
			case "converse-stream":
				protocol = Bedrock{}
			default:
				if !strings.HasSuffix(url, ":streamGenerateContent") || strings.Contains(url, "tts") || strings.Contains(url, "transcribe") {
					continue
				}
				protocol = Gemini{}
			}
			counts[protocol.ID()]++
			t.Run(title, func(t *testing.T) { checkRecording(t, protocol, exchange.Response.Body, false) })
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for family, want := range map[string]int{"websocket": 9, "openai_chat": 139, "openai_responses": 127, "anthropic_messages": 67, "gemini_generate": 11, "google_interactions": 10, "bedrock_converse": 16} {
		if counts[family] != want {
			t.Errorf("%s: replayed %d, expected %d", family, counts[family], want)
		}
	}
}

func checkRecording(t *testing.T, protocol route.Protocol, body string, rejected bool) {
	t.Helper()
	info := replayModel(protocol).Info_
	parser := protocol.NewParser(info)
	framing := route.SSE
	if _, ok := protocol.(Bedrock); ok {
		data, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			t.Fatal(err)
		}
		body = string(data)
		framing = route.AWSEventStream
	}
	finishes := 0
	calls := map[string]string{}
	var usage models.Usage
	var reason models.FinishReason
	type block struct {
		value  string
		closed bool
	}
	blocks := map[string]*block{}
	var order []string
	start := func(key string) {
		if blocks[key] != nil {
			t.Fatalf("duplicate block %s", key)
		}
		blocks[key] = &block{}
		order = append(order, key)
	}
	open := func(key string) *block {
		b := blocks[key]
		if b == nil || b.closed {
			t.Fatalf("event outside open block %s", key)
		}
		return b
	}
	end := func(key string, final *string) {
		b := open(key)
		if final != nil {
			b.value = *final
		}
		b.closed = true
	}
	consume := func(parts []models.StreamPart) {
		for _, part := range parts {
			if finishes != 0 {
				t.Fatal("event after finish")
			}
			switch p := part.(type) {
			case models.FinishPart:
				finishes++
				usage, reason = p.Usage, p.Reason
			case models.TextStartPart:
				start("text:" + p.ID)
			case models.TextDeltaPart:
				open("text:" + p.ID).value += p.Delta
			case models.TextEndPart:
				end("text:"+p.ID, p.Text)
			case models.ReasoningStartPart:
				start("reasoning:" + p.ID)
			case models.ReasoningDeltaPart:
				open("reasoning:" + p.ID).value += p.Delta
			case models.ReasoningEndPart:
				end("reasoning:"+p.ID, p.Reasoning)
			case models.ToolInputStartPart:
				start("tool:" + p.ID)
			case models.ToolInputDeltaPart:
				open("tool:" + p.ID).value += p.Delta
			case models.ToolInputEndPart:
				end("tool:"+p.ID, nil)
			case models.ToolCallPart_:
				if p.ID == "" || p.ToolName == "" || calls[p.ID] != "" {
					t.Fatal("invalid tool identity")
				}
				calls[p.ID] = p.ToolName
			}
		}
	}
	for f, err := range framing(t.Context(), strings.NewReader(body)) {
		if err != nil {
			t.Fatal(err)
		}
		parts, err := parser.Step(f)
		if err != nil {
			var failure *models.ProviderError
			if rejected && errors.As(err, &failure) && failure.Category == models.ErrorInvalidRequest {
				return
			}
			t.Fatal(err)
		}
		consume(parts)
		if finishes > 0 {
			break
		}
	}
	parts, err := parser.End()
	if err != nil {
		t.Fatal(err)
	}
	consume(parts)
	msg := parser.Message()
	if rejected || finishes != 1 || msg.FinishReason == "" || msg.FinishReason != reason {
		t.Fatal("unexpected stream outcome")
	}
	if msg.Usage == nil && !usage.Empty() || msg.Usage != nil && *msg.Usage != usage {
		t.Fatal("finish usage changed")
	}
	var streamed, stored strings.Builder
	for _, key := range order {
		b := blocks[key]
		if !b.closed {
			t.Fatalf("unclosed %s", key)
		}
		if !strings.HasPrefix(key, "tool:") {
			streamed.WriteString(b.value)
		}
	}
	for _, part := range msg.Content {
		switch p := part.(type) {
		case models.TextPart:
			stored.WriteString(p.Text)
		case models.ReasoningPart:
			stored.WriteString(p.Reasoning)
		}
	}
	if streamed.String() != stored.String() {
		t.Fatal("streamed and durable output differ")
	}
	if len(toolCalls(msg.Content)) != len(calls) {
		t.Fatal("lost tool calls")
	}
	for _, call := range toolCalls(msg.Content) {
		if calls[call.CallID] != call.Name {
			t.Fatal("tool identity changed")
		}
	}
	var saved models.Message
	if err := json.Unmarshal([]byte(encodeJSON(msg)), &saved); err != nil {
		t.Fatal(err)
	}
	replay, err := protocol.Body(info, models.Request{Messages: []models.Message{saved}})
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(replay)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case strings.Contains(t.Name(), "gemini-parallel-tool-signatures.json/0"):
		if len(calls) != 2 || !bytes.Contains(wire, []byte("thought_signature")) {
			t.Fatal("lost Gemini parallel signatures")
		}
	case strings.Contains(t.Name(), "mistral-chat/replays-native-reasoning.json/0"):
		if joinText(msg.Content) != "391" || !bytes.Contains(wire, []byte(`"thinking"`)) || msg.Usage == nil || msg.Usage.TotalTokens != 195 {
			t.Fatal("incorrect Mistral replay")
		}
	}
}
