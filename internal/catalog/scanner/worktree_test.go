package scanner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestWorktreeResolverResolveAndGroup(t *testing.T) {
	ctx := context.Background()
	tempRoot := t.TempDir()

	mainRepo := filepath.Join(tempRoot, "my-app")
	initGitRepo(t, mainRepo)

	worktreeA := filepath.Join(tempRoot, "my-app-wt")
	addGitWorktree(t, mainRepo, worktreeA, "feat/wt-a")

	techWorktree := filepath.Join(tempRoot, ".codex", "worktrees", "my-app-codex")
	addGitWorktree(t, mainRepo, techWorktree, "feat/codex-wt")

	resolver := NewWorktreeResolver()

	tests := []struct {
		name           string
		dir            string
		wantIsWorktree bool
	}{
		{
			name:           "primary checkout has .git directory",
			dir:            mainRepo,
			wantIsWorktree: false,
		},
		{
			name:           "standard worktree resolves to common dir",
			dir:            worktreeA,
			wantIsWorktree: true,
		},
		{
			name:           "technical codex worktree resolves to common dir",
			dir:            techWorktree,
			wantIsWorktree: true,
		},
	}

	var expectedCommon string
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := resolver.ResolveRepo(ctx, tt.dir)
			if err != nil {
				t.Fatalf("ResolveRepo(%q) error = %v", tt.dir, err)
			}
			if res.IsWorktree != tt.wantIsWorktree {
				t.Fatalf("IsWorktree = %v, want %v", res.IsWorktree, tt.wantIsWorktree)
			}
			if expectedCommon == "" {
				expectedCommon = res.GitCommonDir
			}
			if res.GitCommonDir != expectedCommon {
				t.Fatalf("GitCommonDir = %q, want %q", res.GitCommonDir, expectedCommon)
			}
		})
	}

	t.Run("groups worktrees and prefers primary checkout", func(t *testing.T) {
		groups, err := resolver.GroupWorktrees(ctx, []string{techWorktree, worktreeA, mainRepo})
		if err != nil {
			t.Fatalf("GroupWorktrees error = %v", err)
		}
		if len(groups) != 1 {
			t.Fatalf("len(groups) = %d, want 1", len(groups))
		}
		if groups[0].PrimaryRoot != mainRepo {
			t.Fatalf("PrimaryRoot = %q, want %q", groups[0].PrimaryRoot, mainRepo)
		}
		if len(groups[0].Worktrees) != 2 {
			t.Fatalf("len(Worktrees) = %d, want 2", len(groups[0].Worktrees))
		}
	})
}

func TestWorktreeResolverComputeWorktreeDeltas(t *testing.T) {
	ctx := context.Background()
	tempRoot := t.TempDir()

	mainRepo := filepath.Join(tempRoot, "service")
	initGitRepo(t, mainRepo)
	writeTestFile(t, filepath.Join(mainRepo, "AGENTS.md"), "# Primary Agents\nline one\n")
	writeTestFile(t, filepath.Join(mainRepo, ".agents", "skills", "same", "SKILL.md"), "---\nname: same\n---\nbody\n")

	worktree := filepath.Join(tempRoot, "service-wt")
	addGitWorktree(t, mainRepo, worktree, "feat/deltas")

	writeTestFile(t, filepath.Join(worktree, "AGENTS.md"), "# Primary Agents\nline two\n")
	writeTestFile(t, filepath.Join(worktree, ".agents", "skills", "same", "SKILL.md"), "---\nname: same\n---\nbody\n")
	writeTestFile(t, filepath.Join(worktree, ".agents", "skills", "added", "SKILL.md"), "---\nname: added\n---\nnew skill\n")
	writeTestFile(t, filepath.Join(worktree, ".codex", "sessions", "ignore.jsonl"), "{\"ignored\":true}\n")
	writeTestFile(t, filepath.Join(worktree, ".agents", "cache", "ignore.txt"), "cached\n")

	resolver := NewWorktreeResolver()
	group := WorktreeGroup{
		Name:        "service",
		PrimaryRoot: mainRepo,
		Worktrees:   []string{worktree},
	}

	deltas, err := resolver.ComputeWorktreeDeltas(ctx, group)
	if err != nil {
		t.Fatalf("ComputeWorktreeDeltas error = %v", err)
	}

	tests := []struct {
		name       string
		relPath    string
		wantStatus models.WorktreeDeltaStatus
		wantDiff   string
	}{
		{
			name:       "modified AGENTS.md produces unified diff",
			relPath:    "AGENTS.md",
			wantStatus: models.WorktreeDeltaModified,
			wantDiff:   "+line two",
		},
		{
			name:       "added skill produces added delta",
			relPath:    ".agents/skills/added/SKILL.md",
			wantStatus: models.WorktreeDeltaAdded,
			wantDiff:   "+new skill",
		},
	}

	if len(deltas) != len(tests) {
		t.Fatalf("len(deltas) = %d, want %d (deltas=%+v)", len(deltas), len(tests), deltas)
	}

	byPath := make(map[string]models.WorktreeDelta, len(deltas))
	for _, delta := range deltas {
		byPath[delta.RelativePath] = delta
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delta, exists := byPath[tt.relPath]
			if !exists {
				t.Fatalf("missing delta for %q", tt.relPath)
			}
			if delta.Status != tt.wantStatus {
				t.Fatalf("Status = %q, want %q", delta.Status, tt.wantStatus)
			}
			if !strings.Contains(delta.UnifiedDiff, tt.wantDiff) {
				t.Fatalf("UnifiedDiff = %q, want substring %q", delta.UnifiedDiff, tt.wantDiff)
			}
		})
	}
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test User")
	writeTestFile(t, filepath.Join(dir, "README.md"), "# test\n")
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "commit", "-m", "initial")
}

func addGitWorktree(t *testing.T, repoDir string, worktreeDir string, branch string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(worktreeDir), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", filepath.Dir(worktreeDir), err)
	}
	runGit(t, repoDir, "worktree", "add", "-b", branch, worktreeDir)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmdArgs := append([]string{"-C", dir}, args...)
	command := exec.Command("git", cmdArgs...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(output))
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}
