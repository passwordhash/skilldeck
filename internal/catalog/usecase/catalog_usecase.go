package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

const sessionLookbackDays = 30

type CatalogUseCase struct {
	dependencies Dependencies
	mutex        sync.RWMutex
	anomalies    []models.DoctorIssue
	projects     []models.ProjectSummary
}

func NewCatalogUseCase(dependencies Dependencies) *CatalogUseCase {
	if dependencies.ConfigStore == nil {
		dependencies.ConfigStore = fileJevConfigStore{}
	}
	return &CatalogUseCase{
		dependencies: dependencies,
	}
}

func (u *CatalogUseCase) Scan(ctx context.Context) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}
	if u.dependencies.Scanner == nil || u.dependencies.Store == nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", models.ErrInvalidInput)
	}

	scanResult, err := u.dependencies.Scanner.Scan(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}

	sessionStats := make(map[string]models.SessionUsageStat)
	if u.dependencies.SessionIndexer != nil {
		cachedSessions, sessionErr := u.dependencies.Store.GetSessionFiles(ctx)
		if sessionErr != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", sessionErr)
		}
		since := time.Now().UTC().Add(-sessionLookbackDays * 24 * time.Hour)
		indexed, indexErr := u.dependencies.SessionIndexer.IndexSessions(ctx, cachedSessions, since)
		if indexErr != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", indexErr)
		}
		if len(indexed.Records) > 0 {
			if saveErr := u.dependencies.Store.SaveSessionFiles(ctx, indexed.Records); saveErr != nil {
				return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", saveErr)
			}
		}
		sessionStats = indexed.Stats
	}

	descriptors := u.harnessDescriptors()
	entities := make([]models.Entity, len(scanResult.Entities))
	for index, entity := range scanResult.Entities {
		if stat, ok := sessionStats[entity.CanonicalName]; ok {
			entity.Activations30d = stat.TotalRuns30d
			entity.LastActivatedAt = stat.LastActivatedAt
		}
		entity.Compatibility = domain.EvaluateCompatibility(entity, descriptors)
		entities[index] = entity
	}

	overrides, err := u.dependencies.Store.GetEdgeOverrides(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}
	astEdges := domain.BuildASTEdges(entities, overrides)

	replaceErr := u.dependencies.Store.ReplaceCatalogSnapshot(ctx, sqlite.ReplaceCatalogParams{
		Sources:  scanResult.Sources,
		Entities: entities,
		Mounts:   scanResult.Mounts,
		ASTEdges: astEdges,
	})
	if replaceErr != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", replaceErr)
	}

	u.mutex.Lock()
	u.anomalies = scanResult.Anomalies
	u.projects = scanResult.Projects
	u.mutex.Unlock()

	jevConfig, configErr := u.dependencies.ConfigStore.LoadConfig(ctx, u.dependencies.ConfigPath)
	if configErr == nil && jevConfig.AutoAnalyzeOnScan && jevConfig.APIKey != "" && u.dependencies.JevClient != nil {
		_, _ = u.AnalyzeJev(ctx)
	}

	snapshot, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}
	return snapshot, nil
}

func (u *CatalogUseCase) GetSnapshot(ctx context.Context, projectRoot string) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("GetSnapshot: %w", err)
	}
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("GetSnapshot: %w", err)
	}
	if len(catalog.Entities) == 0 && len(catalog.Sources) == 0 && u.dependencies.Scanner != nil {
		if _, scanErr := u.Scan(ctx); scanErr != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("GetSnapshot: %w", scanErr)
		}
	}
	snapshot, err := u.buildSnapshot(ctx, projectRoot)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("GetSnapshot: %w", err)
	}
	return snapshot, nil
}

func (u *CatalogUseCase) GetEntityContent(ctx context.Context, entityID string) (models.EntityContentDetail, error) {
	if err := ctx.Err(); err != nil {
		return models.EntityContentDetail{}, fmt.Errorf("GetEntityContent: %w", err)
	}
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.EntityContentDetail{}, fmt.Errorf("GetEntityContent: %w", err)
	}
	entity, err := findEntityByID(catalog.Entities, entityID)
	if err != nil {
		return models.EntityContentDetail{}, fmt.Errorf("GetEntityContent: %w", err)
	}

	contentPath := entity.CanonicalPath
	if info, statErr := os.Stat(contentPath); statErr == nil && info.IsDir() {
		contentPath = filepath.Join(contentPath, "SKILL.md")
	}
	rawBytes, err := os.ReadFile(contentPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return models.EntityContentDetail{}, fmt.Errorf("GetEntityContent: %w", err)
	}
	rawContent := string(rawBytes)

	driftDiff := computeEntityDriftDiff(entity, rawContent)
	return models.EntityContentDetail{
		EntityID:       entity.ID,
		CanonicalPath:  entity.CanonicalPath,
		RawContent:     rawContent,
		Blocks:         entity.Blocks,
		DriftDiff:      driftDiff,
		WorktreeDeltas: entity.WorktreeDeltas,
	}, nil
}

func (u *CatalogUseCase) buildSnapshot(ctx context.Context, projectRoot string) (models.CatalogSnapshot, error) {
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	policies, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	overrides, err := u.dependencies.Store.GetEdgeOverrides(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	profiles, err := u.dependencies.Store.GetProfiles(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	collisions, err := u.dependencies.Store.GetJevCollisions(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}

	descriptors := u.harnessDescriptors()
	policiesByEntity := groupPoliciesByEntity(policies)
	entities := make([]models.Entity, len(catalog.Entities))
	for index, entity := range catalog.Entities {
		entity.Policies = policiesByEntity[entity.ID]
		if len(entity.Compatibility) == 0 && len(descriptors) > 0 {
			entity.Compatibility = domain.EvaluateCompatibility(entity, descriptors)
		}
		entities[index] = entity
	}

	allEdges := append([]models.GraphEdge(nil), catalog.Edges...)
	allEdges = append(allEdges, buildCollisionEdges(entities, collisions)...)
	edges := applyEdgeOverrides(allEdges, overrides)
	brokenResult := domain.DetectBrokenEdges(domain.DetectBrokenEdgesParams{
		Entities:    entities,
		Edges:       edges,
		Policies:    policies,
		Harnesses:   descriptors,
		ProjectRoot: projectRoot,
	})

	brokenEntityIDs := make(map[string]bool)
	for _, issue := range brokenResult.Issues {
		if issue.EntityID != "" {
			brokenEntityIDs[issue.EntityID] = true
		}
	}
	for index := range entities {
		entities[index].HasBrokenDeps = brokenEntityIDs[entities[index].ID]
	}

	u.mutex.RLock()
	rawAnomalies := append([]models.DoctorIssue(nil), u.anomalies...)
	projects := append([]models.ProjectSummary(nil), u.projects...)
	u.mutex.RUnlock()

	doctorSummary := domain.DiagnoseCatalog(domain.DiagnoseParams{
		Entities:     entities,
		Mounts:       catalog.Mounts,
		Edges:        brokenResult.Edges,
		Policies:     policies,
		Collisions:   collisions,
		Harnesses:    descriptors,
		RawAnomalies: rawAnomalies,
		ProjectRoot:  projectRoot,
	})
	enrichSplitBrainDiffs(&doctorSummary)
	doctorSummary.Issues = nonNilSlice(doctorSummary.Issues)

	jevStatus, err := u.buildJevStatus(ctx, entities)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}

	return models.CatalogSnapshot{
		Harnesses:     nonNilSlice(descriptors),
		Sources:       nonNilSlice(catalog.Sources),
		Projects:      nonNilSlice(projects),
		Entities:      nonNilSlice(entities),
		Edges:         nonNilSlice(brokenResult.Edges),
		DoctorSummary: doctorSummary,
		JevStatus:     jevStatus,
		Profiles:      nonNilSlice(profiles),
		GeneratedAt:   time.Now().UTC(),
	}, nil
}

func (u *CatalogUseCase) harnessDescriptors() []models.HarnessDescriptor {
	if u.dependencies.Registry == nil {
		return []models.HarnessDescriptor{}
	}
	return normalizeHarnessDescriptors(u.dependencies.Registry.Descriptors())
}

func normalizeHarnessDescriptors(descriptors []models.HarnessDescriptor) []models.HarnessDescriptor {
	normalized := make([]models.HarnessDescriptor, len(descriptors))
	for index, descriptor := range descriptors {
		descriptor.SupportedKinds = nonNilSlice(descriptor.SupportedKinds)
		modes := make(map[models.EntityKind][]models.VisibilityMode, len(descriptor.SupportedModes))
		for kind, kindModes := range descriptor.SupportedModes {
			modes[kind] = nonNilSlice(kindModes)
		}
		descriptor.SupportedModes = modes
		normalized[index] = descriptor
	}
	return normalized
}

func buildCollisionEdges(entities []models.Entity, collisions []models.JevCollisionRecord) []models.GraphEdge {
	if len(collisions) == 0 {
		return nil
	}
	entityByID := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		entityByID[entity.ID] = entity
	}
	edges := make([]models.GraphEdge, 0, len(collisions))
	for _, collision := range collisions {
		if collision.Probability < 0.65 {
			continue
		}
		entityA, existsA := entityByID[collision.EntityAID]
		entityB, existsB := entityByID[collision.EntityBID]
		if !existsA || !existsB {
			continue
		}
		edges = append(edges, models.GraphEdge{
			ID:           fmt.Sprintf("jev:conflicts_with:%s", collision.PairKey),
			FromEntityID: entityA.ID,
			TargetSlug:   entityB.CanonicalName,
			ToEntityID:   entityB.ID,
			EdgeKind:     models.EdgeKindConflictsWith,
			Origin:       models.EdgeOriginJev,
			Probability:  collision.Probability,
		})
	}
	return edges
}

func findEntityByID(entities []models.Entity, entityID string) (models.Entity, error) {
	for _, entity := range entities {
		if entity.ID == entityID {
			return entity, nil
		}
	}
	return models.Entity{}, fmt.Errorf("findEntityByID: %w: %s", models.ErrNotFound, entityID)
}

func findEntityBySlug(entities []models.Entity, slug string) (models.Entity, error) {
	for _, entity := range entities {
		if entity.CanonicalName == slug {
			return entity, nil
		}
	}
	return models.Entity{}, fmt.Errorf("findEntityBySlug: %w: %s", models.ErrNotFound, slug)
}

func groupPoliciesByEntity(policies []models.PolicyRule) map[string][]models.PolicyRule {
	grouped := make(map[string][]models.PolicyRule)
	for _, policy := range policies {
		grouped[policy.EntityID] = append(grouped[policy.EntityID], policy)
	}
	return grouped
}

func applyEdgeOverrides(edges []models.GraphEdge, overrides []models.EdgeOverride) []models.GraphEdge {
	if len(overrides) == 0 {
		return edges
	}
	type overrideKey struct {
		fromEntityID string
		targetSlug   string
		edgeKind     models.EdgeKind
	}
	byKey := make(map[overrideKey]models.EdgeVerdict, len(overrides))
	for _, override := range overrides {
		key := overrideKey{
			fromEntityID: override.FromEntityID,
			targetSlug:   override.TargetSlug,
			edgeKind:     override.EdgeKind,
		}
		byKey[key] = override.Verdict
	}
	updated := make([]models.GraphEdge, len(edges))
	for index, edge := range edges {
		key := overrideKey{
			fromEntityID: edge.FromEntityID,
			targetSlug:   edge.TargetSlug,
			edgeKind:     edge.EdgeKind,
		}
		if verdict, ok := byKey[key]; ok {
			edge.Verdict = verdict
		}
		updated[index] = edge
	}
	return updated
}

func computeEntityDriftDiff(entity models.Entity, canonicalContent string) string {
	for _, mount := range entity.Mounts {
		if mount.IsSymlink || mount.MountSHA256 == "" || mount.MountSHA256 == entity.ContentSHA256 {
			continue
		}
		targetPath := mount.MountPath
		if info, statErr := os.Stat(targetPath); statErr == nil && info.IsDir() {
			targetPath = filepath.Join(targetPath, "SKILL.md")
		}
		mountBytes, err := os.ReadFile(targetPath)
		if err == nil {
			return domain.UnifiedLineDiff(entity.CanonicalPath, canonicalContent, targetPath, string(mountBytes))
		}
	}
	return ""
}

func nonNilSlice[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
