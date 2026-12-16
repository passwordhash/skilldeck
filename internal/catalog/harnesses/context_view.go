package harnesses

import (
	"path/filepath"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func resolvePolicySlugs(harnessID models.HarnessID, params ResolveContextParams) ([]string, []string, []string) {
	policyByEntity := make(map[string]models.VisibilityMode)
	for _, rule := range params.Policies {
		if rule.HarnessID != harnessID {
			continue
		}
		switch rule.Scope {
		case models.PolicyScopeGlobal:
			if _, exists := policyByEntity[rule.EntityID]; !exists {
				policyByEntity[rule.EntityID] = rule.DesiredMode
			}
		case models.PolicyScopeProject:
			if rule.ProjectRoot == params.ProjectRoot {
				policyByEntity[rule.EntityID] = rule.DesiredMode
			}
		}
	}
	autoSlugs := make([]string, 0)
	manualSlugs := make([]string, 0)
	offSlugs := make([]string, 0)
	for _, entity := range params.Entities {
		mode, exists := policyByEntity[entity.ID]
		if !exists {
			mode = models.VisibilityModeAuto
		}
		switch mode {
		case models.VisibilityModeAuto:
			autoSlugs = append(autoSlugs, entity.CanonicalName)
		case models.VisibilityModeManual:
			manualSlugs = append(manualSlugs, entity.CanonicalName)
		case models.VisibilityModeOff:
			offSlugs = append(offSlugs, entity.CanonicalName)
		}
	}
	return uniqueSortedStrings(autoSlugs), uniqueSortedStrings(manualSlugs), uniqueSortedStrings(offSlugs)
}

func ancestorInstructionFiles(projectRoot, stopDir, fileName string) []string {
	if projectRoot == "" {
		return nil
	}
	cleanProject := filepath.Clean(projectRoot)
	cleanStop := filepath.Clean(stopDir)
	collected := make([]string, 0)
	current := filepath.Dir(cleanProject)
	for current != "" && current != "." {
		candidate := filepath.Join(current, fileName)
		if pathExists(candidate) {
			collected = append(collected, candidate)
		}
		if current == cleanStop {
			break
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	for left, right := 0, len(collected)-1; left < right; left, right = left+1, right-1 {
		collected[left], collected[right] = collected[right], collected[left]
	}
	return collected
}
