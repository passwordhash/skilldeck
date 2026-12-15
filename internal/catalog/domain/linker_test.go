package domain

import (
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestBuildASTEdges(t *testing.T) {
	entities := []models.Entity{
		{
			ID:            "skill-a",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-a",
			CanonicalPath: "/skills/skill-a/SKILL.md",
			ContentSHA256: "sha-a",
			Frontmatter: models.FrontmatterMeta{
				Skills: []string{"skill-b"},
			},
			Blocks: []models.MarkdownBlock{
				{
					ID:        "B1",
					LineStart: 5,
					LineEnd:   7,
					Text:      "See [guide](references/guide.md), call `agent-x`, and `/skill:skill-c`.",
				},
			},
		},
		{
			ID:            "skill-b",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-b",
			CanonicalPath: "/skills/skill-b/SKILL.md",
		},
		{
			ID:            "skill-c",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-c",
			CanonicalPath: "/skills/skill-c/SKILL.md",
		},
		{
			ID:            "agent-x",
			Kind:          models.EntityKindAgent,
			CanonicalName: "agent-x",
			CanonicalPath: "/agents/agent-x.md",
		},
	}

	overrides := []models.EdgeOverride{
		{
			FromEntityID: "skill-a",
			TargetSlug:   "skill-c",
			EdgeKind:     models.EdgeKindConditionalInvoke,
			Verdict:      models.EdgeVerdictDismissed,
		},
	}

	edges := BuildASTEdges(entities, overrides)

	tests := []struct {
		name        string
		targetSlug  string
		wantKind    models.EdgeKind
		wantVerdict models.EdgeVerdict
	}{
		{name: "frontmatter skill", targetSlug: "skill-b", wantKind: models.EdgeKindMandatoryInvoke},
		{name: "references file", targetSlug: "references/guide.md", wantKind: models.EdgeKindReferencesFile},
		{name: "spawns agent", targetSlug: "agent-x", wantKind: models.EdgeKindSpawnsAgent},
		{name: "dismissed mention", targetSlug: "skill-c", wantKind: models.EdgeKindConditionalInvoke, wantVerdict: models.EdgeVerdictDismissed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found := findEdge(edges, "skill-a", tt.targetSlug, tt.wantKind)
			if found == nil {
				t.Fatalf("edge skill-a -> %s (%s) not found", tt.targetSlug, tt.wantKind)
			}
			if found.Verdict != tt.wantVerdict {
				t.Fatalf("Verdict = %q, want %q", found.Verdict, tt.wantVerdict)
			}
		})
	}
}

func TestDetectBrokenEdges(t *testing.T) {
	harness := models.HarnessDescriptor{
		ID:             models.HarnessPi,
		SupportedKinds: []models.EntityKind{models.EntityKindSkill, models.EntityKindAgent},
	}

	entities := []models.Entity{
		{
			ID:            "a",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-a",
			Mounts: []models.MountInstance{
				{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
			},
		},
		{
			ID:            "b",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-b",
			Mounts: []models.MountInstance{
				{HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DetectedMode: models.VisibilityModeAuto},
			},
		},
		{
			ID:            "c",
			Kind:          models.EntityKindSkill,
			CanonicalName: "skill-c",
		},
	}

	edges := []models.GraphEdge{
		{ID: "e1", FromEntityID: "a", ToEntityID: "b", TargetSlug: "skill-b", EdgeKind: models.EdgeKindMandatoryInvoke},
		{ID: "e2", FromEntityID: "b", ToEntityID: "c", TargetSlug: "skill-c", EdgeKind: models.EdgeKindMandatoryInvoke},
	}

	tests := []struct {
		name           string
		policies       []models.PolicyRule
		wantIssueCount int
	}{
		{
			name:           "transitive and direct broken dependency when c is off",
			policies:       nil,
			wantIssueCount: 2,
		},
		{
			name: "no broken dependency when c enabled by policy",
			policies: []models.PolicyRule{
				{EntityID: "c", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DesiredMode: models.VisibilityModeManual},
			},
			wantIssueCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, issues := DetectBrokenEdges(entities, edges, tt.policies, []models.HarnessDescriptor{harness}, "")
			if len(issues) != tt.wantIssueCount {
				t.Fatalf("len(issues) = %d, want %d", len(issues), tt.wantIssueCount)
			}
		})
	}
}

func findEdge(edges []models.GraphEdge, fromID, targetSlug string, kind models.EdgeKind) *models.GraphEdge {
	for index := range edges {
		edge := &edges[index]
		if edge.FromEntityID == fromID && edge.TargetSlug == targetSlug && edge.EdgeKind == kind {
			return edge
		}
	}
	return nil
}
