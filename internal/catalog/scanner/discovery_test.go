package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestScannerScanSymlinkCollapseSplitBrainAndAnomalies(t *testing.T) {
	ctx := context.Background()
	homeDir := t.TempDir()

	engSkillDir := filepath.Join(homeDir, "work", "engineering-standards", "agents", "skills", "go-standards")
	writeTestFile(t, filepath.Join(engSkillDir, "SKILL.md"), "---\nname: go-standards\ndescription: Go coding standards\n---\n# Rules\nAlways wrap errors.\n")

	sharedSkillsDir := filepath.Join(homeDir, ".agents", "skills")
	if err := os.MkdirAll(sharedSkillsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Symlink(engSkillDir, filepath.Join(sharedSkillsDir, "go-standards")); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	dotfilesSkillDir := filepath.Join(homeDir, "dotfiles", "codex", "skills", "drift-skill")
	writeTestFile(t, filepath.Join(dotfilesSkillDir, "SKILL.md"), "---\nname: drift-skill\ndescription: Canonical version\n---\n# Canonical\n")
	writeTestFile(t, filepath.Join(sharedSkillsDir, "drift-skill", "SKILL.md"), "---\nname: drift-skill\ndescription: Drifted copy\n---\n# Drifted\n")

	if err := os.Symlink(filepath.Join(homeDir, "does-not-exist"), filepath.Join(sharedSkillsDir, "broken-link")); err != nil {
		t.Fatalf("Symlink broken: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(sharedSkillsDir, "empty-skill-dir"), 0o755); err != nil {
		t.Fatalf("MkdirAll empty: %v", err)
	}
	writeTestFile(t, filepath.Join(sharedSkillsDir, "synced", "nested-one", "SKILL.md"), "---\nname: nested-one\n---\nbody\n")
	writeTestFile(t, filepath.Join(sharedSkillsDir, "mismatch-dir", "SKILL.md"), "---\nname: different-name\n---\nbody\n")
	if err := os.Symlink(filepath.Join(sharedSkillsDir, "drift-skill"), filepath.Join(sharedSkillsDir, "drift-skill-alias")); err != nil {
		t.Fatalf("Symlink alias: %v", err)
	}

	projectDir := filepath.Join(homeDir, "work", "demo-project")
	initGitRepo(t, projectDir)
	writeTestFile(t, filepath.Join(projectDir, "AGENTS.md"), "# Demo Project Agents\n")

	scannerInstance := NewScanner(nil, ScanOptions{
		HomeDir:   homeDir,
		WorkRoots: []string{filepath.Join(homeDir, "work")},
	})

	result, err := scannerInstance.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan error = %v", err)
	}

	entityByName := make(map[string]models.Entity, len(result.Entities))
	for _, entity := range result.Entities {
		entityByName[entity.CanonicalName] = entity
	}

	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{
			name: "symlink mounts collapse into one entity",
			check: func(t *testing.T) {
				entity, ok := entityByName["go-standards"]
				if !ok {
					t.Fatalf("missing go-standards entity")
				}
				if len(entity.Mounts) < 2 {
					t.Fatalf("expected >=2 collapsed mounts, got %d", len(entity.Mounts))
				}
				if entity.HasDrift {
					t.Fatalf("expected HasDrift=false for symlinked skill")
				}
			},
		},
		{
			name: "split-brain global skill merges mounts and sets HasDrift",
			check: func(t *testing.T) {
				entity, ok := entityByName["drift-skill"]
				if !ok {
					t.Fatalf("missing drift-skill entity")
				}
				if !entity.HasDrift {
					t.Fatalf("expected HasDrift=true for drifted split-brain skill")
				}
				if len(entity.Mounts) < 2 {
					t.Fatalf("expected >=2 merged mounts, got %d", len(entity.Mounts))
				}
			},
		},
		{
			name: "anomalies capture broken symlink, missing SKILL.md and nested pack",
			check: func(t *testing.T) {
				foundKinds := make(map[models.IssueKind]bool)
				for _, issue := range result.Anomalies {
					foundKinds[issue.Kind] = true
				}
				required := []models.IssueKind{
					models.IssueBrokenSymlink,
					models.IssueMissingSkillMD,
					models.IssueNestedSkillPack,
				}
				for _, kind := range required {
					if !foundKinds[kind] {
						t.Fatalf("missing expected anomaly kind %q (got %+v)", kind, result.Anomalies)
					}
				}
			},
		},
		{
			name: "frontmatter name mismatch is not a scanner anomaly",
			check: func(t *testing.T) {
				entity, ok := entityByName["mismatch-dir"]
				if !ok {
					t.Fatalf("missing mismatch-dir entity")
				}
				if entity.Frontmatter.Name != "different-name" {
					t.Fatalf("expected parsed frontmatter name, got %q", entity.Frontmatter.Name)
				}
				for _, issue := range result.Anomalies {
					if issue.Kind == models.IssueNameMismatch {
						t.Fatalf("doctor derives name_mismatch from the entity; scanner must not duplicate it, got %+v", issue)
					}
				}
			},
		},
		{
			name: "aliased skill symlinks with different names get distinct entity IDs",
			check: func(t *testing.T) {
				primary, okPrimary := entityByName["drift-skill"]
				alias, okAlias := entityByName["drift-skill-alias"]
				if !okPrimary || !okAlias {
					t.Fatalf("expected both drift-skill and drift-skill-alias entities")
				}
				if primary.ID == alias.ID {
					t.Fatalf("expected distinct entity IDs for aliased skills, both got %q", primary.ID)
				}
			},
		},
		{
			name: "discovers git project and AGENTS.md context doc",
			check: func(t *testing.T) {
				if len(result.Projects) == 0 {
					t.Fatalf("expected at least 1 discovered project")
				}
				if _, ok := entityByName["AGENTS.md"]; !ok {
					t.Fatalf("expected AGENTS.md entity in project")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.check)
	}
}
