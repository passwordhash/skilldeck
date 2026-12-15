package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestCatalogSnapshotPreservesJevMetadata(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	initialParams := ReplaceCatalogParams{
		Sources: []models.SourceRoot{
			{ID: "src-1", Kind: models.SourceKindSharedGlobal, RootPath: "/skills", Label: "Global", Enabled: true},
		},
		Entities: []models.Entity{
			{
				ID:            "ent-1",
				Kind:          models.EntityKindSkill,
				CanonicalName: "deploy",
				DisplayName:   "Deploy",
				CanonicalPath: "/skills/deploy/SKILL.md",
				SourceID:      "src-1",
				ContentSHA256: "sha-v1",
			},
		},
		Mounts: []models.MountInstance{
			{
				ID:            "mnt-1",
				EntityID:      "ent-1",
				CanonicalName: "deploy",
				EntityKind:    models.EntityKindSkill,
				HarnessID:     models.HarnessPi,
				Scope:         models.PolicyScopeGlobal,
				MountPath:     "/skills/deploy",
				DetectedMode:  models.VisibilityModeAuto,
			},
		},
		ASTEdges: []models.GraphEdge{
			{
				ID:           "ast-1",
				FromEntityID: "ent-1",
				TargetSlug:   "auth",
				EdgeKind:     models.EdgeKindMandatoryInvoke,
				Origin:       models.EdgeOriginAST,
				Probability:  1.0,
				SourceSHA256: "sha-v1",
			},
		},
	}

	if err := store.ReplaceCatalogSnapshot(ctx, initialParams); err != nil {
		t.Fatalf("ReplaceCatalogSnapshot initial: %v", err)
	}

	jevEdges := []models.GraphEdge{
		{
			ID:           "jev-1",
			FromEntityID: "ent-1",
			TargetSlug:   "rollback",
			EdgeKind:     models.EdgeKindConditionalInvoke,
			Origin:       models.EdgeOriginJev,
			Probability:  0.88,
			SourceSHA256: "sha-v1",
		},
	}
	if err := store.UpsertJevEntityResult(ctx, "ent-1", "sha-v1", "devops", 0.91, jevEdges); err != nil {
		t.Fatalf("UpsertJevEntityResult: %v", err)
	}

	if err := store.ReplaceCatalogSnapshot(ctx, initialParams); err != nil {
		t.Fatalf("ReplaceCatalogSnapshot second: %v", err)
	}

	loaded, err := store.LoadCatalog(ctx)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	if len(loaded.Entities) != 1 {
		t.Fatalf("len(Entities) = %d, want 1", len(loaded.Entities))
	}
	if loaded.Entities[0].DomainTag != "devops" || loaded.Entities[0].ManualRecommendProb != 0.91 {
		t.Fatalf("jev metadata not preserved: tag=%q prob=%v", loaded.Entities[0].DomainTag, loaded.Entities[0].ManualRecommendProb)
	}
	if len(loaded.Entities[0].Mounts) != 1 {
		t.Fatalf("len(Mounts on entity) = %d, want 1", len(loaded.Entities[0].Mounts))
	}
	if len(loaded.Edges) != 2 {
		t.Fatalf("len(Edges) = %d, want 2 (ast + preserved jev)", len(loaded.Edges))
	}
}

func TestPoliciesOverridesProfilesBackupsAndJevCache(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	rule := models.PolicyRule{
		EntityID:    "ent-1",
		HarnessID:   models.HarnessPi,
		Scope:       models.PolicyScopeGlobal,
		DesiredMode: models.VisibilityModeManual,
	}
	if err := store.SavePolicy(ctx, rule); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}
	if err := store.SavePoliciesBulk(ctx, []models.PolicyRule{rule}); err != nil {
		t.Fatalf("SavePoliciesBulk: %v", err)
	}
	policies, err := store.GetPolicies(ctx)
	if err != nil || len(policies) != 1 || policies[0].DesiredMode != models.VisibilityModeManual {
		t.Fatalf("GetPolicies = %+v, err=%v", policies, err)
	}

	override := models.EdgeOverride{
		FromEntityID: "ent-1",
		TargetSlug:   "auth",
		EdgeKind:     models.EdgeKindMandatoryInvoke,
		Verdict:      models.EdgeVerdictDismissed,
	}
	if err := store.SaveEdgeOverride(ctx, override); err != nil {
		t.Fatalf("SaveEdgeOverride: %v", err)
	}
	overrides, err := store.GetEdgeOverrides(ctx)
	if err != nil || len(overrides) != 1 || overrides[0].Verdict != models.EdgeVerdictDismissed {
		t.Fatalf("GetEdgeOverrides = %+v, err=%v", overrides, err)
	}

	profile := models.Profile{
		ID:          "prof-1",
		Name:        "Work",
		Description: "Work profile",
		Entries: []models.ProfileEntry{
			{CanonicalName: "deploy", EntityKind: models.EntityKindSkill, HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeManual},
		},
	}
	if err := store.SaveProfile(ctx, profile); err != nil {
		t.Fatalf("SaveProfile: %v", err)
	}
	profiles, err := store.GetProfiles(ctx)
	if err != nil || len(profiles) != 1 {
		t.Fatalf("GetProfiles = %+v, err=%v", profiles, err)
	}
	if err := store.DeleteProfile(ctx, "prof-1"); err != nil {
		t.Fatalf("DeleteProfile: %v", err)
	}

	backup := models.BackupRecord{
		ID:           "bkp-1",
		IssueKind:    models.IssueSplitBrainDrift,
		Summary:      "Relinked",
		OriginalPath: "/tmp/a",
		BackupDir:    "/tmp/bkp",
		RestoreMeta:  map[string]string{"mode": "symlink"},
	}
	if err := store.SaveBackup(ctx, backup); err != nil {
		t.Fatalf("SaveBackup: %v", err)
	}
	now := time.Now().UTC()
	if err := store.MarkBackupRestored(ctx, "bkp-1", now); err != nil {
		t.Fatalf("MarkBackupRestored: %v", err)
	}
	backups, err := store.GetBackups(ctx)
	if err != nil || len(backups) != 1 || backups[0].RestoredAt == nil {
		t.Fatalf("GetBackups = %+v, err=%v", backups, err)
	}

	missing, err := store.GetJevCache(ctx, "none", "none")
	if err != nil || missing != nil {
		t.Fatalf("expected (nil, nil) on cache miss, got (%+v, %v)", missing, err)
	}
	if err := store.SaveJevCache(ctx, models.JevCacheEntry{
		ContentSHA256: "sha-1",
		CatalogHash:   "cat-1",
		Model:         "gpt-4o-mini",
		ResponseJSON:  `{"ok":true}`,
		AnalyzedAt:    now,
	}); err != nil {
		t.Fatalf("SaveJevCache: %v", err)
	}
	cached, err := store.GetJevCache(ctx, "sha-1", "cat-1")
	if err != nil || cached == nil || cached.Model != "gpt-4o-mini" {
		t.Fatalf("GetJevCache = %+v, err=%v", cached, err)
	}
	count, lastAt, err := store.CountJevCache(ctx)
	if err != nil || count != 1 || lastAt == nil {
		t.Fatalf("CountJevCache = (%d, %v, %v)", count, lastAt, err)
	}

	if err := store.ReplaceJevCollisions(ctx, []models.JevCollisionRecord{
		{PairKey: "a:b", EntityAID: "a", EntityBID: "b", Probability: 0.77, AnalyzedAt: now},
	}); err != nil {
		t.Fatalf("ReplaceJevCollisions: %v", err)
	}
	collisions, err := store.GetJevCollisions(ctx)
	if err != nil || len(collisions) != 1 || collisions[0].PairKey != "a:b" {
		t.Fatalf("GetJevCollisions = %+v, err=%v", collisions, err)
	}

	if err := store.SaveSessionFiles(ctx, []models.SessionFileRecord{
		{
			FilePath:    "/sessions/1.jsonl",
			HarnessID:   models.HarnessPi,
			MtimeUnix:   1700000000,
			SizeBytes:   512,
			ProjectHint: "/repo",
			Activations: []models.SessionActivation{
				{EntitySlug: "deploy", EntityKind: models.EntityKindSkill, HarnessID: models.HarnessPi, ActivatedAt: now},
			},
		},
	}); err != nil {
		t.Fatalf("SaveSessionFiles: %v", err)
	}
	sessionFiles, err := store.GetSessionFiles(ctx)
	if err != nil || len(sessionFiles) != 1 {
		t.Fatalf("GetSessionFiles = %+v, err=%v", sessionFiles, err)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store
}
