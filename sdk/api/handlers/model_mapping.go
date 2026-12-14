package handlers

import (
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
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
