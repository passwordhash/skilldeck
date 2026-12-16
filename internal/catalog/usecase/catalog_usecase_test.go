package usecase

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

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

func TestCatalogUseCaseLifecycle(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, uc *CatalogUseCase, homeDir string)
	}{
		{
			name: "scan and snapshot with entity content",
			run: func(t *testing.T, uc *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := uc.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				if len(snapshot.Entities) == 0 {
					t.Fatalf("expected scanned entities, got 0")
				}
				detail, err := uc.GetEntityContent(ctx, snapshot.Entities[0].ID)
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
			run: func(t *testing.T, uc *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := uc.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				entityID := snapshot.Entities[0].ID

				out, err := uc.SetPolicy(ctx, models.SetPolicyIn{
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

				profile, err := uc.CreateProfile(ctx, models.CreateProfileIn{
					Name:        "focus",
					Description: "focused profile",
				})
				if err != nil {
					t.Fatalf("CreateProfile failed: %v", err)
				}
				if len(profile.Entries) != 1 {
					t.Fatalf("expected 1 profile entry, got %d", len(profile.Entries))
				}

				_, err = uc.SetPoliciesBulk(ctx, models.BulkPolicyIn{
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

				applied, err := uc.ApplyProfile(ctx, profile.ID)
				if err != nil {
					t.Fatalf("ApplyProfile failed: %v", err)
				}
				if len(applied.Entities) == 0 {
					t.Fatalf("expected entities after ApplyProfile")
				}

				if err := uc.DeleteProfile(ctx, profile.ID); err != nil {
					t.Fatalf("DeleteProfile failed: %v", err)
				}
			},
		},
		{
			name: "context preview, edge override, and jev settings",
			run: func(t *testing.T, uc *CatalogUseCase, _ string) {
				ctx := context.Background()
				snapshot, err := uc.Scan(ctx)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				preview, err := uc.GetContextPreview(ctx, models.HarnessPi, "")
				if err != nil {
					t.Fatalf("GetContextPreview failed: %v", err)
				}
				if preview.HarnessID != models.HarnessPi {
					t.Fatalf("expected pi harness, got %s", preview.HarnessID)
				}

				override, err := uc.SaveEdgeOverride(ctx, models.EdgeOverride{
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

				status, err := uc.UpdateJevSettings(ctx, models.JevConfig{
					Provider: models.JevProviderOpenRouter,
					APIKey:   "sk-test-1234567890",
				})
				if err != nil {
					t.Fatalf("UpdateJevSettings failed: %v", err)
				}
				if !status.Configured {
					t.Fatalf("expected configured jev status")
				}

				summary, err := uc.AnalyzeJev(ctx)
				if err != nil {
					t.Fatalf("AnalyzeJev failed: %v", err)
				}
				if summary.AnalyzedEntities == 0 {
					t.Fatalf("expected analyzed entities > 0")
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc, homeDir, cleanup := newTestUseCase(t)
			defer cleanup()
			tc.run(t, uc, homeDir)
		})
	}
}

func TestStartWatcher(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "triggers callback on file change"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			triggered := make(chan struct{}, 1)
			err := StartWatcher(ctx, []string{root}, func() {
				select {
				case triggered <- struct{}{}:
				default:
				}
			})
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

	uc := NewCatalogUseCase(Dependencies{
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
	return uc, homeDir, cleanup
}
