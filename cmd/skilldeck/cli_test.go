package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			err := runCLI(context.Background(), tc.args, &stdout, &stderr)
			if err != nil {
				t.Fatalf("runCLI(%v) failed: %v (stderr: %s)", tc.args, err, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.wantSubstr) {
				t.Fatalf("expected stdout to contain %q, got:\n%s", tc.wantSubstr, stdout.String())
			}
		})
	}
}
