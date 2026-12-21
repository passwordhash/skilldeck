package usecase

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

func TestCatalogUseCaseLifecycle(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, catalogUseCase *CatalogUseCase, homeDir string)
	}{
		{
			name: "scan and snapshot with entity content",
			run: func(t *testing.T, catalogUseCase *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := catalogUseCase.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				if len(snapshot.Entities) == 0 {
					t.Fatalf("expected scanned entities, got 0")
				}
				detail, err := catalogUseCase.GetEntityContent(ctx, snapshot.Entities[0].ID)
				if err != nil {
					t.Fatalf("GetEntityContent failed: %v", err)
				}
				if detail.RawContent == "" {
					t.Fatalf("expected non-empty raw content")
				}
			},
		},
		{
			name: "policy set, bulk set, profile create and apply",
			run: func(t *testing.T, catalogUseCase *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := catalogUseCase.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				entityID := snapshot.Entities[0].ID

				out, err := catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
					EntityID:  entityID,
					HarnessID: models.HarnessPi,
					Scope:     models.PolicyScopeGlobal,
					Mode:      models.VisibilityModeManual,
				})
				if err != nil {
					t.Fatalf("SetPolicy failed: %v", err)
				}
				if out.Rule.DesiredMode != models.VisibilityModeManual {
					t.Fatalf("expected manual mode, got %s", out.Rule.DesiredMode)
				}

				profile, err := catalogUseCase.CreateProfile(ctx, models.CreateProfileIn{
					Name:        "focus",
					Description: "focused profile",
				})
				if err != nil {
					t.Fatalf("CreateProfile failed: %v", err)
				}
				if len(profile.Entries) != 1 {
					t.Fatalf("expected 1 profile entry, got %d", len(profile.Entries))
				}

				bulkOut, err := catalogUseCase.SetPoliciesBulk(ctx, models.BulkPolicyIn{
					Items: []models.SetPolicyIn{
						{
							EntityID:  entityID,
							HarnessID: models.HarnessPi,
							Scope:     models.PolicyScopeGlobal,
							Mode:      models.VisibilityModeOff,
						},
					},
				})
				if err != nil {
					t.Fatalf("SetPoliciesBulk failed: %v", err)
				}
				if bulkOut.UpdatedCount != 1 {
					t.Fatalf("expected 1 updated rule, got %d", bulkOut.UpdatedCount)
				}

				applied, err := catalogUseCase.ApplyProfile(ctx, profile.ID)
				if err != nil {
					t.Fatalf("ApplyProfile failed: %v", err)
				}
				if len(applied.Entities) == 0 {
					t.Fatalf("expected entities after ApplyProfile")
				}

				if err := catalogUseCase.DeleteProfile(ctx, profile.ID); err != nil {
					t.Fatalf("DeleteProfile failed: %v", err)
				}
			},
		},
		{
			name: "context preview, edge override, and jev settings",
			run: func(t *testing.T, catalogUseCase *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := catalogUseCase.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				preview, err := catalogUseCase.GetContextPreview(ctx, models.HarnessPi, "")
				if err != nil {
					t.Fatalf("GetContextPreview failed: %v", err)
				}
				if preview.HarnessID != models.HarnessPi {
					t.Fatalf("expected pi harness, got %s", preview.HarnessID)
				}

				override, err := catalogUseCase.SaveEdgeOverride(ctx, models.EdgeOverride{
					FromEntityID: snapshot.Entities[0].ID,
					TargetSlug:   "other-skill",
					EdgeKind:     models.EdgeKindConditionalInvoke,
					Verdict:      models.EdgeVerdictConfirmed,
				})
				if err != nil {
					t.Fatalf("SaveEdgeOverride failed: %v", err)
				}
				if override.Verdict != models.EdgeVerdictConfirmed {
					t.Fatalf("expected confirmed verdict, got %s", override.Verdict)
				}

				status, err := catalogUseCase.UpdateJevSettings(ctx, models.JevConfig{
					Provider: models.JevProviderOpenRouter,
					APIKey:   "sk-test-1234567890",
				})
				if err != nil {
					t.Fatalf("UpdateJevSettings failed: %v", err)
				}
				if !status.Configured {
					t.Fatalf("expected configured jev status")
				}

				summary, err := catalogUseCase.AnalyzeJev(ctx)
				if err != nil {
					t.Fatalf("AnalyzeJev failed: %v", err)
				}
				if summary.AnalyzedEntities == 0 {
					t.Fatalf("expected analyzed entities > 0")
				}
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			catalogUseCase, homeDir, cleanup := newTestUseCase(t)
			defer cleanup()
			testCase.run(t, catalogUseCase, homeDir)
		})
	}
}

func TestFixDoctorSplitBrainAndRestore(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "relink split-brain skill directory and restore backup"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			catalogUseCase, homeDir, cleanup := newTestUseCase(t)
			defer cleanup()

			canonicalSkillDir := filepath.Join(homeDir, ".agents", "skills", "demo-skill")
			canonicalSkillFile := filepath.Join(canonicalSkillDir, "SKILL.md")
			piSkillDir := filepath.Join(homeDir, ".pi", "agent", "skills", "demo-skill")
			if err := os.MkdirAll(piSkillDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			driftedSkillFile := filepath.Join(piSkillDir, "SKILL.md")
			driftedContent := "---\nname: demo-skill\ndescription: Drifted copy\n---\n# Drifted\n"
			if err := os.WriteFile(driftedSkillFile, []byte(driftedContent), 0o644); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}

			ctx := context.Background()
			entity := models.Entity{
				ID:            "skill:demo-skill",
				Kind:          models.EntityKindSkill,
				CanonicalName: "demo-skill",
				CanonicalPath: canonicalSkillFile,
				ContentSHA256: "sha-canonical",
				HasDrift:      true,
			}
			mounts := []models.MountInstance{
				{
					ID:            "m-canonical",
					EntityID:      entity.ID,
					CanonicalName: "demo-skill",
					EntityKind:    models.EntityKindSkill,
					HarnessID:     models.HarnessCodex,
					Scope:         models.PolicyScopeGlobal,
					MountPath:     canonicalSkillDir,
					RealPath:      canonicalSkillDir,
					MountSHA256:   "sha-canonical",
				},
				{
					ID:            "m-drifted",
					EntityID:      entity.ID,
					CanonicalName: "demo-skill",
					EntityKind:    models.EntityKindSkill,
					HarnessID:     models.HarnessPi,
					Scope:         models.PolicyScopeGlobal,
					MountPath:     piSkillDir,
					RealPath:      piSkillDir,
					MountSHA256:   "sha-drifted",
				},
			}
			if err := catalogUseCase.dependencies.Store.ReplaceCatalogSnapshot(ctx, sqlite.ReplaceCatalogParams{
				Entities: []models.Entity{entity},
				Mounts:   mounts,
			}); err != nil {
				t.Fatalf("ReplaceCatalogSnapshot failed: %v", err)
			}
			catalogUseCase.dependencies.Scanner = nil

			snapshot, err := catalogUseCase.GetSnapshot(ctx, "")
			if err != nil {
				t.Fatalf("GetSnapshot failed: %v", err)
			}

			var splitBrainIssue models.DoctorIssue
			for _, issue := range snapshot.DoctorSummary.Issues {
				if issue.Kind == models.IssueSplitBrainDrift {
					splitBrainIssue = issue
					break
				}
			}
			if splitBrainIssue.ID == "" {
				t.Fatalf("expected split_brain_drift issue, got %+v", snapshot.DoctorSummary.Issues)
			}
			if splitBrainIssue.TargetPath == "" {
				t.Fatalf("expected non-empty TargetPath on split_brain_drift issue")
			}

			if _, err := catalogUseCase.FixDoctorIssue(ctx, models.DoctorFixIn{
				IssueID: splitBrainIssue.ID,
				Action:  models.FixActionRelinkToCanonical,
			}); err != nil {
				t.Fatalf("FixDoctorIssue failed: %v", err)
			}

			targetSkillDir := filepath.Dir(splitBrainIssue.TargetPath)
			linkInfo, err := os.Lstat(targetSkillDir)
			if err != nil {
				t.Fatalf("Lstat failed: %v", err)
			}
			if linkInfo.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("expected %s to be a symlink after relink_to_canonical", targetSkillDir)
			}

			backups, err := catalogUseCase.ListBackups(ctx)
			if err != nil {
				t.Fatalf("ListBackups failed: %v", err)
			}
			if len(backups) == 0 {
				t.Fatalf("expected backup record after relink_to_canonical")
			}

			restored, err := catalogUseCase.RestoreBackup(ctx, backups[0].ID)
			if err != nil {
				t.Fatalf("RestoreBackup failed: %v", err)
			}
			if restored.Record.RestoredAt == nil {
				t.Fatalf("expected RestoredAt to be set")
			}

			restoredInfo, err := os.Lstat(targetSkillDir)
			if err != nil {
				t.Fatalf("Lstat after restore failed: %v", err)
			}
			if restoredInfo.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("expected %s to be a physical directory after restore", targetSkillDir)
			}
			restoredBytes, err := os.ReadFile(filepath.Join(targetSkillDir, "SKILL.md"))
			if err != nil {
				t.Fatalf("ReadFile after restore failed: %v", err)
			}
			if !strings.Contains(string(restoredBytes), "Drifted") {
				t.Fatalf("expected restored content to match drifted copy, got %q", string(restoredBytes))
			}
		})
	}
}

func TestStartWatcher(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "triggers callback on file change"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			triggered := make(chan struct{}, 1)
			err := StartWatcher(ctx, []string{root}, func() error {
				select {
				case triggered <- struct{}{}:
				default:
				}
				return nil
			}, nil)
			if err != nil {
				t.Fatalf("StartWatcher failed: %v", err)
			}

			targetFile := filepath.Join(root, "SKILL.md")
			if err := os.WriteFile(targetFile, []byte("# Skill\n"), 0o644); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}

			select {
			case <-triggered:
			case <-time.After(3 * time.Second):
				t.Fatalf("timed out waiting for watcher callback")
			}
		})
	}
}

type fakeJevClient struct {
	batchResults    []jev.EntityAnalysisResult
	collisionResult jev.CollisionAnalysisResult
}

func (f *fakeJevClient) AnalyzeEntitiesBatch(
	_ context.Context,
	_ models.JevConfig,
	inputs []jev.EntityAnalysisInput,
) ([]jev.EntityAnalysisResult, error) {
	if len(f.batchResults) > 0 {
		return f.batchResults, nil
	}
	results := make([]jev.EntityAnalysisResult, 0, len(inputs))
	for _, input := range inputs {
		results = append(results, jev.EntityAnalysisResult{
			EntityID:            input.Entity.ID,
			ContentSHA256:       input.Entity.ContentSHA256,
			DomainTag:           "go_backend",
			ManualRecommendProb: 0.25,
			InputTokens:         100,
			CostUSD:             0.001,
		})
	}
	return results, nil
}

func (f *fakeJevClient) AnalyzeCollisions(
	_ context.Context,
	_ models.JevConfig,
	_ []models.Entity,
) (jev.CollisionAnalysisResult, error) {
	return f.collisionResult, nil
}

func newTestUseCase(t *testing.T) (*CatalogUseCase, string, func()) {
	t.Helper()
	homeDir := t.TempDir()
	skillDir := filepath.Join(homeDir, ".agents", "skills", "demo-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	skillContent := "---\nname: demo-skill\ndescription: Demo skill for testing\n---\n# Demo\nRun demo.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillContent), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	store, err := sqlite.Open(context.Background(), filepath.Join(homeDir, "state.db"))
	if err != nil {
		t.Fatalf("sqlite.Open failed: %v", err)
	}

	registry := harnesses.NewRegistry(
		harnesses.NewPiAdapter(homeDir),
		harnesses.NewCodexAdapter(homeDir, harnesses.NewDefaultConverter()),
		harnesses.NewAntigravityAdapter(homeDir),
	)
	catalogScanner := scanner.NewScanner(registry, scanner.ScanOptions{HomeDir: homeDir})
	sessionIndexer := scanner.NewSessionIndexer(registry, homeDir)
	backupManager := harnesses.NewBackupManager(filepath.Join(homeDir, "backups"))

	catalogUseCase := NewCatalogUseCase(Dependencies{
		Store:          store,
		Scanner:        catalogScanner,
		SessionIndexer: sessionIndexer,
		Registry:       registry,
		JevClient:      &fakeJevClient{},
		BackupManager:  backupManager,
		ConfigPath:     filepath.Join(homeDir, "config.json"),
		ProjectionRoot: filepath.Join(homeDir, "projections"),
		HomeDir:        homeDir,
	})
	cleanup := func() {
		_ = store.Close()
	}
	return catalogUseCase, homeDir, cleanup
}
