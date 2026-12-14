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
