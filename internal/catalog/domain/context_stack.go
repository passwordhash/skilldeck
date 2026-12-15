package domain

import (
	"sort"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type ContextPreviewParams struct {
	Harness     models.HarnessDescriptor
	ProjectRoot string
	Layers      []models.ContextStackLayer
	Entities    []models.Entity
	Policies    []models.PolicyRule
}

type entityNameKey struct {
	kind          models.EntityKind
	canonicalName string
}

func BuildContextPreview(params ContextPreviewParams) models.ContextPreview {
	preview := models.ContextPreview{
		HarnessID:   params.Harness.ID,
		ProjectRoot: params.ProjectRoot,
		Layers:      params.Layers,
	}

	for _, layer := range params.Layers {
		preview.InstructionTokens += layer.Tokens
	}

	projectEntitiesByKey := make(map[entityNameKey]models.Entity)
	var relevantEntities []models.Entity

	for _, entity := range params.Entities {
		isGlobal := entity.ProjectRoot == ""
		isMatchingProject := params.ProjectRoot != "" && entity.ProjectRoot == params.ProjectRoot
		if !isGlobal && !isMatchingProject {
			continue
		}
		relevantEntities = append(relevantEntities, entity)
		if isMatchingProject {
			key := entityNameKey{kind: entity.Kind, canonicalName: entity.CanonicalName}
			projectEntitiesByKey[key] = entity
		}
	}

	conflictSet := make(map[string]bool)

	for _, entity := range relevantEntities {
		mode := resolveEffectiveMode(entity, params.Harness, params.Policies, params.ProjectRoot)
		item := models.EffectiveContextItem{
			EntityID:       entity.ID,
			CanonicalName:  entity.CanonicalName,
			Kind:           entity.Kind,
			EffectiveMode:  mode,
			SourcePath:     entity.CanonicalPath,
			DescTokens:     entity.DescTokens,
			BodyTokens:     entity.BodyTokens,
			Activations30d: entity.Activations30d,
		}

		if entity.ProjectRoot == "" && params.ProjectRoot != "" {
			key := entityNameKey{kind: entity.Kind, canonicalName: entity.CanonicalName}
			if projectEntity, shadowed := projectEntitiesByKey[key]; shadowed {
				item.IsShadowed = true
				item.ShadowedByPath = projectEntity.CanonicalPath
				preview.ShadowedItems = append(preview.ShadowedItems, item)
				if !conflictSet[entity.CanonicalName] {
					conflictSet[entity.CanonicalName] = true
					preview.NameConflicts = append(preview.NameConflicts, entity.CanonicalName)
				}
				continue
			}
		}

		switch mode {
		case models.VisibilityModeAuto:
			preview.AutoItems = append(preview.AutoItems, item)
			preview.AutoSkillTokens += item.DescTokens
			if item.Activations30d == 0 {
				preview.DeadWeightItems = append(preview.DeadWeightItems, item)
			}
		case models.VisibilityModeManual:
			preview.ManualItems = append(preview.ManualItems, item)
		default:
			preview.OffItems = append(preview.OffItems, item)
		}
	}

	sort.Slice(preview.DeadWeightItems, func(i, j int) bool {
		if preview.DeadWeightItems[i].DescTokens != preview.DeadWeightItems[j].DescTokens {
			return preview.DeadWeightItems[i].DescTokens > preview.DeadWeightItems[j].DescTokens
		}
		return preview.DeadWeightItems[i].CanonicalName < preview.DeadWeightItems[j].CanonicalName
	})
	sort.Strings(preview.NameConflicts)

	preview.TotalStartupTokens = preview.InstructionTokens + preview.AutoSkillTokens
	return preview
}
