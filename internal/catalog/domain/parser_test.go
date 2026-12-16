package domain

import (
	"strings"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "empty", text: "", want: 0},
		{name: "whitespace only", text: "   \n\t ", want: 0},
		{name: "four chars", text: "abcd", want: 1},
		{name: "five chars rounds up", text: "abcde", want: 2},
		{name: "trimmed", text: "  hello world  ", want: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EstimateTokens(tt.text)
			if got != tt.want {
				t.Fatalf("EstimateTokens(%q) = %d, want %d", tt.text, got, tt.want)
			}
		})
	}
}

func TestParseDocument(t *testing.T) {
	tests := []struct {
		name            string
		kind            models.EntityKind
		raw             string
		wantName        string
		wantHint        string
		wantDisable     bool
		wantSkills      int
		wantExclude     int
		wantBlocksCount int
		wantErr         bool
	}{
		{
			name: "yaml frontmatter with comma excludeTools",
			kind: models.EntityKindSkill,
			raw: "---\n" +
				"name: deploy-app\n" +
				"description: Deploy service\n" +
				"argument-hint: <env>\n" +
				"disable-model-invocation: true\n" +
				"skills:\n" +
				"  - auth-helper\n" +
				"  - k8s-check\n" +
				"excludeTools: edit, write\n" +
				"---\n" +
				"# Overview\n\n" +
				"Use `auth-helper` before deploying.\n",
			wantName:        "deploy-app",
			wantHint:        "<env>",
			wantDisable:     true,
			wantSkills:      2,
			wantExclude:     2,
			wantBlocksCount: 1,
		},
		{
			name: "toml frontmatter",
			kind: models.EntityKindAgent,
			raw: "+++\n" +
				"name = \"reviewer\"\n" +
				"description = \"Code reviewer\"\n" +
				"excludeTools = [\"bash\", \"write\"]\n" +
				"+++\n" +
				"# Instructions\n\n" +
				"Review pull requests carefully.\n",
			wantName:        "reviewer",
			wantExclude:     2,
			wantBlocksCount: 1,
		},
		{
			name: "pure toml agent",
			kind: models.EntityKindAgent,
			raw: "name = \"codex-agent\"\n" +
				"description = \"Pure TOML agent\"\n" +
				"developer_instructions = \"# Role\\n\\nAct as reviewer.\"\n",
			wantName:        "codex-agent",
			wantBlocksCount: 1,
		},
		{
			name:    "invalid yaml frontmatter",
			kind:    models.EntityKindSkill,
			raw:     "---\nname: [unclosed\n---\nbody\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := ParseDocument(tt.kind, tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if parsed.Frontmatter.Name != tt.wantName {
				t.Fatalf("Name = %q, want %q", parsed.Frontmatter.Name, tt.wantName)
			}
			if parsed.Frontmatter.ArgumentHint != tt.wantHint {
				t.Fatalf("ArgumentHint = %q, want %q", parsed.Frontmatter.ArgumentHint, tt.wantHint)
			}
			if parsed.Frontmatter.DisableModelInvocation != tt.wantDisable {
				t.Fatalf("DisableModelInvocation = %v, want %v", parsed.Frontmatter.DisableModelInvocation, tt.wantDisable)
			}
			if len(parsed.Frontmatter.Skills) != tt.wantSkills {
				t.Fatalf("len(Skills) = %d, want %d", len(parsed.Frontmatter.Skills), tt.wantSkills)
			}
			if len(parsed.Frontmatter.ExcludeTools) != tt.wantExclude {
				t.Fatalf("len(ExcludeTools) = %d, want %d", len(parsed.Frontmatter.ExcludeTools), tt.wantExclude)
			}
			if len(parsed.Blocks) != tt.wantBlocksCount {
				t.Fatalf("len(Blocks) = %d, want %d", len(parsed.Blocks), tt.wantBlocksCount)
			}
		})
	}
}

func TestParseOpenAIYAML(t *testing.T) {
	trueVal := true
	falseVal := false

	tests := []struct {
		name      string
		raw       string
		wantAllow *bool
		wantTitle string
		wantDesc  string
		wantErr   bool
	}{
		{
			name:      "explicit false",
			raw:       "policy:\n  allow_implicit_invocation: false\ninterface:\n  display_name: Deploy\n  short_description: Safe deploy\n",
			wantAllow: &falseVal,
			wantTitle: "Deploy",
			wantDesc:  "Safe deploy",
		},
		{
			name:      "explicit true",
			raw:       "policy:\n  allow_implicit_invocation: true\ninterface:\n  display_name: Lint\n",
			wantAllow: &trueVal,
			wantTitle: "Lint",
			wantDesc:  "",
		},
		{
			name:    "invalid yaml",
			raw:     "policy: [bad",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta, err := ParseOpenAIYAML(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (meta.AllowImplicitInvocation == nil) != (tt.wantAllow == nil) {
				t.Fatalf("AllowImplicitInvocation = %v, want %v", meta.AllowImplicitInvocation, tt.wantAllow)
			}
			if meta.AllowImplicitInvocation != nil && *meta.AllowImplicitInvocation != *tt.wantAllow {
				t.Fatalf("*AllowImplicitInvocation = %v, want %v", *meta.AllowImplicitInvocation, *tt.wantAllow)
			}
			if meta.DisplayName != tt.wantTitle {
				t.Fatalf("DisplayName = %q, want %q", meta.DisplayName, tt.wantTitle)
			}
			if meta.ShortDescription != tt.wantDesc {
				t.Fatalf("ShortDescription = %q, want %q", meta.ShortDescription, tt.wantDesc)
			}
		})
	}
}

func TestUnifiedLineDiff(t *testing.T) {
	tests := []struct {
		name      string
		textA     string
		textB     string
		wantEmpty bool
		wantSub   string
	}{
		{
			name:      "identical texts",
			textA:     "line1\nline2\n",
			textB:     "line1\nline2\n",
			wantEmpty: true,
		},
		{
			name:    "single line change",
			textA:   "alpha\nbeta\ngamma\n",
			textB:   "alpha\nBETA\ngamma\n",
			wantSub: "-beta\n+BETA\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := UnifiedLineDiff("a.md", tt.textA, "b.md", tt.textB)
			if tt.wantEmpty {
				if got != "" {
					t.Fatalf("expected empty diff, got %q", got)
				}
				return
			}
			if !strings.Contains(got, tt.wantSub) {
				t.Fatalf("diff %q does not contain %q", got, tt.wantSub)
			}
		})
	}
}
