package config

import (
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func TestSanitizeModelMappings(t *testing.T) {
	cfg := &Config{
		Routing: RoutingConfig{
			ModelMappings: []ModelMapping{
				{Name: "  opus  ", Target: "  provider-a/model-pro  ", DisplayName: " Opus Slot "},
				{Name: "OPUS", Target: "should-be-deduped"},
				{Name: "same", Target: "SAME"},
				{Name: "", Target: "missing-name"},
				{Name: "missing-target", Target: "  "},
				{Name: "haiku", Target: "provider-b/model-fast", Enabled: boolPtr(false)},
			},
		},
	}

	cfg.SanitizeModelMappings()

	if len(cfg.Routing.ModelMappings) != 2 {
		t.Fatalf("expected 2 sanitized mappings, got %d: %+v", len(cfg.Routing.ModelMappings), cfg.Routing.ModelMappings)
	}
	if cfg.Routing.ModelMappings[0].Name != "opus" || cfg.Routing.ModelMappings[0].Target != "provider-a/model-pro" || cfg.Routing.ModelMappings[0].DisplayName != "Opus Slot" {
		t.Fatalf("unexpected first mapping: %+v", cfg.Routing.ModelMappings[0])
	}
	if !cfg.Routing.ModelMappings[0].IsEnabled() {
		t.Fatalf("expected first mapping to default to enabled")
	}
	if cfg.Routing.ModelMappings[1].Name != "haiku" || cfg.Routing.ModelMappings[1].IsEnabled() {
		t.Fatalf("expected second mapping to stay disabled: %+v", cfg.Routing.ModelMappings[1])
	}
}

func TestResolveModelMapping(t *testing.T) {
	mappings := []ModelMapping{
		{Name: "opus", Target: "provider-a/model-pro"},
		{Name: "sonnet", Target: "provider-b/model-fast(high)"},
		{Name: "haiku", Target: "claude-haiku-4-5", Enabled: boolPtr(false)},
		{Name: "fable", Target: "provider-c/model-deep", Thinking: "high"},
		{Name: "review", Target: "opus"},
		{Name: "review-fixed", Target: "opus", Thinking: "xhigh"},
		{Name: "loop-a", Target: "loop-b"},
		{Name: "loop-b", Target: "loop-a"},
	}

	cases := []struct {
		in   string
		want string
	}{
		{"opus", "provider-a/model-pro"},
		{"OPUS", "provider-a/model-pro"},
		{"opus(max)", "provider-a/model-pro(max)"},
		{"sonnet(low)", "provider-b/model-fast(high)"},
		{"haiku", "haiku"},
		{"fable", "provider-c/model-deep(high)"},
		{"fable(low)", "provider-c/model-deep(high)"},
		{"review", "provider-a/model-pro"},
		{"review(medium)", "provider-a/model-pro(medium)"},
		{"review-fixed(low)", "provider-a/model-pro(xhigh)"},
		{"loop-a", "loop-b"},
		{"unmapped-model", "unmapped-model"},
	}

	for _, tc := range cases {
		if got := ResolveModelMapping(mappings, tc.in); got != tc.want {
			t.Errorf("ResolveModelMapping(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestV8ConfigParsesAndValidatesModelMappings(t *testing.T) {
	yamlDoc := []byte(`config-version: 8
routing:
  strategy: round-robin
  expose-only-mapped-models: true
  model-mappings:
    - name: opus
      target: provider-a/model-pro
      thinking: high
      enabled: true
    - name: sonnet
      target: provider-a/model-balanced
      thinking: inherit
    - name: haiku
      target: provider-b/model-fast
      thinking: invalid-value
      enabled: false
`)
	if err := ValidateV8Config(yamlDoc); err != nil {
		t.Fatalf("ValidateV8Config failed: %v", err)
	}
	cfg, err := ParseConfigBytes(yamlDoc)
	if err != nil {
		t.Fatalf("ParseConfigBytes failed: %v", err)
	}
	if !cfg.Routing.ExposeOnlyMappedModels {
		t.Fatalf("expected expose-only-mapped-models=true")
	}
	if len(cfg.Routing.ModelMappings) != 3 {
		t.Fatalf("expected 3 mappings, got %d", len(cfg.Routing.ModelMappings))
	}
	if cfg.Routing.ModelMappings[0].Name != "opus" || cfg.Routing.ModelMappings[0].Target != "provider-a/model-pro" || cfg.Routing.ModelMappings[0].Thinking != "high" {
		t.Fatalf("unexpected mapping[0]: %+v", cfg.Routing.ModelMappings[0])
	}
	if cfg.Routing.ModelMappings[1].Thinking != "" {
		t.Fatalf("expected inherit thinking to normalize to empty string, got %q", cfg.Routing.ModelMappings[1].Thinking)
	}
	if cfg.Routing.ModelMappings[2].IsEnabled() || cfg.Routing.ModelMappings[2].Thinking != "" {
		t.Fatalf("expected mapping[2] disabled with sanitized thinking, got %+v", cfg.Routing.ModelMappings[2])
	}
}
