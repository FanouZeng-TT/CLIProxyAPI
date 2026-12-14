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
		{Name: "review", Target: "opus"},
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
		{"review", "provider-a/model-pro"},
		{"review(medium)", "provider-a/model-pro(medium)"},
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
  model-mappings:
    - name: opus
      target: provider-a/model-pro
      enabled: true
    - name: haiku
      target: provider-b/model-fast
      enabled: false
`)
	if err := ValidateV8Config(yamlDoc); err != nil {
		t.Fatalf("ValidateV8Config failed: %v", err)
	}
	cfg, err := ParseConfigBytes(yamlDoc)
	if err != nil {
		t.Fatalf("ParseConfigBytes failed: %v", err)
	}
	if len(cfg.Routing.ModelMappings) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(cfg.Routing.ModelMappings))
	}
	if cfg.Routing.ModelMappings[0].Name != "opus" || cfg.Routing.ModelMappings[0].Target != "provider-a/model-pro" {
		t.Fatalf("unexpected mapping[0]: %+v", cfg.Routing.ModelMappings[0])
	}
	if cfg.Routing.ModelMappings[1].IsEnabled() {
		t.Fatalf("expected mapping[1] disabled")
	}
}
