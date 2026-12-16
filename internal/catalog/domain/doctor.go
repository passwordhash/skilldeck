package domain

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type DiagnoseParams struct {
	Entities     []models.Entity
	Mounts       []models.MountInstance
	Edges        []models.GraphEdge
	Policies     []models.PolicyRule
	Collisions   []models.JevCollisionRecord
	Harnesses    []models.HarnessDescriptor
	RawAnomalies []models.DoctorIssue
	ProjectRoot  string
}

func DiagnoseCatalog(params DiagnoseParams) models.DoctorSummary {
	byID := make(map[string]models.Entity, len(params.Entities))
	mountsByEntity := make(map[string][]models.MountInstance, len(params.Entities))
	for _, entity := range params.Entities {
		byID[entity.ID] = entity
		mountsByEntity[entity.ID] = append(mountsByEntity[entity.ID], entity.Mounts...)
	}
	for _, mount := range params.Mounts {
		if !containsMountID(mountsByEntity[mount.EntityID], mount.ID) {
			mountsByEntity[mount.EntityID] = append(mountsByEntity[mount.EntityID], mount)
		}
	}

	var issues []models.DoctorIssue

	brokenResult := DetectBrokenEdges(DetectBrokenEdgesParams{
		Entities:    params.Entities,
		Edges:       params.Edges,
		Policies:    params.Policies,
		Harnesses:   params.Harnesses,
		ProjectRoot: params.ProjectRoot,
	})
	issues = append(issues, brokenResult.Issues...)

	for _, collision := range params.Collisions {
		if collision.Probability < 0.65 {
			continue
		}
		entityA := byID[collision.EntityAID]
		entityB := byID[collision.EntityBID]
		nameA := entityA.CanonicalName
		if nameA == "" {
			nameA = collision.EntityAID
		}
		nameB := entityB.CanonicalName
		if nameB == "" {
			nameB = collision.EntityBID
		}
		issues = append(issues, models.DoctorIssue{
			ID:               fmt.Sprintf("trigger_collision:%s", collision.PairKey),
			Kind:             models.IssueTriggerCollision,
			Severity:         models.IssueSeverityWarning,
			Title:            fmt.Sprintf("Trigger collision between %q and %q", nameA, nameB),
			Detail:           fmt.Sprintf("semantic trigger overlap probability %.2f >= 0.65", collision.Probability),
			EntityID:         collision.EntityAID,
			EntityName:       nameA,
			DependencyName:   nameB,
			SuggestedActions: []models.FixAction{models.FixActionSetManual},
		})
	}

	for _, entity := range params.Entities {
		if entity.ManualRecommendProb > 0.80 {
			for _, harness := range params.Harnesses {
				mode := resolveEffectiveMode(entity, harness, params.Policies, params.ProjectRoot)
				if mode == models.VisibilityModeAuto {
					issues = append(issues, models.DoctorIssue{
						ID:               fmt.Sprintf("safety_manual:%s:%s", entity.ID, harness.ID),
						Kind:             models.IssueSafetyManualAdvice,
						Severity:         models.IssueSeverityWarning,
						Title:            fmt.Sprintf("Consider manual mode for %q in %s", entity.CanonicalName, harness.ID),
						Detail:           fmt.Sprintf("manual recommendation probability %.2f > 0.80 while mode is auto", entity.ManualRecommendProb),
						EntityID:         entity.ID,
						EntityName:       entity.CanonicalName,
						HarnessID:        harness.ID,
						CanonicalPath:    entity.CanonicalPath,
						SuggestedActions: []models.FixAction{models.FixActionSetManual},
					})
				}
			}
		}

		entityMounts := mountsByEntity[entity.ID]
		if entity.HasDrift || hasSplitBrainDrift(entityMounts) {
			issues = append(issues, models.DoctorIssue{
				ID:               fmt.Sprintf("split_brain_drift:%s", entity.ID),
				Kind:             models.IssueSplitBrainDrift,
				Severity:         models.IssueSeverityWarning,
				Title:            fmt.Sprintf("Split-brain drift detected for %q", entity.CanonicalName),
				Detail:           "multiple physical copies differ in content hash",
				EntityID:         entity.ID,
				EntityName:       entity.CanonicalName,
				TargetPath:       findSplitBrainTargetPath(entity, entityMounts),
				CanonicalPath:    entity.CanonicalPath,
				SuggestedActions: []models.FixAction{models.FixActionRelinkToCanonical},
			})
		}

		if duplicatePath := findDuplicateGlobalMount(entityMounts); duplicatePath != "" {
			issues = append(issues, models.DoctorIssue{
				ID:               fmt.Sprintf("duplicate_mount:%s", entity.ID),
				Kind:             models.IssueDuplicateMount,
				Severity:         models.IssueSeverityWarning,
				Title:            fmt.Sprintf("Duplicate global mounts for %q", entity.CanonicalName),
				Detail:           "entity is mounted in both .agents/skills and .pi/agent/skills",
				EntityID:         entity.ID,
				EntityName:       entity.CanonicalName,
				TargetPath:       duplicatePath,
				CanonicalPath:    entity.CanonicalPath,
				SuggestedActions: []models.FixAction{models.FixActionDedupMount},
			})
		}

		if entity.Frontmatter.Name != "" && entity.CanonicalName != "" && entity.Frontmatter.Name != entity.CanonicalName {
			issues = append(issues, models.DoctorIssue{
				ID:            fmt.Sprintf("name_mismatch:%s", entity.ID),
				Kind:          models.IssueNameMismatch,
				Severity:      models.IssueSeverityInfo,
				Title:         fmt.Sprintf("Name mismatch for %q", entity.CanonicalName),
				Detail:        fmt.Sprintf("frontmatter name %q differs from directory canonical name %q", entity.Frontmatter.Name, entity.CanonicalName),
				EntityID:      entity.ID,
				EntityName:    entity.CanonicalName,
				CanonicalPath: entity.CanonicalPath,
			})
		}
	}

	issues = append(issues, params.RawAnomalies...)

	summary := models.DoctorSummary{
		TotalCount: len(issues),
		Issues:     issues,
	}
	for _, issue := range issues {
		switch issue.Severity {
		case models.IssueSeverityError:
			summary.ErrorCount++
		case models.IssueSeverityWarning:
			summary.WarningCount++
		case models.IssueSeverityInfo:
			summary.InfoCount++
		}
	}
	return summary
}

func containsMountID(mounts []models.MountInstance, id string) bool {
	if id == "" {
		return false
	}
	for _, mount := range mounts {
		if mount.ID == id {
			return true
		}
	}
	return false
}

func hasSplitBrainDrift(mounts []models.MountInstance) bool {
	hashes := make(map[string]bool)
	physicalCount := 0
	for _, mount := range mounts {
		if mount.IsSymlink || mount.IsBroken || mount.MountSHA256 == "" {
			continue
		}
		physicalCount++
		hashes[mount.MountSHA256] = true
	}
	return physicalCount > 1 && len(hashes) > 1
}

func findSplitBrainTargetPath(entity models.Entity, mounts []models.MountInstance) string {
	canonicalClean := filepath.Clean(entity.CanonicalPath)
	canonicalDir := canonicalClean
	if filepath.Base(canonicalClean) == "SKILL.md" {
		canonicalDir = filepath.Dir(canonicalClean)
	}
	fallback := ""
	for _, mount := range mounts {
		if mount.IsSymlink || mount.IsBroken || mount.MountPath == "" {
			continue
		}
		candidate := filepath.Clean(mount.MountPath)
		if candidate == canonicalClean || candidate == canonicalDir {
			continue
		}
		target := candidate
		if entity.Kind == models.EntityKindSkill && filepath.Base(target) != "SKILL.md" {
			target = filepath.Join(target, "SKILL.md")
		}
		if target == canonicalClean {
			continue
		}
		if entity.ContentSHA256 != "" && mount.MountSHA256 != "" && mount.MountSHA256 != entity.ContentSHA256 {
			return target
		}
		if fallback == "" {
			fallback = target
		}
	}
	return fallback
}

func findDuplicateGlobalMount(mounts []models.MountInstance) string {
	hasAgentsSkills := false
	piSkillsPath := ""
	for _, mount := range mounts {
		if mount.Scope != models.PolicyScopeGlobal {
			continue
		}
		normalized := strings.ReplaceAll(mount.MountPath, "\\", "/")
		if strings.Contains(normalized, "/.agents/skills/") {
			hasAgentsSkills = true
		}
		if strings.Contains(normalized, "/.pi/agent/skills/") {
			piSkillsPath = mount.MountPath
		}
	}
	if hasAgentsSkills && piSkillsPath != "" {
		return piSkillsPath
	}
	return ""
}
