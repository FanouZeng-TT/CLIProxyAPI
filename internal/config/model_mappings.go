package config

import (
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/thinking"
)

const maxGlobalModelMappingHops = 4

// CloneModelMappings returns a defensive copy of a ModelMapping slice.
func CloneModelMappings(mappings []ModelMapping) []ModelMapping {
	if len(mappings) == 0 {
		return nil
	}
	out := make([]ModelMapping, len(mappings))
	for i, entry := range mappings {
		var enabled *bool
		if entry.Enabled != nil {
			v := *entry.Enabled
			enabled = &v
		}
		out[i] = ModelMapping{
			Name:        entry.Name,
			Target:      entry.Target,
			Enabled:     enabled,
			DisplayName: entry.DisplayName,
		}
	}
	return out
}

// SanitizeModelMappings normalizes and deduplicates global routing.model-mappings entries.
func (cfg *Config) SanitizeModelMappings() {
	if cfg == nil || len(cfg.Routing.ModelMappings) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(cfg.Routing.ModelMappings))
	clean := make([]ModelMapping, 0, len(cfg.Routing.ModelMappings))
	for _, entry := range cfg.Routing.ModelMappings {
		name := strings.TrimSpace(entry.Name)
		target := strings.TrimSpace(entry.Target)
		if name == "" || target == "" {
			continue
		}
		if strings.EqualFold(name, target) {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		var enabled *bool
		if entry.Enabled != nil {
			v := *entry.Enabled
			enabled = &v
		}
		clean = append(clean, ModelMapping{
			Name:        name,
			Target:      target,
			Enabled:     enabled,
			DisplayName: strings.TrimSpace(entry.DisplayName),
		})
	}
	cfg.Routing.ModelMappings = clean
}

// ResolveModelMapping resolves a client-requested logical model name through enabled global mappings.
// It supports case-insensitive matching, preserves incoming thinking suffixes when the target does not
// already carry one, and guards against multi-hop cycles.
func ResolveModelMapping(mappings []ModelMapping, modelName string) string {
	current := strings.TrimSpace(modelName)
	if current == "" || len(mappings) == 0 {
		return modelName
	}

	byName := make(map[string]string, len(mappings))
	for _, entry := range mappings {
		if !entry.IsEnabled() {
			continue
		}
		name := strings.TrimSpace(entry.Name)
		target := strings.TrimSpace(entry.Target)
		if name == "" || target == "" || strings.EqualFold(name, target) {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := byName[key]; !exists {
			byName[key] = target
		}
	}
	if len(byName) == 0 {
		return modelName
	}

	visited := map[string]struct{}{strings.ToLower(current): {}}
	resolved := current
	for hop := 0; hop < maxGlobalModelMappingHops; hop++ {
		next, matched := resolveSingleModelMappingHop(byName, resolved)
		if !matched || strings.EqualFold(next, resolved) {
			break
		}
		nextKey := strings.ToLower(next)
		if _, seen := visited[nextKey]; seen {
			break
		}
		visited[nextKey] = struct{}{}
		resolved = next
	}
	return resolved
}

func resolveSingleModelMappingHop(byName map[string]string, model string) (string, bool) {
	if target, ok := byName[strings.ToLower(model)]; ok {
		return target, true
	}
	parsed := thinking.ParseSuffix(model)
	if !parsed.HasSuffix {
		return model, false
	}
	base := strings.TrimSpace(parsed.ModelName)
	if base == "" {
		return model, false
	}
	target, ok := byName[strings.ToLower(base)]
	if !ok {
		return model, false
	}
	if thinking.ParseSuffix(target).HasSuffix {
		return target, true
	}
	return target + "(" + parsed.RawSuffix + ")", true
}
