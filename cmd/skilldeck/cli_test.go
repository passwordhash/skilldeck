package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestCLISmokeCommands(t *testing.T) {
	homeDir := t.TempDir()
	skillDir := filepath.Join(homeDir, ".agents", "skills", "smoke-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	skillBody := "---\nname: smoke-skill\ndescription: Smoke test skill\n---\n# Smoke\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillBody), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	t.Setenv("SKILLDECK_HOME", homeDir)

	tests := []struct {
		name       string
		args       []string
		wantSubstr string
	}{
		{
			name:       "status",
			args:       []string{"status"},
			wantSubstr: "HARNESS",
		},
		{
			name:       "set policy",
			args:       []string{"set", "smoke-skill", "--harness", "pi", "--mode", "manual"},
			wantSubstr: "Updated 1 policy rule(s)",
		},
		{
			name:       "profile save",
			args:       []string{"profile", "save", "default-prof", "--description", "smoke"},
			wantSubstr: "Saved profile default-prof",
		},
		{
			name:       "profile list",
			args:       []string{"profile", "list"},
			wantSubstr: "default-prof",
		},
		{
			name:       "profile apply",
			args:       []string{"profile", "apply", "default-prof"},
			wantSubstr: "Applied profile default-prof",
		},
		{
			name:       "doctor",
			args:       []string{"doctor"},
			wantSubstr: "No doctor issues found.",
		},
		{
			name:       "backup list",
			args:       []string{"backup", "list"},
			wantSubstr: "ORIGINAL PATH",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			err := runCLI(context.Background(), testCase.args, &stdout, &stderr)
			if err != nil {
				t.Fatalf("runCLI(%v) failed: %v (stderr: %s)", testCase.args, err, stderr.String())
			}
			if !strings.Contains(stdout.String(), testCase.wantSubstr) {
				t.Fatalf("expected stdout to contain %q, got:\n%s", testCase.wantSubstr, stdout.String())
			}
		})
	}
}

func TestCLIBackupAndAnalyze(t *testing.T) {
	homeDir := t.TempDir()
	skillDir := filepath.Join(homeDir, ".agents", "skills", "analyze-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	skillBody := "---\nname: analyze-skill\ndescription: Skill for CLI analyze test\n---\n# Analyze\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillBody), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	t.Setenv("SKILLDECK_HOME", homeDir)

	var statusOut bytes.Buffer
	if err := runCLI(context.Background(), []string{"status"}, &statusOut, &bytes.Buffer{}); err != nil {
		t.Fatalf("initial status failed: %v", err)
	}

	t.Run("analyze fails when api key unconfigured", func(t *testing.T) {
		err := runCLI(context.Background(), []string{"analyze"}, &bytes.Buffer{}, &bytes.Buffer{})
		if !errors.Is(err, models.ErrJevNotConfigured) {
			t.Fatalf("expected ErrJevNotConfigured, got %v", err)
		}
	})

	t.Run("analyze succeeds with mock server", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"domain_tag\":\"go_backend\",\"manual_recommend_prob\":0.15,\"edges\":[]}"}}],"usage":{"prompt_tokens":42}}`))
		}))
		defer mockServer.Close()

		configPath := filepath.Join(homeDir, ".config", "skilldeck", "config.json")
		saveErr := jev.SaveConfig(context.Background(), configPath, models.JevConfig{
			Provider: models.JevProviderOpenRouter,
			APIKey:   "sk-mock-key-1234",
			BaseURL:  mockServer.URL,
			Model:    "mock-model",
		})
		if saveErr != nil {
			t.Fatalf("SaveConfig failed: %v", saveErr)
		}

		var stdout bytes.Buffer
		if err := runCLI(context.Background(), []string{"analyze"}, &stdout, &bytes.Buffer{}); err != nil {
			t.Fatalf("runCLI(analyze) failed: %v", err)
		}
		if !strings.Contains(stdout.String(), "Analyzed:") || strings.Contains(stdout.String(), "Analyzed: 0") {
			t.Fatalf("expected non-zero Analyzed count in stdout, got:\n%s", stdout.String())
		}
	})

	t.Run("backup list and restore", func(t *testing.T) {
		targetFile := filepath.Join(homeDir, "to-backup.md")
		if err := os.WriteFile(targetFile, []byte("original content"), 0o644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
		app, err := newAppRuntime(context.Background(), &bytes.Buffer{})
		if err != nil {
			t.Fatalf("newAppRuntime failed: %v", err)
		}
		backupManager := harnesses.NewBackupManager(app.paths.backupsDir)
		record, err := backupManager.CreateBackup(context.Background(), harnesses.CreateBackupParams{
			IssueKind:  models.IssueSplitBrainDrift,
			Summary:    "test backup",
			TargetPath: targetFile,
		})
		if err != nil {
			_ = app.Close()
			t.Fatalf("CreateBackup failed: %v", err)
		}
		if err := app.store.SaveBackup(context.Background(), record); err != nil {
			_ = app.Close()
			t.Fatalf("SaveBackup failed: %v", err)
		}
		_ = app.Close()

		if err := os.Remove(targetFile); err != nil {
			t.Fatalf("Remove failed: %v", err)
		}

		var listOut bytes.Buffer
		if err := runCLI(context.Background(), []string{"backup", "list"}, &listOut, &bytes.Buffer{}); err != nil {
			t.Fatalf("backup list failed: %v", err)
		}
		if !strings.Contains(listOut.String(), record.ID) {
			t.Fatalf("expected backup id %s in list output, got:\n%s", record.ID, listOut.String())
		}

		var restoreOut bytes.Buffer
		if err := runCLI(context.Background(), []string{"backup", "restore", record.ID}, &restoreOut, &bytes.Buffer{}); err != nil {
			t.Fatalf("backup restore failed: %v", err)
		}
		if !strings.Contains(restoreOut.String(), "Restored backup "+record.ID) {
			t.Fatalf("expected restore confirmation, got:\n%s", restoreOut.String())
		}
		restoredBytes, err := os.ReadFile(targetFile)
		if err != nil {
			t.Fatalf("ReadFile after restore failed: %v", err)
		}
		if string(restoredBytes) != "original content" {
			t.Fatalf("expected original content, got %q", string(restoredBytes))
		}
	})
}
