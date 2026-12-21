package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

func writeSkill(t *testing.T, dir, name, description string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	file := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(file, []byte("---\nname: "+name+"\ndescription: "+description+"\n---\n# "+name+"\n\nBody.\n"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	return file
}

func findIssue(issues []models.DoctorIssue, kind models.IssueKind) *models.DoctorIssue {
	for index := range issues {
		if issues[index].Kind == kind {
			return &issues[index]
		}
	}
	return nil
}

func assertMountInvariant(t *testing.T, result scanner.ScanResult) {
	t.Helper()
	ids := make(map[string]bool, len(result.Entities))
	for _, entity := range result.Entities {
		ids[entity.ID] = true
		for _, mount := range entity.Mounts {
			if mount.EntityID != entity.ID {
				t.Fatalf("entity mount %s has entityId %s, want %s", mount.ID, mount.EntityID, entity.ID)
			}
		}
	}
	for _, mount := range result.Mounts {
		if mount.EntityID == "" || !ids[mount.EntityID] {
			t.Fatalf("mount %s (%s) references missing entity %q", mount.ID, mount.MountPath, mount.EntityID)
		}
	}
}

// TestScanBrokenSymlinkDoesNotFailSnapshot covers B1: a broken symlink in the shared skills
// directory must not break Scan, and the broken_symlink anomaly must stay in the snapshot.
func TestScanBrokenSymlinkDoesNotFailSnapshot(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()

	sharedDir := filepath.Join(homeDir, ".agents", "skills")
	if err := os.Symlink(filepath.Join(homeDir, "missing-target"), filepath.Join(sharedDir, "broken-link")); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	ctx := context.Background()
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if findIssue(snapshot.DoctorSummary.Issues, models.IssueBrokenSymlink) == nil {
		t.Fatalf("expected broken_symlink anomaly, got %+v", snapshot.DoctorSummary.Issues)
	}

	direct, err := catalogUseCase.dependencies.Scanner.Scan(ctx)
	if err != nil {
		t.Fatalf("scanner failed: %v", err)
	}
	assertMountInvariant(t, direct)

	data, err := catalogUseCase.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	entityIDs := make(map[string]bool, len(data.Entities))
	for _, entity := range data.Entities {
		entityIDs[entity.ID] = true
	}
	for _, mount := range data.Mounts {
		if !entityIDs[mount.EntityID] {
			t.Fatalf("stored mount %s references missing entity %q", mount.ID, mount.EntityID)
		}
	}
}

// TestBrokenSymlinkAttachesToExistingEntity: a broken symlink named like an existing skill
// (from the Pi adapter) attaches to that entity instead of being dropped or orphaned.
func TestBrokenSymlinkAttachesToExistingEntity(t *testing.T) {
	homeDir := t.TempDir()
	writeSkill(t, filepath.Join(homeDir, ".agents", "skills", "demo-skill"), "demo-skill", "Demo")
	if err := os.MkdirAll(filepath.Join(homeDir, ".pi", "agent", "skills"), 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.Symlink(filepath.Join(homeDir, "gone"), filepath.Join(homeDir, ".pi", "agent", "skills", "demo-skill")); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	registry := harnesses.NewRegistry(harnesses.NewPiAdapter(homeDir))
	result, err := scanner.NewScanner(registry, scanner.ScanOptions{HomeDir: homeDir}).Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertMountInvariant(t, result)

	skills := make([]models.Entity, 0)
	for _, entity := range result.Entities {
		if entity.CanonicalName == "demo-skill" {
			skills = append(skills, entity)
		}
	}
	if len(skills) != 1 {
		t.Fatalf("expected one demo-skill entity, got %d", len(skills))
	}
	broken := 0
	for _, mount := range skills[0].Mounts {
		if mount.IsBroken {
			broken++
		}
	}
	if broken != 1 {
		t.Fatalf("expected the broken pi mount on the entity, got %d broken mounts of %d", broken, len(skills[0].Mounts))
	}
}

// TestScannerMergesScannerAndAdapterMountsIntoOneSkill covers M2: scanner mounts (on
// SKILL.md) and adapter mounts (on the directory) of one skill must be one entity with
// parsed content.
func TestScannerMergesScannerAndAdapterMountsIntoOneSkill(t *testing.T) {
	homeDir := t.TempDir()
	writeSkill(t, filepath.Join(homeDir, ".agents", "skills", "demo-skill"), "demo-skill", "Demo skill description")
	registry := harnesses.NewRegistry(
		harnesses.NewPiAdapter(homeDir),
		harnesses.NewCodexAdapter(homeDir, harnesses.NewDefaultConverter()),
		harnesses.NewAntigravityAdapter(homeDir),
	)
	result, err := scanner.NewScanner(registry, scanner.ScanOptions{HomeDir: homeDir}).Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertMountInvariant(t, result)

	var skill *models.Entity
	seen := map[string]int{}
	for index := range result.Entities {
		if result.Entities[index].CanonicalName == "demo-skill" {
			seen[result.Entities[index].ProjectRoot]++
			skill = &result.Entities[index]
		}
	}
	if seen[""] != 1 || skill == nil {
		t.Fatalf("expected exactly one global demo-skill entity, got %d", seen[""])
	}
	if skill.Frontmatter.Name != "demo-skill" || skill.Description != "Demo skill description" {
		t.Fatalf("expected parsed frontmatter, got %+v", skill.Frontmatter)
	}
	if len(skill.Blocks) == 0 || skill.BodyTokens == 0 {
		t.Fatalf("expected parsed blocks and body tokens")
	}
	harnessesSeen := map[models.HarnessID]int{}
	for _, mount := range skill.Mounts {
		harnessesSeen[mount.HarnessID]++
	}
	if harnessesSeen[""] == 0 || harnessesSeen[models.HarnessPi] == 0 || harnessesSeen[models.HarnessCodex] == 0 {
		t.Fatalf("expected mounts from scanner and adapters, got %+v", harnessesSeen)
	}
	if !strings.HasSuffix(skill.CanonicalPath, "SKILL.md") {
		t.Fatalf("expected canonical path to point at the document, got %s", skill.CanonicalPath)
	}
}

// TestScannerKeepsSameNamedContextDocsSeparate: the clarification says context documents
// with one name in different places are different entities.
func TestScannerKeepsSameNamedContextDocsSeparate(t *testing.T) {
	homeDir := t.TempDir()
	writeSkill(t, filepath.Join(homeDir, ".agents", "skills", "demo-skill"), "demo-skill", "Demo")
	for _, doc := range []string{
		filepath.Join(homeDir, ".pi", "agent", "AGENTS.md"),
		filepath.Join(homeDir, ".codex", "AGENTS.md"),
	} {
		if err := os.MkdirAll(filepath.Dir(doc), 0o755); err != nil {
			t.Fatalf("MkdirAll failed: %v", err)
		}
		if err := os.WriteFile(doc, []byte("# Instructions\n"), 0o644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
	}
	registry := harnesses.NewRegistry(
		harnesses.NewPiAdapter(homeDir),
		harnesses.NewCodexAdapter(homeDir, harnesses.NewDefaultConverter()),
	)
	result, err := scanner.NewScanner(registry, scanner.ScanOptions{HomeDir: homeDir}).Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertMountInvariant(t, result)

	agentsDocs := make([]string, 0)
	for _, entity := range result.Entities {
		if entity.CanonicalName == "AGENTS.md" {
			agentsDocs = append(agentsDocs, entity.CanonicalPath)
		}
	}
	sort.Strings(agentsDocs)
	if len(agentsDocs) != 2 {
		t.Fatalf("expected two AGENTS.md entities (pi and codex), got %+v", agentsDocs)
	}
}

// TestStartupScanRestoresInMemoryState covers S1: projects and file anomalies live in process
// memory, so a second process must get them after its startup scan.
func TestStartupScanRestoresInMemoryState(t *testing.T) {
	homeDir := t.TempDir()
	project := filepath.Join(homeDir, "work", "demo")
	writeSkill(t, filepath.Join(project, ".agents", "skills", "psql"), "psql", "Project skill")
	runGit(t, project, "init", "-q", "-b", "main")
	sharedDir := filepath.Join(homeDir, ".agents", "skills")
	writeSkill(t, filepath.Join(sharedDir, "global-skill"), "global-skill", "Global skill")
	if err := os.MkdirAll(filepath.Join(sharedDir, "empty-dir"), 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	build := func() (*CatalogUseCase, func()) {
		store, err := sqlite.Open(context.Background(), filepath.Join(homeDir, "state.db"))
		if err != nil {
			t.Fatalf("sqlite.Open failed: %v", err)
		}
		registry := harnesses.NewRegistry(harnesses.NewPiAdapter(homeDir))
		useCase := NewCatalogUseCase(Dependencies{
			Store:          store,
			Scanner:        scanner.NewScanner(registry, scanner.ScanOptions{HomeDir: homeDir, WorkRoots: []string{filepath.Join(homeDir, "work")}}),
			SessionIndexer: scanner.NewSessionIndexer(registry, homeDir),
			Registry:       registry,
			ConfigPath:     filepath.Join(homeDir, "config.json"),
			ProjectionRoot: filepath.Join(homeDir, "projections"),
			HomeDir:        homeDir,
		})
		return useCase, func() { _ = store.Close() }
	}

	ctx := context.Background()
	first, closeFirst := build()
	if _, err := first.Scan(ctx); err != nil {
		t.Fatalf("first Scan failed: %v", err)
	}
	closeFirst()

	second, closeSecond := build()
	defer closeSecond()
	// No rescan: GetSnapshot must not be what restores state.
	stored, err := second.GetSnapshot(ctx, "")
	if err != nil {
		t.Fatalf("GetSnapshot failed: %v", err)
	}
	if len(stored.Projects) != 0 || findIssue(stored.DoctorSummary.Issues, models.IssueMissingSkillMD) != nil {
		t.Fatalf("precondition: stored snapshot must lack projects and file anomalies, got %d projects", len(stored.Projects))
	}

	if _, err := second.Scan(ctx); err != nil {
		t.Fatalf("startup Scan failed: %v", err)
	}
	snapshot, err := second.GetSnapshot(ctx, "")
	if err != nil {
		t.Fatalf("GetSnapshot after startup scan failed: %v", err)
	}
	if len(snapshot.Projects) != 1 || snapshot.Projects[0].RootPath != project || snapshot.Projects[0].EntityCount == 0 {
		t.Fatalf("expected the project in the snapshot, got %+v", snapshot.Projects)
	}
	if findIssue(snapshot.DoctorSummary.Issues, models.IssueMissingSkillMD) == nil {
		t.Fatalf("expected missing_skill_md anomaly after startup scan, got %+v", snapshot.DoctorSummary.Issues)
	}
}

// failingScanner makes the rescan after a doctor fix fail.
type failingScanner struct{}

func (failingScanner) Scan(context.Context) (scanner.ScanResult, error) {
	return scanner.ScanResult{}, errors.New("scan exploded")
}

// TestFixDoctorIssueSurvivesFailedRescan covers m6.
func TestFixDoctorIssueSurvivesFailedRescan(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	brokenLink := filepath.Join(homeDir, ".agents", "skills", "broken-link")
	if err := os.Symlink(filepath.Join(homeDir, "missing"), brokenLink); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	issue := findIssue(snapshot.DoctorSummary.Issues, models.IssueBrokenSymlink)
	if issue == nil {
		t.Fatalf("expected broken_symlink issue")
	}

	catalogUseCase.dependencies.Scanner = failingScanner{}
	summary, err := catalogUseCase.FixDoctorIssue(ctx, models.DoctorFixIn{IssueID: issue.ID, Action: models.FixActionRemoveBrokenLink})
	if err != nil {
		t.Fatalf("FixDoctorIssue must not fail when only the rescan fails, got %v", err)
	}
	if len(summary.Issues) == 0 {
		t.Fatalf("expected a summary built from the stored catalog")
	}
	if _, statErr := os.Lstat(brokenLink); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected the broken link to be removed")
	}
}

// TestRestoreBackupSnapshotsCurrentState covers m2.
func TestRestoreBackupSnapshotsCurrentState(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	target := filepath.Join(homeDir, "state.md")
	mustWrite := func(content string) {
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
	}
	mustWrite("original")
	record, err := catalogUseCase.dependencies.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
		IssueKind:  models.IssueSplitBrainDrift,
		Summary:    "original backup",
		TargetPath: target,
	})
	if err != nil {
		t.Fatalf("CreateBackup failed: %v", err)
	}
	if err := catalogUseCase.dependencies.Store.SaveBackup(ctx, record); err != nil {
		t.Fatalf("SaveBackup failed: %v", err)
	}

	mustWrite("edited")
	out, err := catalogUseCase.RestoreBackup(ctx, record.ID)
	if err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	if out.Record.ID != record.ID || out.Record.RestoredAt == nil {
		t.Fatalf("expected restored record, got %+v", out.Record)
	}
	if out.PreRestoreBackup == nil {
		t.Fatalf("expected a pre-restore backup of the edited state")
	}
	pre := out.PreRestoreBackup
	if pre.IssueKind != models.IssuePreRestoreBackup || pre.RestoreMeta["restoredBackupId"] != record.ID {
		t.Fatalf("unexpected pre-restore record %+v", pre)
	}
	if restored, readErr := os.ReadFile(filepath.Join(pre.BackupDir, "payload")); readErr != nil || string(restored) != "edited" {
		t.Fatalf("expected pre-restore payload to hold the edited state, got %q err=%v", string(restored), readErr)
	}
	stored, err := catalogUseCase.dependencies.Store.GetBackups(ctx)
	if err != nil {
		t.Fatalf("GetBackups failed: %v", err)
	}
	found := false
	for _, item := range stored {
		if item.ID == pre.ID && item.IssueKind == models.IssuePreRestoreBackup {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the pre-restore record in the store, got %+v", stored)
	}
	if content, readErr := os.ReadFile(target); readErr != nil || string(content) != "original" {
		t.Fatalf("expected original content restored, got %q err=%v", string(content), readErr)
	}

	if err := os.Remove(target); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	again, err := catalogUseCase.RestoreBackup(ctx, record.ID)
	if err != nil {
		t.Fatalf("second RestoreBackup failed: %v", err)
	}
	if again.PreRestoreBackup != nil {
		t.Fatalf("expected no pre-restore backup when the path is absent, got %+v", again.PreRestoreBackup)
	}
}

// TestConcurrentSetPolicyKeepsAllRules covers M1 under -race: N goroutines, N rules in the
// DB and N unique "-path" entries in ~/.pi/agent/settings.json.
func TestConcurrentSetPolicyKeepsAllRules(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	const count = 12
	names := make([]string, 0, count)
	for index := 0; index < count; index++ {
		name := "concurrent-skill-" + strconv.Itoa(index)
		writeSkill(t, filepath.Join(homeDir, ".agents", "skills", name), name, "Skill "+name)
		names = append(names, name)
	}
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	entityByName := map[string]string{}
	for _, entity := range snapshot.Entities {
		entityByName[entity.CanonicalName] = entity.ID
	}

	var wg sync.WaitGroup
	errs := make(chan error, count)
	for _, name := range names {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			_, setErr := catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
				EntityID:  entityByName[name],
				HarnessID: models.HarnessPi,
				Scope:     models.PolicyScopeGlobal,
				Mode:      models.VisibilityModeOff,
			})
			errs <- setErr
		}(name)
	}
	wg.Wait()
	close(errs)
	for setErr := range errs {
		if setErr != nil {
			t.Fatalf("SetPolicy failed: %v", setErr)
		}
	}

	rules, err := catalogUseCase.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != count {
		t.Fatalf("expected %d rules in the store, got %d", count, len(rules))
	}

	raw, err := os.ReadFile(filepath.Join(homeDir, ".pi", "agent", "settings.json"))
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	var settings struct {
		Skills []string `json:"skills"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	excluded := map[string]bool{}
	for _, entry := range settings.Skills {
		if strings.HasPrefix(entry, "-") {
			excluded[strings.TrimPrefix(entry, "-")] = true
		}
	}
	if len(excluded) != count {
		t.Fatalf("expected %d unique excluded paths in settings.json, got %d: %+v", count, len(excluded), settings.Skills)
	}
	// The adapter writes resolved paths; compare through symlinks (macOS /var -> /private/var).
	for _, name := range names {
		expected := filepath.Join(homeDir, ".agents", "skills", name)
		if resolved, evalErr := filepath.EvalSymlinks(expected); evalErr == nil {
			expected = resolved
		}
		if !excluded[expected] {
			t.Fatalf("settings.json lacks exclusion for %s: %+v", name, settings.Skills)
		}
	}
}

// failingAdapter rejects every SyncPolicies call.
type failingAdapter struct {
	descriptor models.HarnessDescriptor
}

func (a *failingAdapter) Descriptor() models.HarnessDescriptor { return a.descriptor }

func (a *failingAdapter) DiscoverGlobal(context.Context) ([]models.MountInstance, error) {
	return nil, nil
}

func (a *failingAdapter) DiscoverProject(context.Context, string) ([]models.MountInstance, error) {
	return nil, nil
}

func (a *failingAdapter) SyncPolicies(context.Context, harnesses.SyncPoliciesParams) error {
	return errors.New("config is read-only")
}

func (a *failingAdapter) ResolveContext(context.Context, harnesses.ResolveContextParams) (harnesses.HarnessContextView, error) {
	return harnesses.HarnessContextView{}, nil
}

func (a *failingAdapter) ScanSessionActivations(context.Context, time.Time) ([]models.SessionActivation, error) {
	return nil, nil
}

// TestSetPolicyDoesNotSaveWhenSyncFails covers M1.2: a failed harness sync leaves the store
// unchanged.
func TestSetPolicyDoesNotSaveWhenSyncFails(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	registry := harnesses.NewRegistry(&failingAdapter{descriptor: models.HarnessDescriptor{
		ID: "broken",
		SupportedModes: map[models.EntityKind][]models.VisibilityMode{
			models.EntityKindSkill: {models.VisibilityModeOff},
		},
	}})
	catalogUseCase.dependencies.Registry = registry
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	entity := snapshot.Entities[0]

	_, err = catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
		EntityID:  entity.ID,
		HarnessID: "broken",
		Mode:      models.VisibilityModeOff,
	})
	if err == nil {
		t.Fatalf("expected SetPolicy to fail")
	}
	rules, err := catalogUseCase.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != 0 {
		t.Fatalf("expected no rule saved after a failed sync, got %+v", rules)
	}
	if _, statErr := os.Stat(filepath.Join(homeDir, ".pi", "agent", "settings.json")); statErr == nil {
		t.Fatalf("pi settings must not be written for a rule of another harness")
	}
}

func policyKeySet(rules []models.PolicyRule) map[string]bool {
	out := map[string]bool{}
	for _, rule := range rules {
		out[rule.EntityID+"|"+string(rule.HarnessID)+"|"+string(rule.Scope)+"|"+rule.ProjectRoot+"|"+string(rule.DesiredMode)] = true
	}
	return out
}

// TestApplyProfileRestoresSnapshot covers m1: applying a profile replaces explicit rules
// with the profile entries.
func TestApplyProfileRestoresSnapshot(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	for _, name := range []string{"skill-a", "skill-b", "skill-c"} {
		writeSkill(t, filepath.Join(homeDir, ".agents", "skills", name), name, "Skill "+name)
	}
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	byName := map[string]models.Entity{}
	for _, entity := range snapshot.Entities {
		byName[entity.CanonicalName] = entity
	}

	set := func(name string, harness models.HarnessID, mode models.VisibilityMode) {
		if _, err := catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
			EntityID: byName[name].ID, HarnessID: harness, Scope: models.PolicyScopeGlobal, Mode: mode,
		}); err != nil {
			t.Fatalf("SetPolicy(%s) failed: %v", name, err)
		}
	}
	set("skill-a", models.HarnessPi, models.VisibilityModeOff)
	set("skill-b", models.HarnessPi, models.VisibilityModeManual)
	profile, err := catalogUseCase.CreateProfile(ctx, models.CreateProfileIn{Name: "focus"})
	if err != nil {
		t.Fatalf("CreateProfile failed: %v", err)
	}
	if len(profile.Entries) != 2 {
		t.Fatalf("expected 2 profile entries, got %d", len(profile.Entries))
	}

	set("skill-c", models.HarnessCodex, models.VisibilityModeOff)
	set("skill-a", models.HarnessPi, models.VisibilityModeAuto)
	rules, err := catalogUseCase.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != 3 {
		t.Fatalf("precondition: expected 3 stored rules, got %d", len(rules))
	}

	if _, err := catalogUseCase.ApplyProfile(ctx, profile.ID); err != nil {
		t.Fatalf("ApplyProfile failed: %v", err)
	}
	rules, err = catalogUseCase.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	want := map[string]bool{}
	for _, entry := range profile.Entries {
		want[byName[entry.CanonicalName].ID+"|"+string(entry.HarnessID)+"|"+string(entry.Scope)+"|"+entry.ProjectRoot+"|"+string(entry.Mode)] = true
	}
	got := policyKeySet(rules)
	if len(got) != len(want) {
		t.Fatalf("expected rules to equal profile entries:\nwant %v\ngot  %v", want, got)
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("missing profile rule %s in %v", key, got)
		}
	}

	raw, err := os.ReadFile(filepath.Join(homeDir, ".pi", "agent", "settings.json"))
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	var settings struct {
		Skills []string `json:"skills"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	// skill-c (codex, off) and the auto override of skill-a were never profile entries; the
	// profile restores skill-a=off and skill-b=manual.
	joined := strings.Join(settings.Skills, "\n")
	if !strings.Contains(joined, "-") || !strings.Contains(joined, "/.agents/skills/skill-a") || !strings.Contains(joined, "/projections/pi/skills/skill-b") {
		t.Fatalf("expected profile state in pi settings.json, got %+v", settings.Skills)
	}
	for _, entry := range settings.Skills {
		if strings.Contains(entry, "skill-a") && strings.HasPrefix(entry, "+") {
			t.Fatalf("skill-a must stay excluded in pi settings.json, got %+v", settings.Skills)
		}
	}
	codexConfig, err := os.ReadFile(filepath.Join(homeDir, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if strings.Contains(string(codexConfig), "skill-c") {
		t.Fatalf("expected the skill-c rule to be removed from codex config.toml, got:\n%s", codexConfig)
	}
}

// TestValidatePolicyScopeAndProjectRoot covers m3.
func TestValidatePolicyScopeAndProjectRoot(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()
	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	entityID := snapshot.Entities[0].ID

	_, err = catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
		EntityID: entityID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject, Mode: models.VisibilityModeOff,
	})
	if !errors.Is(err, models.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for project scope without projectRoot, got %v", err)
	}

	_, err = catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
		EntityID: entityID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject,
		ProjectRoot: filepath.Join(homeDir, "nope"), Mode: models.VisibilityModeOff,
	})
	if !errors.Is(err, models.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing project directory, got %v", err)
	}

	out, err := catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
		EntityID: entityID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal,
		ProjectRoot: homeDir, Mode: models.VisibilityModeManual,
	})
	if err != nil {
		t.Fatalf("SetPolicy global failed: %v", err)
	}
	if out.Rule.ProjectRoot != "" {
		t.Fatalf("expected empty projectRoot for global scope, got %q", out.Rule.ProjectRoot)
	}

	out, err = catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
		EntityID: entityID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject,
		ProjectRoot: homeDir + string(filepath.Separator) + "." + string(filepath.Separator), Mode: models.VisibilityModeOff,
	})
	if err != nil {
		t.Fatalf("SetPolicy project failed: %v", err)
	}
	if out.Rule.ProjectRoot != filepath.Clean(homeDir) {
		t.Fatalf("expected cleaned absolute projectRoot, got %q", out.Rule.ProjectRoot)
	}
}

// TestWatcherReattachesRecreatedRoot covers m5b.
func TestWatcherReattachesRecreatedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skills")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	triggered := make(chan struct{}, 8)
	onChange := func() error {
		select {
		case triggered <- struct{}{}:
		default:
		}
		return nil
	}
	if err := StartWatcher(ctx, []string{root}, onChange, func(err error) {
		t.Errorf("watcher error: %v", err)
	}); err != nil {
		t.Fatalf("StartWatcher failed: %v", err)
	}

	drain := func() {
		for {
			select {
			case <-triggered:
			default:
				return
			}
		}
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("RemoveAll failed: %v", err)
	}
	select {
	case <-triggered:
	case <-time.After(3 * time.Second):
	}
	drain()

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("recreate root failed: %v", err)
	}
	select {
	case <-triggered:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for the recreated root to be watched")
	}
	drain()
	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(root, "SKILL.md"), []byte("# Skill\n"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	select {
	case <-triggered:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out: a file created in the recreated root was not reported")
	}
}

// TestWatcherFollowsSymlinkedSkillDir covers m5a.
func TestWatcherFollowsSymlinkedSkillDir(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "skills")
	target := filepath.Join(base, "canonical", "my-skill")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(root, "my-skill")); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	triggered := make(chan struct{}, 4)
	onChange := func() error {
		select {
		case triggered <- struct{}{}:
		default:
		}
		return nil
	}
	if err := StartWatcher(ctx, []string{root}, onChange, nil); err != nil {
		t.Fatalf("StartWatcher failed: %v", err)
	}
	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(root, "my-skill", "SKILL.md"), []byte("# Skill\n"), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	select {
	case <-triggered:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out: change inside a symlinked skill directory was not reported")
	}

	// Content edit through the resolved target path (a dotfiles-style git checkout): macOS
	// kqueue suppresses file events for a symlinked child watched next to its parent, so
	// the watcher must register the resolved target and map the event path back.
	resolvedTarget, err := filepath.EvalSymlinks(filepath.Join(root, "my-skill"))
	if err != nil {
		t.Fatalf("EvalSymlinks failed: %v", err)
	}
	drained := false
	for !drained {
		select {
		case <-triggered:
		default:
			drained = true
		}
	}
	if err := os.WriteFile(filepath.Join(resolvedTarget, "SKILL.md"), []byte("# Skill edited\n"), 0o644); err != nil {
		t.Fatalf("content WriteFile failed: %v", err)
	}
	select {
	case <-triggered:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out: content edit through the resolved symlink target was not reported")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v: %s", args, err, out)
	}
}

// TestGetSnapshotDoesNotAutoScan covers h5: an empty catalog must not turn every
// GET /snapshot into a full rescan. The startup scan in cli.go already seeds the store.
func TestGetSnapshotDoesNotAutoScan(t *testing.T) {
	catalogUseCase, _, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	snapshot, err := catalogUseCase.GetSnapshot(ctx, "")
	if err != nil {
		t.Fatalf("GetSnapshot failed: %v", err)
	}
	if len(snapshot.Entities) != 0 {
		t.Fatalf("GetSnapshot on an empty catalog must not scan, got %d entities", len(snapshot.Entities))
	}
}

// TestSymlinkOnlyPiSkillSurvivesModeChanges covers h1: a skill mounted into
// ~/.pi/agent/skills through a symlink to a directory outside SkillDeck-managed territory
// must survive OFF/MANUAL. The -canonicalDir exclusion hides it from Pi; removing the link
// would drop the entity from the catalog with no way back from the UI.
func TestSymlinkOnlyPiSkillSurvivesModeChanges(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	externalSkill := filepath.Join(homeDir, "external-skills", "ext-one")
	writeSkill(t, externalSkill, "ext-one", "Skill visible only through a pi symlink.")
	// macOS spells temp dirs /var/... while the scanner records the resolved /private/var/...
	resolvedExternal, err := filepath.EvalSymlinks(externalSkill)
	if err != nil {
		t.Fatalf("EvalSymlinks failed: %v", err)
	}
	externalSkill = resolvedExternal
	piSkills := filepath.Join(homeDir, ".pi", "agent", "skills")
	if err := os.MkdirAll(piSkills, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	piMount := filepath.Join(piSkills, "ext-one")
	if err := os.Symlink(externalSkill, piMount); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}

	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	var entity models.Entity
	for _, candidate := range snapshot.Entities {
		if candidate.CanonicalName == "ext-one" && candidate.Kind == models.EntityKindSkill {
			entity = candidate
			break
		}
	}
	if entity.ID == "" {
		t.Fatalf("expected ext-one in the catalog after scan")
	}

	setMode := func(mode models.VisibilityMode) {
		t.Helper()
		if _, err := catalogUseCase.SetPolicy(ctx, models.SetPolicyIn{
			EntityID: entity.ID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, Mode: mode,
		}); err != nil {
			t.Fatalf("SetPolicy(%s) failed: %v", mode, err)
		}
	}
	readSettingsSkills := func() []string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(homeDir, ".pi", "agent", "settings.json"))
		if err != nil {
			t.Fatalf("ReadFile settings.json failed: %v", err)
		}
		var settings struct {
			Skills []string `json:"skills"`
		}
		if err := json.Unmarshal(raw, &settings); err != nil {
			t.Fatalf("Unmarshal settings.json failed: %v", err)
		}
		return settings.Skills
	}
	assertSymlink := func() {
		t.Helper()
		info, err := os.Lstat(piMount)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected the external skill symlink %s to survive the mode change", piMount)
		}
	}

	setMode(models.VisibilityModeOff)
	assertSymlink()
	entries := strings.Join(readSettingsSkills(), "\n")
	if !strings.Contains(entries, "-"+externalSkill) {
		t.Fatalf("expected -%s in pi settings.json, got %v", externalSkill, entries)
	}
	rescanned, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("rescan after off failed: %v", err)
	}
	stillThere := false
	for _, candidate := range rescanned.Entities {
		if candidate.ID == entity.ID {
			stillThere = true
		}
	}
	if !stillThere {
		t.Fatalf("ext-one vanished from the catalog after OFF")
	}

	setMode(models.VisibilityModeAuto)
	assertSymlink()
	entries = strings.Join(readSettingsSkills(), "\n")
	if strings.Contains(entries, "-"+externalSkill) {
		t.Fatalf("expected the exclusion to be gone after auto, got %v", entries)
	}
}

// TestReplacePoliciesReturnsRemovedRules covers h2: replacing a selection with new rules is
// one transaction, and the caller learns exactly which rules were removed.
func TestReplacePoliciesReturnsRemovedRules(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("sqlite.Open failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	projectRoot := "/work/demo"
	global := models.PolicyRule{EntityID: "e1", HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, DesiredMode: models.VisibilityModeManual}
	projectOld := models.PolicyRule{EntityID: "e2", HarnessID: models.HarnessPi, Scope: models.PolicyScopeProject, ProjectRoot: projectRoot, DesiredMode: models.VisibilityModeOff}
	projectOther := models.PolicyRule{EntityID: "e3", HarnessID: models.HarnessCodex, Scope: models.PolicyScopeProject, ProjectRoot: projectRoot, DesiredMode: models.VisibilityModeAuto}
	if err := store.SavePoliciesBulk(ctx, []models.PolicyRule{global, projectOld, projectOther}); err != nil {
		t.Fatalf("SavePoliciesBulk failed: %v", err)
	}

	replacement := models.PolicyRule{EntityID: "e2", HarnessID: models.HarnessCodex, Scope: models.PolicyScopeProject, ProjectRoot: projectRoot, DesiredMode: models.VisibilityModeManual}
	removed, err := store.ReplacePolicies(ctx, sqlite.PolicySelection{Scope: models.PolicyScopeProject, ProjectRoot: projectRoot}, []models.PolicyRule{replacement})
	if err != nil {
		t.Fatalf("ReplacePolicies failed: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("expected 2 removed rules, got %d: %v", len(removed), removed)
	}
	rules, err := store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("expected global rule + replacement to survive, got %v", rules)
	}

	removed, err = store.ReplacePolicies(ctx, sqlite.PolicySelection{All: true}, nil)
	if err != nil {
		t.Fatalf("ReplacePolicies(all) failed: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("expected 2 removed rules, got %d", len(removed))
	}
	if rules, err = store.GetPolicies(ctx); err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != 0 {
		t.Fatalf("expected an empty policy table, got %v", rules)
	}
}

// TestApplyProfileRejectsAmbiguousLegacyProfile covers h6: a legacy profile stored before
// the projectRoot field existed whose entries span projects must not be applied as a
// global profile, because that would delete unrelated rules.
func TestApplyProfileRejectsAmbiguousLegacyProfile(t *testing.T) {
	catalogUseCase, homeDir, cleanup := newTestUseCase(t)
	defer cleanup()
	ctx := context.Background()

	snapshot, err := catalogUseCase.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	var demo models.Entity
	for _, candidate := range snapshot.Entities {
		if candidate.CanonicalName == "demo-skill" {
			demo = candidate
			break
		}
	}
	if demo.ID == "" {
		t.Fatalf("expected demo-skill in the catalog")
	}
	projectRoot := filepath.Join(homeDir, "work", "demo")
	if err := os.MkdirAll(projectRoot, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	for _, input := range []models.SetPolicyIn{
		{EntityID: demo.ID, HarnessID: models.HarnessPi, Scope: models.PolicyScopeGlobal, Mode: models.VisibilityModeManual},
		{EntityID: demo.ID, HarnessID: models.HarnessCodex, Scope: models.PolicyScopeProject, ProjectRoot: projectRoot, Mode: models.VisibilityModeOff},
	} {
		if _, err := catalogUseCase.SetPolicy(ctx, input); err != nil {
			t.Fatalf("SetPolicy(%+v) failed: %v", input, err)
		}
	}
	profile, err := catalogUseCase.CreateProfile(ctx, models.CreateProfileIn{Name: "legacy-mixed"})
	if err != nil {
		t.Fatalf("CreateProfile failed: %v", err)
	}
	if profile.ProjectRoot != "" {
		t.Fatalf("precondition: a mixed profile must be stored without a project root, got %q", profile.ProjectRoot)
	}

	if _, err := catalogUseCase.ApplyProfile(ctx, profile.ID); !errors.Is(err, models.ErrInvalidInput) {
		t.Fatalf("ApplyProfile on a mixed legacy profile must fail with ErrInvalidInput, got %v", err)
	}
	rules, err := catalogUseCase.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		t.Fatalf("GetPolicies failed: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("expected the two stored rules to survive the rejected apply, got %v", rules)
	}
}
