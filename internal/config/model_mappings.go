package config

import (
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/thinking"
)

const maxGlobalModelMappingHops = 4

// NormalizeModelMappingThinking validates and normalizes a mapping's thinking depth override.
// Empty string or "inherit" resolves to "" (preserve client thinking configuration).
func NormalizeModelMappingThinking(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "inherit":
		return ""
	case "none", "auto", "minimal", "low", "medium", "high", "xhigh", "max":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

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
			Thinking:    NormalizeModelMappingThinking(entry.Thinking),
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
			Thinking:    NormalizeModelMappingThinking(entry.Thinking),
		})
	}
	cfg.Routing.ModelMappings = clean
}

type activeModelMappingRule struct {
	target   string
	thinking string
}

// ResolveModelMapping resolves a client-requested logical model name through enabled global mappings.
// It supports case-insensitive matching, applies fixed thinking overrides when configured (taking
// precedence over client suffixes), preserves incoming thinking suffixes in inherit mode when the
// target does not already carry one, and guards against multi-hop cycles.
func ResolveModelMapping(mappings []ModelMapping, modelName string) string {
	current := strings.TrimSpace(modelName)
	if current == "" || len(mappings) == 0 {
		return modelName
	}

	byName := make(map[string]activeModelMappingRule, len(mappings))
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
			byName[key] = activeModelMappingRule{
				target:   target,
				thinking: NormalizeModelMappingThinking(entry.Thinking),
			}
		}
	}
	if len(byName) == 0 {
		return modelName
	}

	visited := map[string]struct{}{strings.ToLower(current): {}}
	resolved := current
	lockedThinking := ""
	for hop := 0; hop < maxGlobalModelMappingHops; hop++ {
		next, ruleThinking, matched := resolveSingleModelMappingHop(byName, resolved)
		if !matched || strings.EqualFold(next, resolved) {
			break
		}
		if lockedThinking == "" && ruleThinking != "" {
			lockedThinking = ruleThinking
		}
		nextKey := strings.ToLower(next)
		if _, seen := visited[nextKey]; seen {
			break
		}
		visited[nextKey] = struct{}{}
		resolved = next
	}
	if lockedThinking != "" {
		base := strings.TrimSpace(thinking.ParseSuffix(resolved).ModelName)
		if base != "" {
			return base + "(" + lockedThinking + ")"
		}
	}
	return resolved
}

func resolveSingleModelMappingHop(byName map[string]activeModelMappingRule, model string) (string, string, bool) {
	if rule, ok := byName[strings.ToLower(model)]; ok {
		if rule.thinking != "" {
			base := strings.TrimSpace(thinking.ParseSuffix(rule.target).ModelName)
			if base != "" {
				return base + "(" + rule.thinking + ")", rule.thinking, true
			}
		}
		return rule.target, "", true
	}
	parsed := thinking.ParseSuffix(model)
	if !parsed.HasSuffix {
		return model, "", false
	}
	base := strings.TrimSpace(parsed.ModelName)
	if base == "" {
		return model, "", false
	}
	rule, ok := byName[strings.ToLower(base)]
	if !ok {
		return model, "", false
	}
	if rule.thinking != "" {
		targetBase := strings.TrimSpace(thinking.ParseSuffix(rule.target).ModelName)
		if targetBase != "" {
			return targetBase + "(" + rule.thinking + ")", rule.thinking, true
		}
	}
	if thinking.ParseSuffix(rule.target).HasSuffix {
		return rule.target, "", true
	}
	return rule.target + "(" + parsed.RawSuffix + ")", "", true
}
