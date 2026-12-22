package handlers

import (
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	_ "github.com/router-for-me/CLIProxyAPI/v8/internal/thinking/provider/claude"
	_ "github.com/router-for-me/CLIProxyAPI/v8/internal/thinking/provider/codex"
	_ "github.com/router-for-me/CLIProxyAPI/v8/internal/thinking/provider/openai"
	"github.com/tidwall/gjson"
)

func TestApplyGlobalModelMapping(t *testing.T) {
	disabled := false
	h := NewBaseAPIHandlers(&config.SDKConfig{
		GlobalModelMappings: []config.ModelMapping{
			{Name: "opus", Target: "provider-a/model-pro"},
			{Name: "fable", Target: "provider-a/model-deep", Thinking: "high"},
			{Name: "haiku", Target: "provider-b/model-fast", Enabled: &disabled},
		},
	}, nil)

	originalBody := []byte(`{"model":"opus","messages":[{"role":"user","content":"hi"}]}`)
	model, rewritten := h.applyGlobalModelMapping("opus", originalBody)
	if model != "provider-a/model-pro" {
		t.Fatalf("expected mapped model provider-a/model-pro, got %q", model)
	}
	if got := gjson.GetBytes(rewritten, "model").String(); got != "provider-a/model-pro" {
		t.Fatalf("expected rewritten JSON model provider-a/model-pro, got %q", got)
	}
	if got := gjson.GetBytes(originalBody, "model").String(); got != "opus" {
		t.Fatalf("expected original body not to be mutated, got %q", got)
	}

	fixedModel, fixedBody := h.applyGlobalModelMapping("fable", []byte(`{"model":"fable","messages":[{"role":"user","content":"hi"}]}`))
	if fixedModel != "provider-a/model-deep(high)" || gjson.GetBytes(fixedBody, "model").String() != "provider-a/model-deep(high)" {
		t.Fatalf("expected fixed thinking suffix on mapped model, got %q / %s", fixedModel, string(fixedBody))
	}

	modelDisabled, untouched := h.applyGlobalModelMapping("haiku", []byte(`{"model":"haiku"}`))
	if modelDisabled != "haiku" || gjson.GetBytes(untouched, "model").String() != "haiku" {
		t.Fatalf("expected disabled mapping to stay untouched, got %q / %s", modelDisabled, string(untouched))
	}
}

func TestApplyPluginExecutorThinking(t *testing.T) {
	// Plugin model without declared ThinkingSupport should receive protocol-standard fields.
	model, body := applyPluginExecutorThinking("openai", "trae_gpt-6.1-sol(high)", []byte(`{"model":"trae_gpt-6.1-sol(high)","messages":[{"role":"user","content":"hi"}]}`))
	if model != "trae_gpt-6.1-sol" {
		t.Fatalf("expected suffix stripped, got %q", model)
	}
	if got := gjson.GetBytes(body, "model").String(); got != "trae_gpt-6.1-sol" {
		t.Fatalf("expected payload model stripped, got %q", got)
	}
	if got := gjson.GetBytes(body, "reasoning_effort").String(); got != "high" {
		t.Fatalf("expected reasoning_effort=high, got %q (%s)", got, string(body))
	}

	// Responses protocol writes reasoning.effort.
	respModel, respBody := applyPluginExecutorThinking("openai-response", "ark_gpt-6.2-sol(medium)", []byte(`{"model":"ark_gpt-6.2-sol(medium)","input":"hi"}`))
	if respModel != "ark_gpt-6.2-sol" || gjson.GetBytes(respBody, "reasoning.effort").String() != "medium" {
		t.Fatalf("expected reasoning.effort=medium for responses, got model=%q body=%s", respModel, string(respBody))
	}

	// Plugin model WITH declared ThinkingSupport clamps unsupported levels via existing strategy.
	reg := registry.GetGlobalRegistry()
	const testClientID = "test-plugin-thinking-clamp"
	const testModelID = "plugin_clamped_test_model"
	reg.RegisterClient(testClientID, "test-plugin", []*registry.ModelInfo{
		{
			ID:     testModelID,
			Object: "model",
			Thinking: &registry.ThinkingSupport{
				Levels: []string{"low", "medium", "high"},
			},
		},
	})
	t.Cleanup(func() { reg.UnregisterClient(testClientID) })

	clampedModel, clampedBody := applyPluginExecutorThinking("openai", testModelID+"(max)", []byte(`{"model":"`+testModelID+`(max)","messages":[{"role":"user","content":"hi"}]}`))
	if clampedModel != testModelID {
		t.Fatalf("expected stripped model %q, got %q", testModelID, clampedModel)
	}
	if got := gjson.GetBytes(clampedBody, "reasoning_effort").String(); got != "high" {
		t.Fatalf("expected max clamped to high for model supporting [low,medium,high], got %q (%s)", got, string(clampedBody))
	}
}
