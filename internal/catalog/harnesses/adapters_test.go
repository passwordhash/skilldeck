package harnesses

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestPiAdapterSyncPolicies(t *testing.T) {
	tests := []struct {
		name               string
		mode               models.VisibilityMode
		wantExcluded       bool
		wantProjection     bool
		wantAgentDisabled  bool
		wantPreservedTheme string
	}{
		{
			name:               "manual creates projection and preserves user settings",
			mode:               models.VisibilityModeManual,
			wantExcluded:       true,
			wantProjection:     true,
			wantAgentDisabled:  false,
			wantPreservedTheme: "solarized-dark",
		},
		{
			name:               "off excludes skill and disables agent override",
			mode:               models.VisibilityModeOff,
			wantExcluded:       true,
			wantProjection:     false,
			wantAgentDisabled:  true,
			wantPreservedTheme: "solarized-dark",
		},
		{
			name:               "auto removes exclusions and links external skill",
			mode:               models.VisibilityModeAuto,
			wantExcluded:       false,
			wantProjection:     false,
			wantAgentDisabled:  false,
			wantPreservedTheme: "solarized-dark",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			projectionRoot := filepath.Join(t.TempDir(), "projections")
			piDir := filepath.Join(homeDir, ".pi", "agent")
			mustMkdirAll(t, piDir)
			initialSettings := map[string]any{
				"theme":         tt.wantPreservedTheme,
				"enabledModels": []string{"claude-sonnet"},
				"packages":      []string{"@example/pkg"},
				"extensions":    []string{"skilldeck-bridge.ts"},
			}
			mustWriteJSON(t, filepath.Join(piDir, "settings.json"), initialSettings)

			skillDir := filepath.Join(homeDir, ".agents", "skills", "deploy-check")
			mustWriteFile(t, filepath.Join(skillDir, "SKILL.md"), "---\nname: deploy-check\ndescription: check deploy\n---\nRun checks\n")
			mustWriteFile(t, filepath.Join(skillDir, "references", "guide.md"), "guide\n")

			agentPath := filepath.Join(homeDir, "custom-agents", "reviewer.md")
			mustWriteFile(t, agentPath, "---\nname: reviewer\ndescription: review code\n---\nReview carefully\n")

			adapter := NewPiAdapter(homeDir)
			err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
				ProjectionRoot: projectionRoot,
				Items: []SyncPolicyItem{
					{
						Entity: models.Entity{
							ID:            "skill-1",
							Kind:          models.EntityKindSkill,
							CanonicalName: "deploy-check",
							CanonicalPath: skillDir,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.mode,
					},
					{
						Entity: models.Entity{
							ID:            "agent-1",
							Kind:          models.EntityKindAgent,
							CanonicalName: "reviewer",
							CanonicalPath: agentPath,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.mode,
					},
				},
			})
			if err != nil {
				t.Fatalf("SyncPolicies failed: %v", err)
			}

			settings, err := readJSONObject(filepath.Join(piDir, "settings.json"))
			if err != nil {
				t.Fatalf("readJSONObject failed: %v", err)
			}
			if settings["theme"] != tt.wantPreservedTheme {
				t.Fatalf("theme = %v, want %q", settings["theme"], tt.wantPreservedTheme)
			}
			skills := toStringSlice(settings["skills"])
			hasExclude := containsString(skills, "-"+skillDir)
			if hasExclude != tt.wantExcluded {
				t.Fatalf("hasExclude = %v, want %v (skills=%v)", hasExclude, tt.wantExcluded, skills)
			}
			projectedSkill := filepath.Join(projectionRoot, "pi", "skills", "deploy-check", "SKILL.md")
			if pathExists(projectedSkill) != tt.wantProjection {
				t.Fatalf("projection exists = %v, want %v", pathExists(projectedSkill), tt.wantProjection)
			}
			if tt.wantProjection && !hasFrontmatterBool(projectedSkill, "disable-model-invocation") {
				t.Fatalf("projected SKILL.md missing disable-model-invocation: true")
			}
			if hasFrontmatterBool(filepath.Join(skillDir, "SKILL.md"), "disable-model-invocation") {
				t.Fatalf("source SKILL.md was mutated")
			}
			state := adapter.loadSettingsState()
			if state.disabledAgents["reviewer"] != tt.wantAgentDisabled {
				t.Fatalf("agent disabled = %v, want %v", state.disabledAgents["reviewer"], tt.wantAgentDisabled)
			}
		})
	}
}

func TestCodexAdapterSyncPolicies(t *testing.T) {
	tests := []struct {
		name           string
		skillMode      models.VisibilityMode
		wantDisabled   bool
		wantOpenAIYAML bool
		wantAgentTOML  bool
	}{
		{
			name:           "manual generates openai yaml and suppresses shared mount",
			skillMode:      models.VisibilityModeManual,
			wantDisabled:   true,
			wantOpenAIYAML: true,
			wantAgentTOML:  true,
		},
		{
			name:           "off disables skill in managed block and removes projection",
			skillMode:      models.VisibilityModeOff,
			wantDisabled:   true,
			wantOpenAIYAML: false,
			wantAgentTOML:  true,
		},
		{
			name:           "auto clears disabled entry and converts markdown agent",
			skillMode:      models.VisibilityModeAuto,
			wantDisabled:   false,
			wantOpenAIYAML: false,
			wantAgentTOML:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			projectionRoot := filepath.Join(t.TempDir(), "projections")
			codexDir := filepath.Join(homeDir, ".codex")
			mustMkdirAll(t, codexDir)
			userConfig := "# User custom comment\nmodel = \"gpt-5\"\n\n[features]\nfast = true\n"
			configPath := filepath.Join(codexDir, "config.toml")
			mustWriteFile(t, configPath, userConfig)

			sharedSkillDir := filepath.Join(homeDir, ".agents", "skills", "sql-audit")
			mustWriteFile(t, filepath.Join(sharedSkillDir, "SKILL.md"), "---\nname: sql-audit\n---\nAudit SQL\n")

			agentPath := filepath.Join(homeDir, "agents", "auditor.md")
			mustWriteFile(t, agentPath, "---\nname: auditor\ndescription: SQL auditor\nskills:\n  - sql-audit\n---\nInspect queries thoroughly.\n")

			adapter := NewCodexAdapter(homeDir, NewDefaultConverter())
			err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
				ProjectionRoot: projectionRoot,
				Items: []SyncPolicyItem{
					{
						Entity: models.Entity{
							ID:            "skill-sql",
							Kind:          models.EntityKindSkill,
							CanonicalName: "sql-audit",
							CanonicalPath: sharedSkillDir,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.skillMode,
					},
					{
						Entity: models.Entity{
							ID:            "agent-auditor",
							Kind:          models.EntityKindAgent,
							CanonicalName: "auditor",
							CanonicalPath: agentPath,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  models.VisibilityModeAuto,
					},
				},
			})
			if err != nil {
				t.Fatalf("SyncPolicies failed: %v", err)
			}

			updatedConfigBytes, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("ReadFile config.toml failed: %v", err)
			}
			updatedConfig := string(updatedConfigBytes)
			if !strings.Contains(updatedConfig, "# User custom comment\nmodel = \"gpt-5\"\n\n[features]\nfast = true") {
				t.Fatalf("user config.toml content was not preserved:\n%s", updatedConfig)
			}
			if !strings.Contains(updatedConfig, codexManagedBegin) || !strings.Contains(updatedConfig, codexManagedEnd) {
				t.Fatalf("managed block markers missing:\n%s", updatedConfig)
			}
			disabled := adapter.loadDisabledSkillPaths()
			sharedSkillFile := filepath.Clean(filepath.Join(sharedSkillDir, "SKILL.md"))
			if disabled[sharedSkillFile] != tt.wantDisabled {
				t.Fatalf("disabled[%q] = %v, want %v", sharedSkillFile, disabled[sharedSkillFile], tt.wantDisabled)
			}
			openAIYAMLPath := filepath.Join(codexDir, "skills", "sql-audit", "agents", "openai.yaml")
			if pathExists(openAIYAMLPath) != tt.wantOpenAIYAML {
				t.Fatalf("openai.yaml exists = %v, want %v", pathExists(openAIYAMLPath), tt.wantOpenAIYAML)
			}
			agentTOMLPath := filepath.Join(codexDir, "agents", "auditor.toml")
			if pathExists(agentTOMLPath) != tt.wantAgentTOML {
				t.Fatalf("auditor.toml exists = %v, want %v", pathExists(agentTOMLPath), tt.wantAgentTOML)
			}
			if tt.wantAgentTOML {
				tomlContent, readErr := os.ReadFile(agentTOMLPath)
				if readErr != nil {
					t.Fatalf("ReadFile auditor.toml failed: %v", readErr)
				}
				if !strings.Contains(string(tomlContent), "Bound skills: sql-audit") {
					t.Fatalf("converted TOML missing bound skills prelude:\n%s", string(tomlContent))
				}
			}
		})
	}
}

func TestAntigravityAdapterSyncPoliciesAndGitClean(t *testing.T) {
	tests := []struct {
		name            string
		globalSkillMode models.VisibilityMode
		projectSkillOff bool
	}{
		{
			name:            "global include_only and project exclude keeps git status clean",
			globalSkillMode: models.VisibilityModeAuto,
			projectSkillOff: true,
		},
		{
			name:            "global exclude and project auto keeps git status clean",
			globalSkillMode: models.VisibilityModeOff,
			projectSkillOff: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			projectRoot := filepath.Join(t.TempDir(), "repo")
			mustMkdirAll(t, projectRoot)
			runGit(t, projectRoot, "init")

			sharedSkill := filepath.Join(homeDir, ".agents", "skills", "go-standards")
			mustWriteFile(t, filepath.Join(sharedSkill, "SKILL.md"), "---\nname: go-standards\n---\nRules\n")

			projectSkill := filepath.Join(projectRoot, ".agents", "skills", "local-only")
			mustWriteFile(t, filepath.Join(projectSkill, "SKILL.md"), "---\nname: local-only\n---\nLocal\n")
			runGit(t, projectRoot, "add", ".agents/skills/local-only/SKILL.md")
			runGit(t, projectRoot, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init")

			projectMode := models.VisibilityModeAuto
			if tt.projectSkillOff {
				projectMode = models.VisibilityModeOff
			}
			adapter := NewAntigravityAdapter(homeDir)
			err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
				ProjectRoot: projectRoot,
				Items: []SyncPolicyItem{
					{
						Entity: models.Entity{
							ID:            "global-skill",
							Kind:          models.EntityKindSkill,
							CanonicalName: "go-standards",
							CanonicalPath: sharedSkill,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.globalSkillMode,
					},
					{
						Entity: models.Entity{
							ID:            "project-skill",
							Kind:          models.EntityKindSkill,
							CanonicalName: "local-only",
							CanonicalPath: projectSkill,
						},
						Scope:       models.PolicyScopeProject,
						ProjectRoot: projectRoot,
						Mode:        projectMode,
					},
				},
			})
			if err != nil {
				t.Fatalf("SyncPolicies failed: %v", err)
			}

			globalJSONPath := filepath.Join(homeDir, ".gemini", "config", "skills.json")
			globalObj, err := readJSONObject(globalJSONPath)
			if err != nil {
				t.Fatalf("readJSONObject global skills.json failed: %v", err)
			}
			entries, ok := globalObj["entries"].([]any)
			if !ok || len(entries) != 1 {
				t.Fatalf("expected 1 entry in global skills.json, got %#v", globalObj["entries"])
			}

			projectJSONPath := filepath.Join(projectRoot, ".agents", "skills.json")
			if !pathExists(projectJSONPath) {
				t.Fatalf("expected project .agents/skills.json to exist")
			}

			statusOut := runGit(t, projectRoot, "status", "--porcelain")
			if strings.TrimSpace(statusOut) != "" {
				t.Fatalf("expected clean git status, got:\n%s", statusOut)
			}
		})
	}
}

func TestDirectoryAdapterLoadAndSync(t *testing.T) {
	tests := []struct {
		name           string
		mode           models.VisibilityMode
		wantSymlink    bool
		wantManualFlag bool
		wantExists     bool
	}{
		{
			name:           "auto creates symlink",
			mode:           models.VisibilityModeAuto,
			wantSymlink:    true,
			wantManualFlag: false,
			wantExists:     true,
		},
		{
			name:           "manual creates projection with frontmatter flag",
			mode:           models.VisibilityModeManual,
			wantSymlink:    false,
			wantManualFlag: true,
			wantExists:     true,
		},
		{
			name:           "off removes projection",
			mode:           models.VisibilityModeOff,
			wantSymlink:    false,
			wantManualFlag: false,
			wantExists:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			configDir := filepath.Join(homeDir, ".config", "skilldeck", "harnesses")
			mustWriteFile(t, filepath.Join(configDir, "custom.yaml"), strings.Join([]string{
				"id: custom-cli",
				"display_name: Custom CLI",
				"global_skills_dir: ~/.custom/skills",
				"manual_frontmatter_flag: disable-model-invocation",
			}, "\n")+"\n")

			adapters, err := LoadDirectoryAdapters(configDir, homeDir)
			if err != nil {
				t.Fatalf("LoadDirectoryAdapters failed: %v", err)
			}
			if len(adapters) != 1 {
				t.Fatalf("len(adapters) = %d, want 1", len(adapters))
			}

			skillDir := filepath.Join(homeDir, "src", "hello-skill")
			mustWriteFile(t, filepath.Join(skillDir, "SKILL.md"), "---\nname: hello-skill\n---\nHello\n")

			err = adapters[0].SyncPolicies(context.Background(), SyncPoliciesParams{
				ProjectionRoot: filepath.Join(t.TempDir(), "projections"),
				Items: []SyncPolicyItem{
					{
						Entity: models.Entity{
							ID:            "s1",
							Kind:          models.EntityKindSkill,
							CanonicalName: "hello-skill",
							CanonicalPath: skillDir,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.mode,
					},
				},
			})
			if err != nil {
				t.Fatalf("SyncPolicies failed: %v", err)
			}

			targetPath := filepath.Join(homeDir, ".custom", "skills", "hello-skill")
			info, statErr := os.Lstat(targetPath)
			if tt.wantExists && statErr != nil {
				t.Fatalf("expected %s to exist: %v", targetPath, statErr)
			}
			if !tt.wantExists && statErr == nil {
				t.Fatalf("expected %s to be removed", targetPath)
			}
			if tt.wantExists {
				isSymlink := info.Mode()&os.ModeSymlink != 0
				if isSymlink != tt.wantSymlink {
					t.Fatalf("isSymlink = %v, want %v", isSymlink, tt.wantSymlink)
				}
				if tt.wantManualFlag && !hasFrontmatterBool(filepath.Join(targetPath, "SKILL.md"), "disable-model-invocation") {
					t.Fatalf("expected manual frontmatter flag in projected SKILL.md")
				}
			}
		})
	}
}

func TestBackupManagerCreateAndRestore(t *testing.T) {
	tests := []struct {
		name      string
		entryKind string
	}{
		{name: "file snapshot and restore", entryKind: "file"},
		{name: "directory snapshot and restore", entryKind: "directory"},
		{name: "symlink snapshot and restore", entryKind: "symlink"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			backupsRoot := filepath.Join(t.TempDir(), "backups")
			manager := NewBackupManager(backupsRoot)
			targetPath := filepath.Join(workspace, "target")

			switch tt.entryKind {
			case "file":
				mustWriteFile(t, targetPath, "original-content")
			case "directory":
				mustWriteFile(t, filepath.Join(targetPath, "nested", "data.txt"), "nested-content")
			case "symlink":
				realTarget := filepath.Join(workspace, "real-file")
				mustWriteFile(t, realTarget, "real-data")
				if err := os.Symlink(realTarget, targetPath); err != nil {
					t.Fatalf("os.Symlink failed: %v", err)
				}
			}

			record, err := manager.CreateBackup(context.Background(), models.IssueSplitBrainDrift, "backup test", targetPath, map[string]string{"source": "test"})
			if err != nil {
				t.Fatalf("CreateBackup failed: %v", err)
			}

			if err := os.RemoveAll(targetPath); err != nil {
				t.Fatalf("RemoveAll failed: %v", err)
			}
			if err := manager.RestoreBackup(context.Background(), record); err != nil {
				t.Fatalf("RestoreBackup failed: %v", err)
			}

			switch tt.entryKind {
			case "file":
				content, readErr := os.ReadFile(targetPath)
				if readErr != nil || string(content) != "original-content" {
					t.Fatalf("restored file = %q, err = %v", string(content), readErr)
				}
			case "directory":
				content, readErr := os.ReadFile(filepath.Join(targetPath, "nested", "data.txt"))
				if readErr != nil || string(content) != "nested-content" {
					t.Fatalf("restored dir file = %q, err = %v", string(content), readErr)
				}
			case "symlink":
				linkTarget, readErr := os.Readlink(targetPath)
				if readErr != nil || linkTarget != filepath.Join(workspace, "real-file") {
					t.Fatalf("restored symlink = %q, err = %v", linkTarget, readErr)
				}
			}
		})
	}
}

func TestScanSessionActivations(t *testing.T) {
	homeDir := t.TempDir()
	sessionFile := filepath.Join(homeDir, ".pi", "agent", "sessions", "2026", "s1.jsonl")
	mustWriteFile(t, sessionFile, "{\"skill\":\"go-standards\",\"explicit\":true,\"cwd\":\"/tmp/app\"}\n")

	adapter := NewPiAdapter(homeDir)
	activations, err := adapter.ScanSessionActivations(context.Background(), time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("ScanSessionActivations failed: %v", err)
	}
	if len(activations) != 1 || activations[0].EntitySlug != "go-standards" || !activations[0].Explicit {
		t.Fatalf("unexpected activations: %#v", activations)
	}
}

func mustMkdirAll(t *testing.T, dirPath string) {
	t.Helper()
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) failed: %v", dirPath, err)
	}
}

func mustWriteFile(t *testing.T, filePath, content string) {
	t.Helper()
	mustMkdirAll(t, filepath.Dir(filePath))
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) failed: %v", filePath, err)
	}
}

func mustWriteJSON(t *testing.T, filePath string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("MarshalIndent failed: %v", err)
	}
	mustWriteFile(t, filePath, string(raw)+"\n")
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(output))
	}
	return string(output)
}
