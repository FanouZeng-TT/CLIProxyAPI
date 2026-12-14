package handlers

import (
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/tidwall/gjson"
)

func TestApplyGlobalModelMapping(t *testing.T) {
	disabled := false
	h := NewBaseAPIHandlers(&config.SDKConfig{
		GlobalModelMappings: []config.ModelMapping{
			{Name: "opus", Target: "provider-a/model-pro"},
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

	modelDisabled, untouched := h.applyGlobalModelMapping("haiku", []byte(`{"model":"haiku"}`))
	if modelDisabled != "haiku" || gjson.GetBytes(untouched, "model").String() != "haiku" {
		t.Fatalf("expected disabled mapping to stay untouched, got %q / %s", modelDisabled, string(untouched))
	}
}
