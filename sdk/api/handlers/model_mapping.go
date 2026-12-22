package handlers

import (
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/thinking"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// ResolveGlobalModelMapping resolves a client-requested model name through the active
// routing.model-mappings configuration. It returns modelName unchanged when no rule matches.
func (h *BaseAPIHandler) ResolveGlobalModelMapping(modelName string) string {
	if h == nil || modelName == "" {
		return modelName
	}
	cfg := h.CurrentConfig()
	if cfg == nil || len(cfg.GlobalModelMappings) == 0 {
		return modelName
	}
	return config.ResolveModelMapping(cfg.GlobalModelMappings, modelName)
}

func (h *BaseAPIHandler) applyGlobalModelMapping(modelName string, rawJSON []byte) (string, []byte) {
	mapped := h.ResolveGlobalModelMapping(modelName)
	if mapped == modelName {
		return modelName, rawJSON
	}
	if len(rawJSON) > 0 && gjson.GetBytes(rawJSON, "model").Exists() {
		if rewritten, err := sjson.SetBytes(cloneBytes(rawJSON), "model", mapped); err == nil {
			rawJSON = rewritten
		}
	}
	return mapped, rawJSON
}

// applyPluginExecutorThinking translates any trailing thinking suffix on modelName
// (for example from a global mapping's fixed thinking override) into protocol-standard
// thinking fields on rawJSON and strips the suffix before dispatching to a plugin executor.
func applyPluginExecutorThinking(entryProtocol, modelName string, rawJSON []byte) (string, []byte) {
	parsed := thinking.ParseSuffix(modelName)
	if !parsed.HasSuffix {
		return modelName, rawJSON
	}
	baseModel := strings.TrimSpace(parsed.ModelName)
	if baseModel == "" {
		return modelName, rawJSON
	}

	targetFormat := strings.ToLower(strings.TrimSpace(entryProtocol))
	if targetFormat == "openai-response" {
		targetFormat = "codex"
	}

	modelInfo := registry.GetGlobalRegistry().GetModelInfo(baseModel, "")
	if modelInfo == nil || modelInfo.Thinking == nil {
		// Plugin models without declared ThinkingSupport should still receive the
		// protocol-standard thinking fields instead of being stripped as non-thinking.
		modelInfo = &registry.ModelInfo{
			ID:          baseModel,
			UserDefined: true,
		}
	}

	if len(rawJSON) > 0 {
		if applied, err := thinking.ApplyThinkingWithModelInfo(cloneBytes(rawJSON), nil, modelName, targetFormat, targetFormat, "", modelInfo); err == nil && len(applied) > 0 {
			rawJSON = applied
		}
		if gjson.GetBytes(rawJSON, "model").Exists() {
			if rewritten, err := sjson.SetBytes(cloneBytes(rawJSON), "model", baseModel); err == nil {
				rawJSON = rewritten
			}
		}
	}
	return baseModel, rawJSON
}
