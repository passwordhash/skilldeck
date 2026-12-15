package domain

import (
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestEvaluateCompatibility(t *testing.T) {
	descriptors := []models.HarnessDescriptor{
		{
			ID:             models.HarnessPi,
			SupportedKinds: []models.EntityKind{models.EntityKindSkill, models.EntityKindAgent},
			SupportedModes: map[models.EntityKind][]models.VisibilityMode{
				models.EntityKindAgent: {models.VisibilityModeAuto, models.VisibilityModeManual, models.VisibilityModeOff},
			},
		},
		{
			ID:               models.HarnessCodex,
			SupportedKinds:   []models.EntityKind{models.EntityKindSkill},
			ConvertibleKinds: []models.EntityKind{models.EntityKindAgent},
		},
		{
			ID:             models.HarnessAntigravity,
			SupportedKinds: []models.EntityKind{models.EntityKindSkill},
		},
	}

	entity := models.Entity{
		Kind: models.EntityKindAgent,
		Frontmatter: models.FrontmatterMeta{
			ExcludeTools: []string{"bash"},
			RawFields:    map[string]any{"omitClaudeMd": true},
		},
	}

	reports := EvaluateCompatibility(entity, descriptors)

	tests := []struct {
		name       string
		harnessID  models.HarnessID
		wantStatus models.CompatibilityStatus
	}{
		{name: "pi native", harnessID: models.HarnessPi, wantStatus: models.CompatibilityNative},
		{name: "codex convertible", harnessID: models.HarnessCodex, wantStatus: models.CompatibilityConvertible},
		{name: "antigravity unsupported", harnessID: models.HarnessAntigravity, wantStatus: models.CompatibilityUnsupported},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := reports[tt.harnessID]
			if report.Status != tt.wantStatus {
				t.Fatalf("Status for %s = %q, want %q", tt.harnessID, report.Status, tt.wantStatus)
			}
		})
	}
}

func TestDiagnoseCatalog(t *testing.T) {
	harness := models.HarnessDescriptor{
		ID:             models.HarnessPi,
		SupportedKinds: []models.EntityKind{models.EntityKindSkill},
	}

	entity := models.Entity{
		ID:                  "e1",
		Kind:                models.EntityKindSkill,
		CanonicalName:       "deploy",
		ManualRecommendProb: 0.92,
		Frontmatter:         models.FrontmatterMeta{Name: "deploy-v2"},
		Mounts: []models.MountInstance{
			{
				ID:           "m1",
				EntityID:     "e1",
				HarnessID:    models.HarnessPi,
				Scope:        models.PolicyScopeGlobal,
				MountPath:    "/home/u/.agents/skills/deploy",
				DetectedMode: models.VisibilityModeAuto,
				MountSHA256:  "hash-1",
			},
			{
				ID:           "m2",
				EntityID:     "e1",
				HarnessID:    models.HarnessPi,
				Scope:        models.PolicyScopeGlobal,
				MountPath:    "/home/u/.pi/agent/skills/deploy",
				DetectedMode: models.VisibilityModeAuto,
				MountSHA256:  "hash-2",
			},
		},
	}

	summary := DiagnoseCatalog(DiagnoseParams{
		Entities:  []models.Entity{entity},
		Harnesses: []models.HarnessDescriptor{harness},
		Collisions: []models.JevCollisionRecord{
			{PairKey: "e1:e2", EntityAID: "e1", EntityBID: "e2", Probability: 0.80},
		},
	})

	tests := []struct {
		name string
		kind models.IssueKind
	}{
		{name: "trigger collision", kind: models.IssueTriggerCollision},
		{name: "safety manual advice", kind: models.IssueSafetyManualAdvice},
		{name: "split brain drift", kind: models.IssueSplitBrainDrift},
		{name: "duplicate mount", kind: models.IssueDuplicateMount},
		{name: "name mismatch", kind: models.IssueNameMismatch},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !hasIssueKind(summary.Issues, tt.kind) {
				t.Fatalf("expected issue kind %q in summary", tt.kind)
			}
		})
	}
}

func TestBuildContextPreview(t *testing.T) {
	harness := models.HarnessDescriptor{
		ID:             models.HarnessPi,
		SupportedKinds: []models.EntityKind{models.EntityKindSkill},
	}

	entities := []models.Entity{
		{
			ID:             "global-shared",
			Kind:           models.EntityKindSkill,
			CanonicalName:  "lint",
			CanonicalPath:  "/global/lint/SKILL.md",
			DescTokens:     50,
			Activations30d: 0,
			Mounts: []models.MountInstance{
				{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
			},
		},
		{
			ID:             "project-shared",
			Kind:           models.EntityKindSkill,
			CanonicalName:  "lint",
			CanonicalPath:  "/repo/lint/SKILL.md",
			ProjectRoot:    "/repo",
			DescTokens:     40,
			Activations30d: 0,
			Mounts: []models.MountInstance{
				{HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject, ProjectRoot: "/repo", DetectedMode: models.VisibilityModeAuto},
			},
		},
		{
			ID:             "global-heavy",
			Kind:           models.EntityKindSkill,
			CanonicalName:  "heavy",
			CanonicalPath:  "/global/heavy/SKILL.md",
			DescTokens:     200,
			Activations30d: 0,
			Mounts: []models.MountInstance{
				{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
			},
		},
	}

	preview := BuildContextPreview(ContextPreviewParams{
		Harness:     harness,
		ProjectRoot: "/repo",
		Layers: []models.ContextStackLayer{
			{Order: 1, Label: "AGENTS.md", Tokens: 100, Exists: true},
		},
		Entities: entities,
	})

	if len(preview.ShadowedItems) != 1 || !preview.ShadowedItems[0].IsShadowed {
		t.Fatalf("expected 1 shadowed item, got %d", len(preview.ShadowedItems))
	}
	if len(preview.NameConflicts) != 1 || preview.NameConflicts[0] != "lint" {
		t.Fatalf("expected name conflict [lint], got %v", preview.NameConflicts)
	}
	if preview.InstructionTokens != 100 || preview.AutoSkillTokens != 240 || preview.TotalStartupTokens != 340 {
		t.Fatalf("unexpected tokens: instr=%d auto=%d total=%d", preview.InstructionTokens, preview.AutoSkillTokens, preview.TotalStartupTokens)
	}
	if len(preview.DeadWeightItems) != 2 || preview.DeadWeightItems[0].CanonicalName != "heavy" {
		t.Fatalf("expected dead weight sorted descending by DescTokens, got %+v", preview.DeadWeightItems)
	}
}

func hasIssueKind(issues []models.DoctorIssue, kind models.IssueKind) bool {
	for _, issue := range issues {
		if issue.Kind == kind {
			return true
		}
	}
	return false
}
