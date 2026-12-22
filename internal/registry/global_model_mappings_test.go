package registry

import (
	"sync"
	"testing"
)

func newGlobalMappingTestRegistry() *ModelRegistry {
	return &ModelRegistry{
		models:               make(map[string]*ModelRegistration),
		clientModels:         make(map[string][]string),
		clientModelInfos:     make(map[string]map[string]*ModelInfo),
		clientProviders:      make(map[string]string),
		clientEpochs:         make(map[string]uint64),
		clientGenerations:    make(map[string]uint64),
		availableModelsCache: make(map[string]availableModelsCacheEntry),
		mutex:                &sync.RWMutex{},
	}
}

func TestGlobalModelMappingsInRegistry(t *testing.T) {
	reg := newGlobalMappingTestRegistry()
	reg.RegisterClient("client-1", "custom-plugin", []*ModelInfo{
		{
			ID:               "provider-a/model-pro",
			Object:           "model",
			OwnedBy:          "custom-plugin",
			DisplayName:      "Provider A Model Pro",
			ContextLength:    400000,
			MaxContextLength: 400000,
		},
		{
			ID:               "existing-slot",
			Object:           "model",
			OwnedBy:          "other",
			ContextLength:    128000,
			MaxContextLength: 128000,
		},
	})

	reg.SetGlobalModelMappings([]GlobalModelMapping{
		{Name: "opus", Target: "provider-a/model-pro"},
		{Name: "existing-slot", Target: "provider-a/model-pro", DisplayName: "Custom Existing Slot"},
		{Name: "unlisted-target-slot", Target: "dynamic-plugin-model"},
	})

	openaiModels := reg.GetAvailableModels("openai")
	foundOpus := false
	existingCount := 0
	foundUnlisted := false
	for _, entry := range openaiModels {
		id, _ := entry["id"].(string)
		switch id {
		case "opus":
			foundOpus = true
			if entry["context_length"] != 400000 {
				t.Fatalf("expected opus to inherit context_length 400000, got %v", entry["context_length"])
			}
		case "existing-slot":
			existingCount++
			if entry["display_name"] != "Custom Existing Slot" {
				t.Fatalf("expected existing-slot to be overridden by mapping, got %v", entry["display_name"])
			}
		case "unlisted-target-slot":
			foundUnlisted = true
		}
	}
	if !foundOpus {
		t.Fatalf("expected opus in openai models list")
	}
	if existingCount != 1 {
		t.Fatalf("expected existing-slot to appear exactly once, got %d", existingCount)
	}
	if !foundUnlisted {
		t.Fatalf("expected unlisted-target-slot in openai models list")
	}

	info := reg.GetModelInfo("opus", "")
	if info == nil || info.ID != "opus" || info.MetadataModelID != "provider-a/model-pro" || info.ContextLength != 400000 {
		t.Fatalf("unexpected GetModelInfo(opus): %+v", info)
	}

	providers := reg.GetModelProviders("opus")
	if len(providers) != 1 || providers[0] != "custom-plugin" {
		t.Fatalf("expected providers [custom-plugin] for opus, got %v", providers)
	}

	// Clearing mappings must invalidate cache immediately.
	reg.SetGlobalModelMappings(nil)
	for _, entry := range reg.GetAvailableModels("openai") {
		if entry["id"] == "opus" {
			t.Fatalf("expected opus to disappear after clearing mappings")
		}
	}
}

func TestGlobalModelMappingsExposeOnlyMode(t *testing.T) {
	reg := newGlobalMappingTestRegistry()
	reg.RegisterClient("client-1", "custom-plugin", []*ModelInfo{
		{
			ID:               "provider-a/model-pro",
			Object:           "model",
			OwnedBy:          "custom-plugin",
			DisplayName:      "Provider A Model Pro",
			ContextLength:    400000,
			MaxContextLength: 400000,
			Thinking: &ThinkingSupport{
				Levels: []string{"low", "medium", "high"},
			},
		},
		{
			ID:            "provider-b/model-fast",
			Object:        "model",
			OwnedBy:       "custom-plugin",
			ContextLength: 200000,
		},
	})

	reg.SetGlobalModelMappingsConfig([]GlobalModelMapping{
		{Name: "opus", Target: "provider-a/model-pro", Thinking: "high"},
		{Name: "haiku", Target: "provider-b/model-fast"},
	}, true)

	// Client-facing model list should contain ONLY enabled mapped models in configured order.
	openaiModels := reg.GetAvailableModels("openai")
	if len(openaiModels) != 2 {
		t.Fatalf("expected exactly 2 exposed models, got %d: %+v", len(openaiModels), openaiModels)
	}
	if openaiModels[0]["id"] != "opus" || openaiModels[1]["id"] != "haiku" {
		t.Fatalf("expected [opus, haiku], got [%v, %v]", openaiModels[0]["id"], openaiModels[1]["id"])
	}

	// GetAvailableModelInfos should also respect expose-only mode.
	exposedInfos := reg.GetAvailableModelInfos()
	if len(exposedInfos) != 2 || exposedInfos[0].ID != "opus" || exposedInfos[1].ID != "haiku" {
		t.Fatalf("unexpected exposed infos: %+v", exposedInfos)
	}

	// Underlying backend models must remain intact for management UI selection.
	underlying := reg.GetUnderlyingAvailableModelInfos()
	if len(underlying) != 2 || underlying[0].ID != "provider-a/model-pro" || underlying[1].ID != "provider-b/model-fast" {
		t.Fatalf("unexpected underlying infos: %+v", underlying)
	}
	if underlying[0].Thinking == nil || len(underlying[0].Thinking.Levels) != 3 {
		t.Fatalf("expected thinking metadata preserved on underlying models: %+v", underlying[0].Thinking)
	}

	// Direct routing to underlying models must remain permitted for existing sessions.
	if providers := reg.GetModelProviders("provider-a/model-pro"); len(providers) != 1 || providers[0] != "custom-plugin" {
		t.Fatalf("expected direct routing to underlying model to stay allowed, got %v", providers)
	}

	// Safety guard: expose-only with zero active mappings falls back to exposing backend models.
	reg.SetGlobalModelMappingsConfig(nil, true)
	fallbackModels := reg.GetAvailableModels("openai")
	if len(fallbackModels) != 2 {
		t.Fatalf("expected fallback to 2 underlying models when mappings empty, got %d", len(fallbackModels))
	}
}
