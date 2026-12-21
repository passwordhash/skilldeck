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

	"github.com/BurntSushi/toml"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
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
			state := adapter.loadSettingsState("")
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

			adapters, err := LoadDirectoryAdapters(context.Background(), configDir, homeDir)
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

			record, err := manager.CreateBackup(context.Background(), CreateBackupParams{
				IssueKind:  models.IssueSplitBrainDrift,
				Summary:    "backup test",
				TargetPath: targetPath,
				Meta:       map[string]string{"source": "test"},
			})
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
	tests := []struct {
		name         string
		line         string
		wantSlug     string
		wantKind     models.EntityKind
		wantExplicit bool
	}{
		{
			name:         "top-level skill activation",
			line:         `{"skill":"go-standards","explicit":true,"cwd":"/tmp/app"}`,
			wantSlug:     "go-standards",
			wantKind:     models.EntityKindSkill,
			wantExplicit: true,
		},
		{
			name:         "skilldeck prompt custom entry with slug",
			line:         `{"type":"custom","customType":"skilldeck:prompt","data":{"slug":"plan-review","name":"plan-review","prompt":"plan-review","raw":"/plan-review foo","explicit":true}}`,
			wantSlug:     "plan-review",
			wantKind:     models.EntityKindPrompt,
			wantExplicit: true,
		},
		{
			name:         "skilldeck prompt custom entry with raw fallback",
			line:         `{"type":"custom","customType":"skilldeck:prompt","data":{"raw":"/ship-it --dry-run"}}`,
			wantSlug:     "ship-it",
			wantKind:     models.EntityKindPrompt,
			wantExplicit: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			sessionFile := filepath.Join(homeDir, ".pi", "agent", "sessions", "2026", "s1.jsonl")
			mustWriteFile(t, sessionFile, tt.line+"\n")

			adapter := NewPiAdapter(homeDir)
			activations, err := adapter.ScanSessionActivations(context.Background(), time.Now().Add(-time.Hour))
			if err != nil {
				t.Fatalf("ScanSessionActivations failed: %v", err)
			}
			if len(activations) != 1 {
				t.Fatalf("len(activations) = %d, want 1 (%#v)", len(activations), activations)
			}
			got := activations[0]
			if got.EntitySlug != tt.wantSlug || got.EntityKind != tt.wantKind || got.Explicit != tt.wantExplicit {
				t.Fatalf("got = %#v, want slug=%q kind=%q explicit=%v", got, tt.wantSlug, tt.wantKind, tt.wantExplicit)
			}
		})
	}
}

func TestAntigravitySkillsJSONPreservesSiblings(t *testing.T) {
	tests := []struct {
		name           string
		mode           models.VisibilityMode
		wantTargetOff  bool
		wantSiblingOff bool
	}{
		{
			name:           "auto on shared dir does not emit include_only or disable sibling",
			mode:           models.VisibilityModeAuto,
			wantTargetOff:  false,
			wantSiblingOff: false,
		},
		{
			name:           "off on shared dir only excludes target skill",
			mode:           models.VisibilityModeOff,
			wantTargetOff:  true,
			wantSiblingOff: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			homeDir := t.TempDir()
			skillsDir := filepath.Join(homeDir, ".agents", "skills")
			targetSkill := filepath.Join(skillsDir, "alpha-skill")
			siblingSkill := filepath.Join(skillsDir, "beta-skill")
			mustWriteFile(t, filepath.Join(targetSkill, "SKILL.md"), "---\nname: alpha-skill\n---\nAlpha\n")
			mustWriteFile(t, filepath.Join(siblingSkill, "SKILL.md"), "---\nname: beta-skill\n---\nBeta\n")

			globalJSONPath := filepath.Join(homeDir, ".gemini", "config", "skills.json")
			mustWriteJSON(t, globalJSONPath, map[string]any{
				"inherits": true,
				"entries": []map[string]any{
					{"path": "/custom/external/skills", "include_only": []string{"ext-skill"}},
				},
			})

			adapter := NewAntigravityAdapter(homeDir)
			err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
				Items: []SyncPolicyItem{
					{
						Entity: models.Entity{
							ID:            "alpha",
							Kind:          models.EntityKindSkill,
							CanonicalName: "alpha-skill",
							CanonicalPath: targetSkill,
						},
						Scope: models.PolicyScopeGlobal,
						Mode:  tt.mode,
					},
				},
			})
			if err != nil {
				t.Fatalf("SyncPolicies failed: %v", err)
			}

			updated, err := readJSONObject(globalJSONPath)
			if err != nil {
				t.Fatalf("readJSONObject failed: %v", err)
			}
			if updated["inherits"] != true {
				t.Fatalf("inherits was not preserved: %#v", updated)
			}
			config := loadAntigravitySkillsJSON(globalJSONPath)
			cleanShared := filepath.Clean(skillsDir)
			if len(config.includedByParent[cleanShared]) > 0 {
				t.Fatalf("shared dir must not have include_only, got %#v", config.includedByParent[cleanShared])
			}
			if config.excludedByParent[cleanShared]["alpha-skill"] != tt.wantTargetOff {
				t.Fatalf("alpha-skill excluded = %v, want %v", config.excludedByParent[cleanShared]["alpha-skill"], tt.wantTargetOff)
			}
			if config.excludedByParent[cleanShared]["beta-skill"] != tt.wantSiblingOff {
				t.Fatalf("beta-skill excluded = %v, want %v", config.excludedByParent[cleanShared]["beta-skill"], tt.wantSiblingOff)
			}
			if !config.includedByParent[filepath.Clean("/custom/external/skills")]["ext-skill"] {
				t.Fatalf("unrelated external entry was not preserved")
			}
		})
	}
}

func TestCodexAdapterPreservesUserTOMLAgentAndConfig(t *testing.T) {
	homeDir := t.TempDir()
	projectionRoot := filepath.Join(t.TempDir(), "projections")
	codexDir := filepath.Join(homeDir, ".codex")
	agentTOML := filepath.Join(codexDir, "agents", "native-agent.toml")
	originalBody := "name = \"native-agent\"\ndescription = \"user authored\"\n"
	mustWriteFile(t, agentTOML, originalBody)

	configPath := filepath.Join(codexDir, "config.toml")
	userConfig := "[[skills.config]]\npath = \"/user/manual/skill/SKILL.md\"\nenabled = false\n"
	mustWriteFile(t, configPath, userConfig)

	adapter := NewCodexAdapter(homeDir, NewDefaultConverter())
	agentEntity := models.Entity{
		ID:            "native-agent",
		Kind:          models.EntityKindAgent,
		CanonicalName: "native-agent",
		CanonicalPath: agentTOML,
	}
	err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items: []SyncPolicyItem{
			{Entity: agentEntity, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeOff},
		},
	})
	if err != nil {
		t.Fatalf("SyncPolicies off failed: %v", err)
	}
	if pathExists(agentTOML) {
		t.Fatalf("expected native-agent.toml to be moved out of active agents dir on off")
	}
	disabledBackup := filepath.Join(projectionRoot, "codex", "disabled-agents", "native-agent.toml")
	if !pathExists(disabledBackup) {
		t.Fatalf("expected native-agent.toml to be preserved in disabled-agents")
	}
	configBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile config.toml failed: %v", err)
	}
	if strings.Count(string(configBytes), "/user/manual/skill/SKILL.md") != 1 {
		t.Fatalf("user [[skills.config]] was duplicated:\n%s", string(configBytes))
	}

	err = adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items: []SyncPolicyItem{
			{Entity: agentEntity, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeAuto},
		},
	})
	if err != nil {
		t.Fatalf("SyncPolicies auto failed: %v", err)
	}
	restored, err := os.ReadFile(agentTOML)
	if err != nil || string(restored) != originalBody {
		t.Fatalf("restored native agent = %q, err = %v", string(restored), err)
	}
}

func TestConverterCodexTOMLRoundTrip(t *testing.T) {
	homeDir := t.TempDir()
	agentPath := filepath.Join(homeDir, "tricky.md")
	body := "Use path C:\\Users\\dev\\skills and regex \\d+ with triple quotes \"\"\"inside\"\"\" body."
	mustWriteFile(t, agentPath, "---\nname: tricky\ndescription: \"Handle \\\\ and quotes\"\n---\n"+body+"\n")

	converter := NewDefaultConverter()
	encoded, fileName, err := converter.Convert(context.Background(), models.Entity{
		Kind:          models.EntityKindAgent,
		CanonicalName: "tricky",
		CanonicalPath: agentPath,
	}, models.HarnessCodex)
	if err != nil {
		t.Fatalf("Convert failed: %v", err)
	}
	if fileName != "tricky.toml" {
		t.Fatalf("fileName = %q, want tricky.toml", fileName)
	}
	var decoded codexAgentTOML
	if _, err := toml.Decode(string(encoded), &decoded); err != nil {
		t.Fatalf("toml.Decode failed: %v\n%s", err, string(encoded))
	}
	if decoded.Name != "tricky" || decoded.DeveloperInstructions != body {
		t.Fatalf("decoded = %#v, want body %q", decoded, body)
	}
}

func TestPiAdapterTransitionsAndProjectScope(t *testing.T) {
	homeDir := t.TempDir()
	projectionRoot := filepath.Join(t.TempDir(), "projections")
	projectRoot := filepath.Join(t.TempDir(), "repo")
	mustMkdirAll(t, filepath.Join(homeDir, ".pi", "agent"))
	mustMkdirAll(t, projectRoot)
	runGit(t, projectRoot, "init")

	externalSkill := filepath.Join(homeDir, "external-skills", "ext-one")
	mustWriteFile(t, filepath.Join(externalSkill, "SKILL.md"), "---\nname: ext-one\n---\nExt\n")
	mustWriteJSON(t, filepath.Join(homeDir, ".pi", "agent", "skill-gate.json"), map[string]any{
		"disabled": []string{"ext-one"},
	})

	projectSkill := filepath.Join(projectRoot, ".agents", "skills", "proj-skill")
	mustWriteFile(t, filepath.Join(projectSkill, "SKILL.md"), "---\nname: proj-skill\n---\nProj\n")

	adapter := NewPiAdapter(homeDir)
	entity := models.Entity{
		ID:            "ext-1",
		Kind:          models.EntityKindSkill,
		CanonicalName: "ext-one",
		CanonicalPath: externalSkill,
	}
	if err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items:          []SyncPolicyItem{{Entity: entity, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeAuto}},
	}); err != nil {
		t.Fatalf("SyncPolicies auto failed: %v", err)
	}
	piMount := filepath.Join(homeDir, ".pi", "agent", "skills", "ext-one")
	if !pathExists(piMount) {
		t.Fatalf("expected symlink at %s after auto", piMount)
	}
	bridgePath := filepath.Join(homeDir, ".pi", "agent", "extensions", "skilldeck-bridge.ts")
	if !pathExists(bridgePath) {
		t.Fatalf("expected skilldeck-bridge.ts to be installed at %s", bridgePath)
	}
	state := adapter.loadSettingsState("")
	if state.skillGateDisable["ext-one"] {
		t.Fatalf("expected ext-one to be removed from skill-gate.json on auto")
	}

	if err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items: []SyncPolicyItem{
			{Entity: entity, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeManual},
			{
				Entity: models.Entity{
					ID:            "proj-1",
					Kind:          models.EntityKindSkill,
					CanonicalName: "proj-skill",
					CanonicalPath: projectSkill,
				},
				Scope:       models.PolicyScopeProject,
				ProjectRoot: projectRoot,
				Mode:        models.VisibilityModeOff,
			},
		},
	}); err != nil {
		t.Fatalf("SyncPolicies manual+project failed: %v", err)
	}
	// The pi symlink of an external skill survives auto->manual: it belongs to the user's
	// layout (or the auto projection), and the -canonicalDir exclusion written into
	// settings.json is what hides the skill. Removing it would drop the entity from the
	// catalog with no way back from the UI.
	if info, statErr := os.Lstat(piMount); statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected external skill symlink %s to be kept on auto->manual", piMount)
	}
	state = adapter.loadSettingsState("")
	if !state.excludedPaths[filepath.Clean(externalSkill)] {
		t.Fatalf("expected the external skill canonical dir to be excluded in settings.json on manual, got %v", state.excludedPaths)
	}
	projectSettingsPath := filepath.Join(projectRoot, ".pi", "settings.json")
	if !pathExists(projectSettingsPath) {
		t.Fatalf("expected project .pi/settings.json to exist")
	}
}

func TestProjectionCodexOpenAIYAMLMerge(t *testing.T) {
	sourceSkill := filepath.Join(t.TempDir(), "my-skill")
	mustWriteFile(t, filepath.Join(sourceSkill, "SKILL.md"), "---\nname: my-skill\n---\nHello\n")
	mustWriteFile(t, filepath.Join(sourceSkill, "agents", "openai.yaml"), "interface:\n  display_name: My Skill\n")
	mustWriteFile(t, filepath.Join(sourceSkill, "agents", "helper.txt"), "helper\n")

	projectionRoot := filepath.Join(t.TempDir(), "projections")
	manager := NewProjectionManager(projectionRoot)
	created, err := manager.EnsureCodexManualSkill(context.Background(), filepath.Join(projectionRoot, "codex", "skills"), models.Entity{
		CanonicalName: "my-skill",
		CanonicalPath: sourceSkill,
	})
	if err != nil {
		t.Fatalf("EnsureCodexManualSkill failed: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(created, "agents", "openai.yaml"))
	if err != nil {
		t.Fatalf("ReadFile openai.yaml failed: %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("yaml.Unmarshal failed: %v", err)
	}
	iface, ok := parsed["interface"].(map[string]any)
	if !ok || iface["display_name"] != "My Skill" {
		t.Fatalf("interface.display_name was not preserved: %#v", parsed)
	}
	if !pathExists(filepath.Join(created, "agents", "helper.txt")) {
		t.Fatalf("expected sibling agents/helper.txt to be symlinked")
	}
}

func TestRemoveProjectionPreservesExternalBrokenSymlink(t *testing.T) {
	baseDir := t.TempDir()
	projectionRoot := filepath.Join(baseDir, "projections")
	mustMkdirAll(t, projectionRoot)

	userLink := filepath.Join(baseDir, "user-skills", "broken-skill")
	mustMkdirAll(t, filepath.Dir(userLink))
	missingExternalTarget := filepath.Join(baseDir, "outside", "missing-target")
	if err := os.Symlink(missingExternalTarget, userLink); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	relativeLink := filepath.Join(baseDir, "user-skills", "broken-relative")
	if err := os.Symlink(filepath.Join("..", "outside", "missing-relative"), relativeLink); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	manager := NewProjectionManager(projectionRoot)
	if err := manager.RemoveProjection(context.Background(), userLink); err != nil {
		t.Fatalf("RemoveProjection(userLink) failed: %v", err)
	}
	if _, err := os.Lstat(userLink); err != nil {
		t.Fatalf("expected external broken symlink %s to be preserved, got %v", userLink, err)
	}

	if err := manager.RemoveProjection(context.Background(), relativeLink); err != nil {
		t.Fatalf("RemoveProjection(relativeLink) failed: %v", err)
	}
	if _, err := os.Lstat(relativeLink); err != nil {
		t.Fatalf("expected relative external broken symlink %s to be preserved, got %v", relativeLink, err)
	}
}

func TestPiAdapterProjectScopeIsolation(t *testing.T) {
	homeDir := t.TempDir()
	projectionRoot := filepath.Join(t.TempDir(), "projections")
	projectRoot := filepath.Join(t.TempDir(), "repo")
	mustMkdirAll(t, filepath.Join(homeDir, ".pi", "agent", "skills"))
	mustMkdirAll(t, projectRoot)
	runGit(t, projectRoot, "init")

	globalSharedSkill := filepath.Join(homeDir, ".agents", "skills", "shared-skill")
	mustWriteFile(t, filepath.Join(globalSharedSkill, "SKILL.md"), "---\nname: shared-skill\n---\nGlobal\n")
	globalPiLink := filepath.Join(homeDir, ".pi", "agent", "skills", "shared-skill")
	if err := os.Symlink(globalSharedSkill, globalPiLink); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	projectSkill := filepath.Join(projectRoot, ".agents", "skills", "shared-skill")
	mustWriteFile(t, filepath.Join(projectSkill, "SKILL.md"), "---\nname: shared-skill\n---\nProject\n")

	adapter := NewPiAdapter(homeDir)
	projectEntity := models.Entity{
		ID:            "proj-shared",
		Kind:          models.EntityKindSkill,
		CanonicalName: "shared-skill",
		CanonicalPath: projectSkill,
	}

	if err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items: []SyncPolicyItem{{
			Entity:      projectEntity,
			Scope:       models.PolicyScopeProject,
			ProjectRoot: projectRoot,
			Mode:        models.VisibilityModeOff,
		}},
	}); err != nil {
		t.Fatalf("SyncPolicies project off failed: %v", err)
	}
	if _, err := os.Lstat(globalPiLink); err != nil {
		t.Fatalf("expected global symlink %s to remain untouched on project off: %v", globalPiLink, err)
	}
	projectSettings, err := readJSONObject(filepath.Join(projectRoot, ".pi", "settings.json"))
	if err != nil {
		t.Fatalf("readJSONObject failed: %v", err)
	}
	skillsList := toStringSlice(projectSettings["skills"])
	if !containsString(skillsList, "-"+projectSkill) {
		t.Fatalf("expected project skill exclusion -%s, got %v", projectSkill, skillsList)
	}
	if containsString(skillsList, "-"+globalSharedSkill) {
		t.Fatalf("unexpected global skill exclusion -%s in project settings: %v", globalSharedSkill, skillsList)
	}

	if err := adapter.SyncPolicies(context.Background(), SyncPoliciesParams{
		ProjectionRoot: projectionRoot,
		Items: []SyncPolicyItem{{
			Entity:      projectEntity,
			Scope:       models.PolicyScopeProject,
			ProjectRoot: projectRoot,
			Mode:        models.VisibilityModeManual,
		}},
	}); err != nil {
		t.Fatalf("SyncPolicies project manual failed: %v", err)
	}
	if _, err := os.Lstat(globalPiLink); err != nil {
		t.Fatalf("expected global symlink %s to remain untouched on project manual: %v", globalPiLink, err)
	}
	projectSettings, err = readJSONObject(filepath.Join(projectRoot, ".pi", "settings.json"))
	if err != nil {
		t.Fatalf("readJSONObject failed: %v", err)
	}
	skillsList = toStringSlice(projectSettings["skills"])
	expectedProjection := filepath.Join(projectionRoot, "pi", "skills", "shared-skill")
	if !containsString(skillsList, "-"+projectSkill) || !containsString(skillsList, "+"+expectedProjection) {
		t.Fatalf("expected project manual entries in %v", skillsList)
	}
	if containsString(skillsList, "-"+globalSharedSkill) {
		t.Fatalf("unexpected global skill exclusion -%s in project manual settings: %v", globalSharedSkill, skillsList)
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
