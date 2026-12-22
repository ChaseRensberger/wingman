package catalog

import (
	"testing"

	"github.com/chaserensberger/wingman/models"
)

func TestNewSnapshotIsolatedAndOverlaysBuiltins(t *testing.T) {
	overlays := map[string]ProviderOverlay{
		"openai": {BaseURL: "https://example.test/v1", Models: map[string]models.ModelInfo{
			"gpt-6.1-terra": {Provider: "openai", ID: "gpt-6.1-terra", API: models.APIOpenAIResponses},
		}},
	}
	snapshot, err := New(overlays)
	if err != nil {
		t.Fatal(err)
	}
	overlays["openai"].Models["gpt-6.1-terra"] = models.ModelInfo{Provider: "openai", ID: "gpt-6.1-terra", API: models.APIAnthropicMessages, BaseURL: "https://mutated.test"}
	model, ok := snapshot.Get("openai", "gpt-6.1-terra")
	if !ok || model.BaseURL != "https://example.test/v1" || model.API != models.APIOpenAIResponses {
		t.Fatalf("snapshot model = %#v", model)
	}
	builtin, ok := Get("openai", "gpt-6.1-terra")
	if !ok || builtin.BaseURL == "https://example.test/v1" {
		t.Fatalf("built-in model leaked overlay: %#v", builtin)
	}
}

func TestUpdatedAnthropicAndOpenAIModels(t *testing.T) {
	for _, tc := range []struct {
		provider, id, name string
	}{
		{"anthropic", "claude-opus-5-6", "Claude Opus 5.6"},
		{"anthropic", "claude-sonnet-5-6", "Claude Sonnet 5.6"},
		{"openai", "gpt-6.2-sol", "GPT-6.2 Sol"},
		{"openai", "gpt-6-luna", "GPT-6 Luna"},
	} {
		model, ok := Get(tc.provider, tc.id)
		if !ok || model.Provider != tc.provider || model.ID != tc.id {
			t.Errorf("route %s/%s = %#v, found = %v", tc.provider, tc.id, model, ok)
		}
		found := false
		for _, canonical := range ListCanonicalModels() {
			if canonical.ID == tc.provider+"/"+tc.id && canonical.Name == tc.name {
				found = true
			}
		}
		if !found {
			t.Errorf("canonical model %s/%s (%s) not found", tc.provider, tc.id, tc.name)
		}
	}
	for _, tc := range []struct{ provider, id string }{
		{"anthropic", "claude-opus-5"},
		{"anthropic", "claude-sonnet-5"},
		{"anthropic", "claude-opus-5-5"},
		{"anthropic", "claude-sonnet-5-5"},
		{"openai", "gpt-6-astra"},
		{"openai", "gpt-6.1-sol"},
		{"openai", "gpt-5.6-terra"},
		{"openai", "gpt-5.6-sol"},
		{"openai", "gpt-6-sol"},
		{"openai", "gpt-5.6-luna"},
	} {
		if _, ok := Get(tc.provider, tc.id); ok {
			t.Errorf("old route %s/%s still present", tc.provider, tc.id)
		}
	}
}

func TestOpenAIVariants(t *testing.T) {
	model, ok := Get("openai", "gpt-6.1-terra")
	if !ok {
		t.Fatal("GPT-6.1 Terra route not found")
	}
	want := []string{"none", "low", "medium", "high", "xhigh", "max"}
	if len(model.Variants) != len(want) {
		t.Fatalf("variants = %#v", model.Variants)
	}
	for i, id := range want {
		variant := model.Variants[i]
		if variant.ID != id {
			t.Errorf("variant %d = %q, want %q", i, variant.ID, id)
		}
		reasoning, ok := variant.ProviderOptions["reasoning"].(map[string]any)
		if !ok || reasoning["effort"] != id {
			t.Errorf("variant %q options = %#v", id, variant.ProviderOptions)
		}
	}
}

func TestOpenAIGPT63Astra(t *testing.T) {
	model, ok := Get("openai", "gpt-6.3-astra")
	if !ok {
		t.Fatal("GPT-6.3 Astra route not found")
	}
	if model.ContextWindow != 1_050_000 || model.MaxOutput != 128_000 {
		t.Errorf("limits = %d context, %d output", model.ContextWindow, model.MaxOutput)
	}
	if model.InputCostPerMTok != 8 || model.OutputCostPerMTok != 40 {
		t.Errorf("costs = $%g input, $%g output", model.InputCostPerMTok, model.OutputCostPerMTok)
	}
	if !model.Capabilities.Tools || !model.Capabilities.Images || !model.Capabilities.Reasoning || !model.Capabilities.StructuredOutput {
		t.Errorf("Capabilities = %#v", model.Capabilities)
	}
	want := []string{"low", "medium", "high", "xhigh", "max"}
	if len(model.Variants) != len(want) {
		t.Fatalf("variants = %#v", model.Variants)
	}
	for i, id := range want {
		if model.Variants[i].ID != id {
			t.Errorf("variant %d = %q, want %q", i, model.Variants[i].ID, id)
		}
	}

	for _, canonical := range ListCanonicalModels() {
		if canonical.ID == "openai/gpt-6.3-astra" {
			if canonical.Lab != "openai" || canonical.Name != "GPT-6.3 Astra" {
				t.Errorf("canonical model = %#v", canonical)
			}
			return
		}
	}
	t.Fatal("canonical GPT-6.3 Astra model not found")
}

func TestNewRejectsInvalidOverlayVariants(t *testing.T) {
	for _, variants := range [][]models.ModelVariant{
		{{ID: ""}},
		{{ID: "high"}, {ID: "high"}},
	} {
		_, err := New(map[string]ProviderOverlay{"example": {
			BaseURL: "https://example.test/v1",
			Models: map[string]models.ModelInfo{"chat": {
				Provider: "example", ID: "chat", API: models.APIOpenAICompatible, Variants: variants,
			}},
		}})
		if err == nil {
			t.Fatalf("New accepted variants %#v", variants)
		}
	}
}

func TestProviderBaseURLOverlayRewritesBuiltInRoutes(t *testing.T) {
	c, err := New(map[string]ProviderOverlay{"openai": {BaseURL: "https://gateway.test/v1"}})
	if err != nil {
		t.Fatal(err)
	}
	info, ok := c.Get("openai", "gpt-6.1-terra")
	if !ok || info.BaseURL != "https://gateway.test/v1" {
		t.Fatalf("overlaid model = %#v", info)
	}
	for _, route := range c.ListRoutes() {
		if route.Provider == "openai" && route.ID == "gpt-6.1-terra" && route.BaseModel == "" {
			t.Fatal("provider overlay removed canonical base model")
		}
	}
}
