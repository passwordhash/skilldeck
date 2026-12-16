package domain

import (
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestBuildASTEdges(t *testing.T) {
	tests := []struct {
		name          string
		entities      []models.Entity
		overrides     []models.EdgeOverride
		fromEntityID  string
		targetSlug    string
		wantKind      models.EdgeKind
		wantToID      string
		wantVerdict   models.EdgeVerdict
		wantLineStart int
		wantLineEnd   int
		wantQuote     string
	}{
		{
			name:         "frontmatter skill",
			entities:     baseASTEntities(),
			fromEntityID: "skill-a",
			targetSlug:   "skill-b",
			wantKind:     models.EdgeKindMandatoryInvoke,
			wantToID:     "skill-b",
			wantQuote:    "skills: skill-b",
		},
		{
			name:          "references file with exact line span",
			entities:      baseASTEntities(),
			fromEntityID:  "skill-a",
			targetSlug:    "references/guide.md",
			wantKind:      models.EdgeKindReferencesFile,
			wantLineStart: 6,
			wantLineEnd:   6,
			wantQuote:     "See [guide](references/guide.md)",
		},
		{
			name:          "spawns agent with exact line span",
			entities:      baseASTEntities(),
			fromEntityID:  "skill-a",
			targetSlug:    "agent-x",
			wantKind:      models.EdgeKindSpawnsAgent,
			wantToID:      "agent-x",
			wantLineStart: 7,
			wantLineEnd:   7,
			wantQuote:     "Call `agent-x` next",
		},
		{
			name:     "dismissed mention via override",
			entities: baseASTEntities(),
			overrides: []models.EdgeOverride{
				{
					FromEntityID: "skill-a",
					TargetSlug:   "skill-c",
					EdgeKind:     models.EdgeKindConditionalInvoke,
					Verdict:      models.EdgeVerdictDismissed,
				},
			},
			fromEntityID:  "skill-a",
			targetSlug:    "skill-c",
			wantKind:      models.EdgeKindConditionalInvoke,
			wantToID:      "skill-c",
			wantVerdict:   models.EdgeVerdictDismissed,
			wantLineStart: 8,
			wantLineEnd:   8,
			wantQuote:     "Or use `/skill:skill-c`",
		},
		{
			name: "project scoped entity shadows global regardless of slice order",
			entities: []models.Entity{
				{
					ID:            "proj-helper",
					Kind:          models.EntityKindSkill,
					CanonicalName: "helper",
					ProjectRoot:   "/repo",
				},
				{
					ID:            "global-helper",
					Kind:          models.EntityKindSkill,
					CanonicalName: "helper",
				},
				{
					ID:            "proj-caller",
					Kind:          models.EntityKindSkill,
					CanonicalName: "caller",
					ProjectRoot:   "/repo",
					Frontmatter:   models.FrontmatterMeta{Skills: []string{"helper"}},
				},
			},
			fromEntityID: "proj-caller",
			targetSlug:   "helper",
			wantKind:     models.EdgeKindMandatoryInvoke,
			wantToID:     "proj-helper",
			wantQuote:    "skills: helper",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			edges := BuildASTEdges(tt.entities, tt.overrides)
			found := findEdge(edges, tt.fromEntityID, tt.targetSlug, tt.wantKind)
			if found == nil {
				t.Fatalf("edge %s -> %s (%s) not found", tt.fromEntityID, tt.targetSlug, tt.wantKind)
			}
			if found.ToEntityID != tt.wantToID {
				t.Fatalf("ToEntityID = %q, want %q", found.ToEntityID, tt.wantToID)
			}
			if found.Verdict != tt.wantVerdict {
				t.Fatalf("Verdict = %q, want %q", found.Verdict, tt.wantVerdict)
			}
			if found.LineStart != tt.wantLineStart || found.LineEnd != tt.wantLineEnd {
				t.Fatalf("lines = (%d, %d), want (%d, %d)", found.LineStart, found.LineEnd, tt.wantLineStart, tt.wantLineEnd)
			}
			if found.QuoteText != tt.wantQuote {
				t.Fatalf("QuoteText = %q, want %q", found.QuoteText, tt.wantQuote)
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
			result := DetectBrokenEdges(DetectBrokenEdgesParams{
				Entities:  entities,
				Edges:     edges,
				Policies:  tt.policies,
				Harnesses: []models.HarnessDescriptor{harness},
			})
			if len(result.Issues) != tt.wantIssueCount {
				t.Fatalf("len(Issues) = %d, want %d", len(result.Issues), tt.wantIssueCount)
			}
		})
	}
}

func baseASTEntities() []models.Entity {
	return []models.Entity{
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
					LineEnd:   8,
					Text:      "# Header\nSee [guide](references/guide.md)\nCall `agent-x` next\nOr use `/skill:skill-c`",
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
