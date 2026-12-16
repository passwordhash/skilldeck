package domain

import (
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestEvaluateCompatibility(t *testing.T) {
	entity := models.Entity{
		Kind: models.EntityKindAgent,
		Frontmatter: models.FrontmatterMeta{
			ExcludeTools: []string{"bash"},
			RawFields:    map[string]any{"omitClaudeMd": true},
		},
	}

	tests := []struct {
		name       string
		descriptor models.HarnessDescriptor
		wantStatus models.CompatibilityStatus
	}{
		{
			name: "pi native",
			descriptor: models.HarnessDescriptor{
				ID:             models.HarnessPi,
				SupportedKinds: []models.EntityKind{models.EntityKindSkill, models.EntityKindAgent},
				SupportedModes: map[models.EntityKind][]models.VisibilityMode{
					models.EntityKindAgent: {models.VisibilityModeAuto, models.VisibilityModeManual, models.VisibilityModeOff},
				},
			},
			wantStatus: models.CompatibilityNative,
		},
		{
			name: "codex convertible",
			descriptor: models.HarnessDescriptor{
				ID:               models.HarnessCodex,
				SupportedKinds:   []models.EntityKind{models.EntityKindSkill},
				ConvertibleKinds: []models.EntityKind{models.EntityKindAgent},
			},
			wantStatus: models.CompatibilityConvertible,
		},
		{
			name: "antigravity unsupported",
			descriptor: models.HarnessDescriptor{
				ID:             models.HarnessAntigravity,
				SupportedKinds: []models.EntityKind{models.EntityKindSkill},
			},
			wantStatus: models.CompatibilityUnsupported,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := EvaluateCompatibility(entity, []models.HarnessDescriptor{tt.descriptor})
			report := reports[tt.descriptor.ID]
			if report.Status != tt.wantStatus {
				t.Fatalf("Status for %s = %q, want %q", tt.descriptor.ID, report.Status, tt.wantStatus)
			}
		})
	}
}

func TestDiagnoseCatalog(t *testing.T) {
	harness := models.HarnessDescriptor{
		ID:             models.HarnessPi,
		SupportedKinds: []models.EntityKind{models.EntityKindSkill},
	}

	tests := []struct {
		name     string
		params   DiagnoseParams
		wantKind models.IssueKind
	}{
		{
			name: "trigger collision",
			params: DiagnoseParams{
				Entities:  []models.Entity{{ID: "e1", Kind: models.EntityKindSkill, CanonicalName: "deploy"}},
				Harnesses: []models.HarnessDescriptor{harness},
				Collisions: []models.JevCollisionRecord{
					{PairKey: "e1:e2", EntityAID: "e1", EntityBID: "e2", Probability: 0.80},
				},
			},
			wantKind: models.IssueTriggerCollision,
		},
		{
			name: "safety manual advice",
			params: DiagnoseParams{
				Entities: []models.Entity{
					{
						ID:                  "e1",
						Kind:                models.EntityKindSkill,
						CanonicalName:       "deploy",
						ManualRecommendProb: 0.92,
						Mounts: []models.MountInstance{
							{ID: "m1", EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
						},
					},
				},
				Harnesses: []models.HarnessDescriptor{harness},
			},
			wantKind: models.IssueSafetyManualAdvice,
		},
		{
			name: "split brain drift",
			params: DiagnoseParams{
				Entities: []models.Entity{
					{
						ID:            "e1",
						Kind:          models.EntityKindSkill,
						CanonicalName: "deploy",
						Mounts: []models.MountInstance{
							{ID: "m1", EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, MountSHA256: "hash-1"},
							{ID: "m2", EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, MountSHA256: "hash-2"},
						},
					},
				},
				Harnesses: []models.HarnessDescriptor{harness},
			},
			wantKind: models.IssueSplitBrainDrift,
		},
		{
			name: "duplicate mount",
			params: DiagnoseParams{
				Entities: []models.Entity{
					{
						ID:            "e1",
						Kind:          models.EntityKindSkill,
						CanonicalName: "deploy",
						Mounts: []models.MountInstance{
							{ID: "m1", EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, MountPath: "/home/u/.agents/skills/deploy"},
							{ID: "m2", EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, MountPath: "/home/u/.pi/agent/skills/deploy"},
						},
					},
				},
				Harnesses: []models.HarnessDescriptor{harness},
			},
			wantKind: models.IssueDuplicateMount,
		},
		{
			name: "name mismatch",
			params: DiagnoseParams{
				Entities: []models.Entity{
					{
						ID:            "e1",
						Kind:          models.EntityKindSkill,
						CanonicalName: "deploy",
						Frontmatter:   models.FrontmatterMeta{Name: "deploy-v2"},
					},
				},
				Harnesses: []models.HarnessDescriptor{harness},
			},
			wantKind: models.IssueNameMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := DiagnoseCatalog(tt.params)
			if !hasIssueKind(summary.Issues, tt.wantKind) {
				t.Fatalf("expected issue kind %q in summary", tt.wantKind)
			}
		})
	}
}

func TestBuildContextPreview(t *testing.T) {
	harness := models.HarnessDescriptor{
		ID:             models.HarnessPi,
		SupportedKinds: []models.EntityKind{models.EntityKindSkill},
	}

	tests := []struct {
		name               string
		params             ContextPreviewParams
		wantShadowedCount  int
		wantConflictsCount int
		wantInstrTokens    int
		wantAutoTokens     int
		wantTotalTokens    int
		wantTopDeadWeight  string
	}{
		{
			name: "project shadowing and dead weight ordering",
			params: ContextPreviewParams{
				Harness:     harness,
				ProjectRoot: "/repo",
				Layers: []models.ContextStackLayer{
					{Order: 1, Label: "AGENTS.md", Tokens: 100, Exists: true},
				},
				Entities: []models.Entity{
					{
						ID:            "global-shared",
						Kind:          models.EntityKindSkill,
						CanonicalName: "lint",
						CanonicalPath: "/global/lint/SKILL.md",
						DescTokens:    50,
						Mounts: []models.MountInstance{
							{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
						},
					},
					{
						ID:            "project-shared",
						Kind:          models.EntityKindSkill,
						CanonicalName: "lint",
						CanonicalPath: "/repo/lint/SKILL.md",
						ProjectRoot:   "/repo",
						DescTokens:    40,
						Mounts: []models.MountInstance{
							{HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject, ProjectRoot: "/repo", DetectedMode: models.VisibilityModeAuto},
						},
					},
					{
						ID:            "global-heavy",
						Kind:          models.EntityKindSkill,
						CanonicalName: "heavy",
						CanonicalPath: "/global/heavy/SKILL.md",
						DescTokens:    200,
						Mounts: []models.MountInstance{
							{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
						},
					},
				},
			},
			wantShadowedCount:  1,
			wantConflictsCount: 1,
			wantInstrTokens:    100,
			wantAutoTokens:     240,
			wantTotalTokens:    340,
			wantTopDeadWeight:  "heavy",
		},
		{
			name: "global only without shadowing",
			params: ContextPreviewParams{
				Harness: harness,
				Layers: []models.ContextStackLayer{
					{Order: 1, Label: "AGENTS.md", Tokens: 60, Exists: true},
				},
				Entities: []models.Entity{
					{
						ID:             "global-active",
						Kind:           models.EntityKindSkill,
						CanonicalName:  "active",
						DescTokens:     30,
						Activations30d: 4,
						Mounts: []models.MountInstance{
							{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
						},
					},
				},
			},
			wantShadowedCount:  0,
			wantConflictsCount: 0,
			wantInstrTokens:    60,
			wantAutoTokens:     30,
			wantTotalTokens:    90,
			wantTopDeadWeight:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			preview := BuildContextPreview(tt.params)
			if len(preview.ShadowedItems) != tt.wantShadowedCount {
				t.Fatalf("len(ShadowedItems) = %d, want %d", len(preview.ShadowedItems), tt.wantShadowedCount)
			}
			if len(preview.NameConflicts) != tt.wantConflictsCount {
				t.Fatalf("len(NameConflicts) = %d, want %d", len(preview.NameConflicts), tt.wantConflictsCount)
			}
			if preview.InstructionTokens != tt.wantInstrTokens || preview.AutoSkillTokens != tt.wantAutoTokens || preview.TotalStartupTokens != tt.wantTotalTokens {
				t.Fatalf("tokens = (%d, %d, %d), want (%d, %d, %d)",
					preview.InstructionTokens, preview.AutoSkillTokens, preview.TotalStartupTokens,
					tt.wantInstrTokens, tt.wantAutoTokens, tt.wantTotalTokens)
			}
			if tt.wantTopDeadWeight != "" && (len(preview.DeadWeightItems) == 0 || preview.DeadWeightItems[0].CanonicalName != tt.wantTopDeadWeight) {
				t.Fatalf("top dead weight = %+v, want %q", preview.DeadWeightItems, tt.wantTopDeadWeight)
			}
		})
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
