package registry

import (
	"strings"
	"time"
)

const maxRegistryMappingHops = 4

// GlobalModelMapping describes a client-visible logical model mapped to a target model.
type GlobalModelMapping struct {
	Name        string
	Target      string
	DisplayName string
	Thinking    string
}

// SetGlobalModelMappings replaces the registry's global logical-to-target model mappings
// while preserving the current expose-only mode, and invalidates cached model list snapshots.
func (r *ModelRegistry) SetGlobalModelMappings(mappings []GlobalModelMapping) {
	if r == nil {
		return
	}
	r.mutex.RLock()
	exposeOnly := r.exposeOnlyMappedModels
	r.mutex.RUnlock()
	r.SetGlobalModelMappingsConfig(mappings, exposeOnly)
}

// SetGlobalModelMappingsConfig replaces both the registry's global mappings and the
// expose-only-mapped-models switch, invalidating cached model list snapshots on change.
func (r *ModelRegistry) SetGlobalModelMappingsConfig(mappings []GlobalModelMapping, exposeOnlyMapped bool) {
	if r == nil {
		return
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if len(mappings) == 0 {
		if len(r.globalModelMappings) == 0 && r.exposeOnlyMappedModels == exposeOnlyMapped {
			return
		}
		r.globalModelMappings = nil
		r.globalModelMappingByKey = nil
		r.exposeOnlyMappedModels = exposeOnlyMapped
		r.invalidateAvailableModelsCacheLocked()
		return
	}

	next := make([]GlobalModelMapping, 0, len(mappings))
	byKey := make(map[string]GlobalModelMapping, len(mappings))
	for _, entry := range mappings {
		name := strings.TrimSpace(entry.Name)
		target := strings.TrimSpace(entry.Target)
		if name == "" || target == "" || strings.EqualFold(name, target) {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := byKey[key]; exists {
			continue
		}
		cleaned := GlobalModelMapping{
			Name:        name,
			Target:      target,
			DisplayName: strings.TrimSpace(entry.DisplayName),
			Thinking:    strings.ToLower(strings.TrimSpace(entry.Thinking)),
		}
		next = append(next, cleaned)
		byKey[key] = cleaned
	}

	if r.exposeOnlyMappedModels == exposeOnlyMapped && len(next) == len(r.globalModelMappings) {
		same := true
		for i := range next {
			if next[i] != r.globalModelMappings[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}

	r.globalModelMappings = next
	r.globalModelMappingByKey = byKey
	r.exposeOnlyMappedModels = exposeOnlyMapped
	r.invalidateAvailableModelsCacheLocked()
}

func stripTrailingModelSuffix(modelID string) string {
	trimmed := strings.TrimSpace(modelID)
	if !strings.HasSuffix(trimmed, ")") {
		return trimmed
	}
	openIdx := strings.LastIndexByte(trimmed, '(')
	if openIdx <= 0 {
		return trimmed
	}
	base := strings.TrimSpace(trimmed[:openIdx])
	if base == "" {
		return trimmed
	}
	return base
}

func (r *ModelRegistry) resolveGlobalModelTargetLocked(modelID string) (string, bool) {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" || len(r.globalModelMappingByKey) == 0 {
		return modelID, false
	}

	current := trimmed
	matchedAny := false
	visited := map[string]struct{}{strings.ToLower(current): {}}
	for hop := 0; hop < maxRegistryMappingHops; hop++ {
		entry, ok := r.globalModelMappingByKey[strings.ToLower(current)]
		if !ok {
			base := stripTrailingModelSuffix(current)
			if base == current {
				break
			}
			entry, ok = r.globalModelMappingByKey[strings.ToLower(base)]
			if !ok {
				break
			}
		}
		next := strings.TrimSpace(entry.Target)
		if next == "" || strings.EqualFold(next, current) {
			break
		}
		nextKey := strings.ToLower(next)
		if _, seen := visited[nextKey]; seen {
			break
		}
		visited[nextKey] = struct{}{}
		current = next
		matchedAny = true
	}
	return current, matchedAny
}

func (r *ModelRegistry) findRegistrationByIDLocked(modelID string) *ModelRegistration {
	if reg, ok := r.models[modelID]; ok && reg != nil {
		return reg
	}
	for id, reg := range r.models {
		if reg != nil && strings.EqualFold(id, modelID) {
			return reg
		}
	}
	return nil
}

func (r *ModelRegistry) lookupTargetModelInfoLocked(target string, provider string) *ModelInfo {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil
	}
	candidates := []string{target}
	if base := stripTrailingModelSuffix(target); base != target {
		candidates = append(candidates, base)
	}
	for _, candidate := range candidates {
		if reg := r.findRegistrationByIDLocked(candidate); reg != nil {
			if provider != "" && reg.InfoByProvider != nil {
				if reg.Providers != nil {
					if count, ok := reg.Providers[provider]; ok && count > 0 {
						if info, ok := reg.InfoByProvider[provider]; ok && info != nil {
							return cloneModelInfo(info)
						}
					}
				}
			}
			if reg.Info != nil {
				return cloneModelInfo(reg.Info)
			}
		}
	}
	for _, candidate := range candidates {
		if staticInfo := LookupStaticModelInfo(candidate); staticInfo != nil {
			return cloneModelInfo(staticInfo)
		}
	}
	return nil
}

func (r *ModelRegistry) synthesizeMappedModelInfoLocked(mapping GlobalModelMapping, provider string, now time.Time) *ModelInfo {
	resolvedTarget, ok := r.resolveGlobalModelTargetLocked(mapping.Name)
	if !ok {
		resolvedTarget = mapping.Target
	}
	targetBase := stripTrailingModelSuffix(resolvedTarget)

	info := r.lookupTargetModelInfoLocked(resolvedTarget, provider)
	if info == nil {
		info = &ModelInfo{
			Object:  "model",
			OwnedBy: "mapping",
			Created: now.Unix(),
		}
	}

	info.ID = mapping.Name
	info.Name = mapping.Name
	if strings.TrimSpace(info.Object) == "" {
		info.Object = "model"
	}
	if strings.TrimSpace(info.OwnedBy) == "" {
		info.OwnedBy = "mapping"
	}
	if strings.TrimSpace(info.MetadataModelID) == "" && targetBase != "" {
		info.MetadataModelID = targetBase
	}
	if mapping.DisplayName != "" {
		info.DisplayName = mapping.DisplayName
	} else {
		info.DisplayName = mapping.Name + " → " + mapping.Target
	}
	if strings.TrimSpace(info.Description) == "" {
		info.Description = "Global model mapping to " + mapping.Target
	}
	return info
}
