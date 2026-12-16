package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

const sessionLookbackDays = 30

type CatalogUseCase struct {
	deps      Dependencies
	mu        sync.RWMutex
	anomalies []models.DoctorIssue
	projects  []models.ProjectSummary
}

type syncTarget struct {
	harnessID   models.HarnessID
	projectRoot string
}

type profileEntryKey struct {
	canonicalName string
	entityKind    models.EntityKind
	projectRoot   string
}

type cachedJevPayload struct {
	DomainTag           string             `json:"domainTag"`
	ManualRecommendProb float64            `json:"manualRecommendProb"`
	Edges               []models.GraphEdge `json:"edges"`
}

func NewCatalogUseCase(deps Dependencies) *CatalogUseCase {
	return &CatalogUseCase{
		deps: deps,
	}
}

func (u *CatalogUseCase) Scan(ctx context.Context) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}
	if u.deps.Scanner == nil || u.deps.Store == nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", models.ErrInvalidInput)
	}

	scanResult, err := u.deps.Scanner.Scan(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}

	sessionStats := make(map[string]models.SessionUsageStat)
	if u.deps.SessionIndexer != nil {
		cachedSessions, sessErr := u.deps.Store.GetSessionFiles(ctx)
		if sessErr != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", sessErr)
		}
		since := time.Now().UTC().Add(-sessionLookbackDays * 24 * time.Hour)
		indexed, indexErr := u.deps.SessionIndexer.IndexSessions(ctx, cachedSessions, since)
		if indexErr != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", indexErr)
		}
		if len(indexed.Records) > 0 {
			if saveErr := u.deps.Store.SaveSessionFiles(ctx, indexed.Records); saveErr != nil {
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

	overrides, err := u.deps.Store.GetEdgeOverrides(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", err)
	}
	astEdges := domain.BuildASTEdges(entities, overrides)

	replaceErr := u.deps.Store.ReplaceCatalogSnapshot(ctx, sqlite.ReplaceCatalogParams{
		Sources:  scanResult.Sources,
		Entities: entities,
		Mounts:   scanResult.Mounts,
		ASTEdges: astEdges,
	})
	if replaceErr != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("Scan: %w", replaceErr)
	}

	u.mu.Lock()
	u.anomalies = scanResult.Anomalies
	u.projects = scanResult.Projects
	u.mu.Unlock()

	jevCfg, cfgErr := jev.LoadConfig(ctx, u.deps.ConfigPath)
	if cfgErr == nil && jevCfg.AutoAnalyzeOnScan && jevCfg.APIKey != "" && u.deps.JevClient != nil {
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
	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("GetSnapshot: %w", err)
	}
	if len(catalog.Entities) == 0 && len(catalog.Sources) == 0 && u.deps.Scanner != nil {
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
	catalog, err := u.deps.Store.LoadCatalog(ctx)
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

func (u *CatalogUseCase) SetPolicy(ctx context.Context, input models.SetPolicyIn) (models.SetPolicyOut, error) {
	if err := ctx.Err(); err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	rule, err := u.validatePolicyInput(catalog.Entities, input)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	if err := u.deps.Store.SavePolicy(ctx, rule); err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}

	targets := []syncTarget{{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot}}
	if err := u.syncHarnessTargets(ctx, catalog.Entities, targets); err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}

	brokenIssues, err := u.detectBrokenForCurrentPolicies(ctx, catalog, rule.ProjectRoot)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	return models.SetPolicyOut{
		Rule:         rule,
		BrokenIssues: brokenIssues,
	}, nil
}

func (u *CatalogUseCase) SetPoliciesBulk(ctx context.Context, input models.BulkPolicyIn) ([]models.SetPolicyOut, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("SetPoliciesBulk: %w", err)
	}
	if len(input.Items) == 0 {
		return []models.SetPolicyOut{}, nil
	}
	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return nil, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	rules := make([]models.PolicyRule, 0, len(input.Items))
	targetSet := make(map[syncTarget]struct{}, len(input.Items))
	targets := make([]syncTarget, 0, len(input.Items))
	for _, item := range input.Items {
		rule, valErr := u.validatePolicyInput(catalog.Entities, item)
		if valErr != nil {
			return nil, fmt.Errorf("SetPoliciesBulk: %w", valErr)
		}
		rules = append(rules, rule)
		target := syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot}
		if _, seen := targetSet[target]; !seen {
			targetSet[target] = struct{}{}
			targets = append(targets, target)
		}
	}

	if err := u.deps.Store.SavePoliciesBulk(ctx, rules); err != nil {
		return nil, fmt.Errorf("SetPoliciesBulk: %w", err)
	}
	if err := u.syncHarnessTargets(ctx, catalog.Entities, targets); err != nil {
		return nil, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	brokenIssues, err := u.detectBrokenForCurrentPolicies(ctx, catalog, "")
	if err != nil {
		return nil, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	results := make([]models.SetPolicyOut, 0, len(rules))
	for index, rule := range rules {
		out := models.SetPolicyOut{Rule: rule}
		if index == 0 {
			out.BrokenIssues = brokenIssues
		}
		results = append(results, out)
	}
	return results, nil
}

func (u *CatalogUseCase) ListProfiles(ctx context.Context) ([]models.Profile, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ListProfiles: %w", err)
	}
	profiles, err := u.deps.Store.GetProfiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("ListProfiles: %w", err)
	}
	if profiles == nil {
		return []models.Profile{}, nil
	}
	return profiles, nil
}

func (u *CatalogUseCase) CreateProfile(ctx context.Context, input models.CreateProfileIn) (models.Profile, error) {
	if err := ctx.Err(); err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w: name is required", models.ErrInvalidInput)
	}

	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}

	entityByID := make(map[string]models.Entity, len(catalog.Entities))
	for _, entity := range catalog.Entities {
		entityByID[entity.ID] = entity
	}

	entries := make([]models.ProfileEntry, 0, len(policies))
	for _, policy := range policies {
		if input.ProjectRoot != "" && policy.ProjectRoot != "" && policy.ProjectRoot != input.ProjectRoot {
			continue
		}
		entity, exists := entityByID[policy.EntityID]
		if !exists {
			continue
		}
		entries = append(entries, models.ProfileEntry{
			CanonicalName: entity.CanonicalName,
			EntityKind:    entity.Kind,
			HarnessID:     policy.HarnessID,
			Scope:         policy.Scope,
			ProjectRoot:   policy.ProjectRoot,
			Mode:          policy.DesiredMode,
		})
	}

	now := time.Now().UTC()
	profile := models.Profile{
		ID:          uuid.NewString(),
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		Entries:     entries,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := u.deps.Store.SaveProfile(ctx, profile); err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	return profile, nil
}

func (u *CatalogUseCase) ApplyProfile(ctx context.Context, profileID string) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	profiles, err := u.deps.Store.GetProfiles(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	profile, err := findProfileByIDOrName(profiles, profileID)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}

	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}

	entityIndex := buildProfileEntityIndex(catalog.Entities)
	now := time.Now().UTC()
	rules := make([]models.PolicyRule, 0, len(profile.Entries))
	targetSet := make(map[syncTarget]struct{})
	targets := make([]syncTarget, 0)

	for _, entry := range profile.Entries {
		entityID, lookupErr := lookupProfileEntityID(entityIndex, entry)
		if lookupErr != nil {
			continue
		}
		rules = append(rules, models.PolicyRule{
			EntityID:    entityID,
			HarnessID:   entry.HarnessID,
			Scope:       entry.Scope,
			ProjectRoot: entry.ProjectRoot,
			DesiredMode: entry.Mode,
			UpdatedAt:   now,
		})
		target := syncTarget{harnessID: entry.HarnessID, projectRoot: entry.ProjectRoot}
		if _, seen := targetSet[target]; !seen {
			targetSet[target] = struct{}{}
			targets = append(targets, target)
		}
	}

	if len(rules) > 0 {
		if err := u.deps.Store.SavePoliciesBulk(ctx, rules); err != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
		}
		if err := u.syncHarnessTargets(ctx, catalog.Entities, targets); err != nil {
			return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
		}
	}

	snapshot, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	return snapshot, nil
}

func (u *CatalogUseCase) DeleteProfile(ctx context.Context, profileID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("DeleteProfile: %w", err)
	}
	if strings.TrimSpace(profileID) == "" {
		return fmt.Errorf("DeleteProfile: %w", models.ErrInvalidInput)
	}
	if err := u.deps.Store.DeleteProfile(ctx, profileID); err != nil {
		return fmt.Errorf("DeleteProfile: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) GetContextPreview(
	ctx context.Context,
	harnessID models.HarnessID,
	projectRoot string,
) (models.ContextPreview, error) {
	if err := ctx.Err(); err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}
	if u.deps.Registry == nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", models.ErrNotFound)
	}
	adapter, err := u.deps.Registry.Get(harnessID)
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}

	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}
	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}

	contextView, err := adapter.ResolveContext(ctx, harnesses.ResolveContextParams{
		ProjectRoot: projectRoot,
		Entities:    catalog.Entities,
		Policies:    policies,
	})
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}

	layers := buildContextStackLayers(contextView.InstructionFiles, projectRoot)
	return domain.BuildContextPreview(domain.ContextPreviewParams{
		Harness:     adapter.Descriptor(),
		ProjectRoot: projectRoot,
		Layers:      layers,
		Entities:    catalog.Entities,
		Policies:    policies,
	}), nil
}

func (u *CatalogUseCase) AnalyzeJev(ctx context.Context) (models.JevAnalysisSummary, error) {
	if err := ctx.Err(); err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}
	config, err := jev.LoadConfig(ctx, u.deps.ConfigPath)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}
	if strings.TrimSpace(config.APIKey) == "" {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", models.ErrJevNotConfigured)
	}
	if u.deps.JevClient == nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", models.ErrJevNotConfigured)
	}

	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}

	analyzable := filterAnalyzableEntities(catalog.Entities)
	catalogHash := jev.ComputeCatalogHash(analyzable)

	var summary models.JevAnalysisSummary
	uncachedInputs := make([]jev.EntityAnalysisInput, 0, len(analyzable))
	for _, entity := range analyzable {
		cached, cacheErr := u.deps.Store.GetJevCache(ctx, entity.ContentSHA256, catalogHash)
		if cacheErr != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", cacheErr)
		}
		if cached != nil {
			summary.CachedEntities++
			var payload cachedJevPayload
			if unmarshalErr := json.Unmarshal([]byte(cached.ResponseJSON), &payload); unmarshalErr == nil {
				upsertErr := u.deps.Store.UpsertJevEntityResult(ctx, sqlite.UpsertJevEntityResultParams{
					EntityID:     entity.ID,
					SourceSHA256: entity.ContentSHA256,
					DomainTag:    payload.DomainTag,
					ManualProb:   payload.ManualRecommendProb,
					JevEdges:     payload.Edges,
				})
				if upsertErr != nil {
					return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", upsertErr)
				}
			}
			continue
		}
		uncachedInputs = append(uncachedInputs, jev.EntityAnalysisInput{
			Entity:     entity,
			Candidates: analyzable,
		})
	}

	if len(uncachedInputs) > 0 {
		results, batchErr := u.deps.JevClient.AnalyzeEntitiesBatch(ctx, config, uncachedInputs)
		if batchErr != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", batchErr)
		}
		for _, result := range results {
			summary.AnalyzedEntities++
			summary.DiscoveredEdges += len(result.Edges)
			summary.InputTokens += result.InputTokens
			summary.EstimatedCostUSD += result.CostUSD

			payloadBytes, marshalErr := json.Marshal(cachedJevPayload{
				DomainTag:           result.DomainTag,
				ManualRecommendProb: result.ManualRecommendProb,
				Edges:               result.Edges,
			})
			if marshalErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", marshalErr)
			}
			saveCacheErr := u.deps.Store.SaveJevCache(ctx, models.JevCacheEntry{
				ContentSHA256: result.ContentSHA256,
				CatalogHash:   catalogHash,
				Model:         config.Model,
				ResponseJSON:  string(payloadBytes),
				AnalyzedAt:    time.Now().UTC(),
			})
			if saveCacheErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", saveCacheErr)
			}
			upsertErr := u.deps.Store.UpsertJevEntityResult(ctx, sqlite.UpsertJevEntityResultParams{
				EntityID:     result.EntityID,
				SourceSHA256: result.ContentSHA256,
				DomainTag:    result.DomainTag,
				ManualProb:   result.ManualRecommendProb,
				JevEdges:     result.Edges,
			})
			if upsertErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", upsertErr)
			}
		}
	}

	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}
	autoSkills := filterActiveAutoSkills(analyzable, policies)
	if len(autoSkills) > 1 {
		collisionResult, collErr := u.deps.JevClient.AnalyzeCollisions(ctx, config, autoSkills)
		if collErr != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", collErr)
		}
		if err := u.deps.Store.ReplaceJevCollisions(ctx, collisionResult.Records); err != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
		}
		summary.CollisionsFound = len(collisionResult.Records)
		summary.InputTokens += collisionResult.InputTokens
		summary.EstimatedCostUSD += collisionResult.CostUSD
	}

	return summary, nil
}

func (u *CatalogUseCase) SaveEdgeOverride(ctx context.Context, input models.EdgeOverride) (models.EdgeOverride, error) {
	if err := ctx.Err(); err != nil {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	if strings.TrimSpace(input.FromEntityID) == "" || strings.TrimSpace(input.TargetSlug) == "" {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", models.ErrInvalidInput)
	}
	if _, err := models.ParseEdgeKind(string(input.EdgeKind)); err != nil {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	if _, err := models.ParseEdgeVerdict(string(input.Verdict)); err != nil {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	input.UpdatedAt = time.Now().UTC()
	if err := u.deps.Store.SaveEdgeOverride(ctx, input); err != nil {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	return input, nil
}

func (u *CatalogUseCase) GetJevSettings(ctx context.Context) (models.JevStatus, error) {
	if err := ctx.Err(); err != nil {
		return models.JevStatus{}, fmt.Errorf("GetJevSettings: %w", err)
	}
	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("GetJevSettings: %w", err)
	}
	status, err := u.buildJevStatus(ctx, catalog.Entities)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("GetJevSettings: %w", err)
	}
	return status, nil
}

func (u *CatalogUseCase) UpdateJevSettings(ctx context.Context, config models.JevConfig) (models.JevStatus, error) {
	if err := ctx.Err(); err != nil {
		return models.JevStatus{}, fmt.Errorf("UpdateJevSettings: %w", err)
	}
	existing, err := jev.LoadConfig(ctx, u.deps.ConfigPath)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("UpdateJevSettings: %w", err)
	}
	if config.Provider != "" {
		if _, parseErr := models.ParseJevProvider(string(config.Provider)); parseErr != nil {
			return models.JevStatus{}, fmt.Errorf("UpdateJevSettings: %w", parseErr)
		}
	}
	if strings.TrimSpace(config.APIKey) == "" {
		config.APIKey = existing.APIKey
	}
	if err := jev.SaveConfig(ctx, u.deps.ConfigPath, config); err != nil {
		return models.JevStatus{}, fmt.Errorf("UpdateJevSettings: %w", err)
	}
	return u.GetJevSettings(ctx)
}

func (u *CatalogUseCase) FixDoctorIssue(ctx context.Context, input models.DoctorFixIn) (models.DoctorSummary, error) {
	if err := ctx.Err(); err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	action, err := models.ParseFixAction(string(input.Action))
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}

	snapshot, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	issue, err := findDoctorIssueByID(snapshot.DoctorSummary.Issues, input.IssueID)
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}

	if err := u.applyDoctorFix(ctx, snapshot, issue, action); err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}

	if u.deps.Scanner != nil {
		updated, scanErr := u.Scan(ctx)
		if scanErr != nil {
			return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", scanErr)
		}
		return updated.DoctorSummary, nil
	}

	updated, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	return updated.DoctorSummary, nil
}

func (u *CatalogUseCase) ListBackups(ctx context.Context) ([]models.BackupRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ListBackups: %w", err)
	}
	backups, err := u.deps.Store.GetBackups(ctx)
	if err != nil {
		return nil, fmt.Errorf("ListBackups: %w", err)
	}
	if backups == nil {
		return []models.BackupRecord{}, nil
	}
	return backups, nil
}

func (u *CatalogUseCase) RestoreBackup(ctx context.Context, backupID string) (models.BackupRecord, error) {
	if err := ctx.Err(); err != nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	if u.deps.BackupManager == nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", models.ErrInvalidInput)
	}
	backups, err := u.deps.Store.GetBackups(ctx)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	record, err := findBackupByID(backups, backupID)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", err)
	}

	if err := u.deps.BackupManager.RestoreBackup(ctx, record); err != nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	now := time.Now().UTC()
	if err := u.deps.Store.MarkBackupRestored(ctx, record.ID, now); err != nil {
		return models.BackupRecord{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	record.RestoredAt = new(now)

	if u.deps.Scanner != nil {
		_, _ = u.Scan(ctx)
	}
	return record, nil
}

func (u *CatalogUseCase) buildSnapshot(ctx context.Context, projectRoot string) (models.CatalogSnapshot, error) {
	catalog, err := u.deps.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	overrides, err := u.deps.Store.GetEdgeOverrides(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	profiles, err := u.deps.Store.GetProfiles(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}
	collisions, err := u.deps.Store.GetJevCollisions(ctx)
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

	edges := applyEdgeOverrides(catalog.Edges, overrides)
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

	u.mu.RLock()
	rawAnomalies := append([]models.DoctorIssue(nil), u.anomalies...)
	projects := append([]models.ProjectSummary(nil), u.projects...)
	u.mu.RUnlock()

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

	jevStatus, err := u.buildJevStatus(ctx, entities)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("buildSnapshot: %w", err)
	}

	return models.CatalogSnapshot{
		Harnesses:     descriptors,
		Sources:       nonNilSources(catalog.Sources),
		Projects:      nonNilProjects(projects),
		Entities:      nonNilEntities(entities),
		Edges:         nonNilEdges(brokenResult.Edges),
		DoctorSummary: doctorSummary,
		JevStatus:     jevStatus,
		Profiles:      nonNilProfiles(profiles),
		GeneratedAt:   time.Now().UTC(),
	}, nil
}

func (u *CatalogUseCase) buildJevStatus(ctx context.Context, entities []models.Entity) (models.JevStatus, error) {
	config, err := jev.LoadConfig(ctx, u.deps.ConfigPath)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}
	cacheStats, err := u.deps.Store.CountJevCache(ctx)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}
	collisions, err := u.deps.Store.GetJevCollisions(ctx)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}

	analyzableCount := len(filterAnalyzableEntities(entities))
	unindexed := max(analyzableCount-cacheStats.Count, 0)

	return models.JevStatus{
		Configured:        strings.TrimSpace(config.APIKey) != "",
		Provider:          config.Provider,
		MaskedKey:         config.MaskedKey,
		Model:             config.Model,
		AutoAnalyzeOnScan: config.AutoAnalyzeOnScan,
		CachedCount:       cacheStats.Count,
		UnindexedCount:    unindexed,
		CollisionCount:    len(collisions),
		LastAnalyzedAt:    cacheStats.LastAnalyzedAt,
	}, nil
}

func (u *CatalogUseCase) validatePolicyInput(entities []models.Entity, input models.SetPolicyIn) (models.PolicyRule, error) {
	mode, err := models.ParseVisibilityMode(string(input.Mode))
	if err != nil {
		return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", err)
	}
	scope := input.Scope
	if scope == "" {
		scope = models.PolicyScopeGlobal
	}
	if _, err := models.ParsePolicyScope(string(scope)); err != nil {
		return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", err)
	}
	entity, err := findEntityByID(entities, input.EntityID)
	if err != nil {
		return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", err)
	}
	if u.deps.Registry != nil {
		adapter, regErr := u.deps.Registry.Get(input.HarnessID)
		if regErr != nil {
			return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", regErr)
		}
		if !harnessSupportsMode(adapter.Descriptor(), entity.Kind, mode) {
			return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", models.ErrUnsupportedMode)
		}
	}
	return models.PolicyRule{
		EntityID:    entity.ID,
		HarnessID:   input.HarnessID,
		Scope:       scope,
		ProjectRoot: input.ProjectRoot,
		DesiredMode: mode,
		UpdatedAt:   time.Now().UTC(),
	}, nil
}

func (u *CatalogUseCase) syncHarnessTargets(
	ctx context.Context,
	entities []models.Entity,
	targets []syncTarget,
) error {
	if u.deps.Registry == nil || len(targets) == 0 {
		return nil
	}
	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return fmt.Errorf("syncHarnessTargets: %w", err)
	}
	entityByID := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		entityByID[entity.ID] = entity
	}

	for _, target := range targets {
		adapter, regErr := u.deps.Registry.Get(target.harnessID)
		if regErr != nil {
			continue
		}
		items := make([]harnesses.SyncPolicyItem, 0)
		for _, policy := range policies {
			if policy.HarnessID != target.harnessID {
				continue
			}
			if target.projectRoot != "" && policy.ProjectRoot != "" && policy.ProjectRoot != target.projectRoot {
				continue
			}
			entity, exists := entityByID[policy.EntityID]
			if !exists {
				continue
			}
			items = append(items, harnesses.SyncPolicyItem{
				Entity:      entity,
				Scope:       policy.Scope,
				ProjectRoot: policy.ProjectRoot,
				Mode:        policy.DesiredMode,
			})
		}
		syncErr := adapter.SyncPolicies(ctx, harnesses.SyncPoliciesParams{
			Items:          items,
			ProjectRoot:    target.projectRoot,
			ProjectionRoot: u.deps.ProjectionRoot,
		})
		if syncErr != nil {
			return fmt.Errorf("syncHarnessTargets: %w", syncErr)
		}
	}
	return nil
}

func (u *CatalogUseCase) detectBrokenForCurrentPolicies(
	ctx context.Context,
	catalog sqlite.CatalogData,
	projectRoot string,
) ([]models.DoctorIssue, error) {
	policies, err := u.deps.Store.GetPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("detectBrokenForCurrentPolicies: %w", err)
	}
	overrides, err := u.deps.Store.GetEdgeOverrides(ctx)
	if err != nil {
		return nil, fmt.Errorf("detectBrokenForCurrentPolicies: %w", err)
	}
	edges := applyEdgeOverrides(catalog.Edges, overrides)
	result := domain.DetectBrokenEdges(domain.DetectBrokenEdgesParams{
		Entities:    catalog.Entities,
		Edges:       edges,
		Policies:    policies,
		Harnesses:   u.harnessDescriptors(),
		ProjectRoot: projectRoot,
	})
	if result.Issues == nil {
		return []models.DoctorIssue{}, nil
	}
	return result.Issues, nil
}

func (u *CatalogUseCase) applyDoctorFix(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
	action models.FixAction,
) error {
	switch action {
	case models.FixActionSetManual:
		return u.fixSetManual(ctx, snapshot, issue)
	case models.FixActionEnableDependency:
		return u.fixEnableDependency(ctx, snapshot, issue)
	case models.FixActionRemoveBrokenLink:
		return u.fixRemovePathWithBackup(ctx, issue, "Remove broken symlink")
	case models.FixActionRelinkToCanonical:
		return u.fixRelinkToCanonical(ctx, issue)
	case models.FixActionDedupMount:
		return u.fixRemovePathWithBackup(ctx, issue, "Remove duplicate mount")
	default:
		return fmt.Errorf("applyDoctorFix: %w", models.ErrInvalidInput)
	}
}

func (u *CatalogUseCase) fixSetManual(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
) error {
	entity, err := findEntityByID(snapshot.Entities, issue.EntityID)
	if err != nil {
		return fmt.Errorf("fixSetManual: %w", err)
	}
	items := make([]models.SetPolicyIn, 0)
	for _, descriptor := range snapshot.Harnesses {
		if !harnessSupportsMode(descriptor, entity.Kind, models.VisibilityModeManual) {
			continue
		}
		items = append(items, models.SetPolicyIn{
			EntityID:  entity.ID,
			HarnessID: descriptor.ID,
			Scope:     models.PolicyScopeGlobal,
			Mode:      models.VisibilityModeManual,
		})
	}
	if len(items) == 0 {
		return nil
	}
	_, err = u.SetPoliciesBulk(ctx, models.BulkPolicyIn{Items: items})
	if err != nil {
		return fmt.Errorf("fixSetManual: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixEnableDependency(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
) error {
	target, err := findEntityBySlug(snapshot.Entities, issue.DependencyName)
	if err != nil {
		return fmt.Errorf("fixEnableDependency: %w", err)
	}
	harnessID := issue.HarnessID
	if harnessID == "" && len(snapshot.Harnesses) > 0 {
		harnessID = snapshot.Harnesses[0].ID
	}
	_, err = u.SetPolicy(ctx, models.SetPolicyIn{
		EntityID:  target.ID,
		HarnessID: harnessID,
		Scope:     models.PolicyScopeGlobal,
		Mode:      models.VisibilityModeAuto,
	})
	if err != nil {
		return fmt.Errorf("fixEnableDependency: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixRemovePathWithBackup(
	ctx context.Context,
	issue models.DoctorIssue,
	summary string,
) error {
	if issue.TargetPath == "" {
		return fmt.Errorf("fixRemovePathWithBackup: %w", models.ErrInvalidInput)
	}
	if u.deps.BackupManager != nil {
		record, err := u.deps.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
			IssueKind:  issue.Kind,
			Summary:    summary,
			TargetPath: issue.TargetPath,
			Meta:       map[string]string{"issueID": issue.ID},
		})
		if err != nil {
			return fmt.Errorf("fixRemovePathWithBackup: %w", err)
		}
		if err := u.deps.Store.SaveBackup(ctx, record); err != nil {
			return fmt.Errorf("fixRemovePathWithBackup: %w", err)
		}
	}
	if err := os.Remove(issue.TargetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("fixRemovePathWithBackup: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixRelinkToCanonical(ctx context.Context, issue models.DoctorIssue) error {
	if issue.TargetPath == "" || issue.CanonicalPath == "" {
		return fmt.Errorf("fixRelinkToCanonical: %w", models.ErrInvalidInput)
	}
	if u.deps.BackupManager != nil {
		record, err := u.deps.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
			IssueKind:  issue.Kind,
			Summary:    "Relink split-brain copy to canonical",
			TargetPath: issue.TargetPath,
			Meta:       map[string]string{"canonicalPath": issue.CanonicalPath},
		})
		if err != nil {
			return fmt.Errorf("fixRelinkToCanonical: %w", err)
		}
		if err := u.deps.Store.SaveBackup(ctx, record); err != nil {
			return fmt.Errorf("fixRelinkToCanonical: %w", err)
		}
	}
	if err := os.RemoveAll(issue.TargetPath); err != nil {
		return fmt.Errorf("fixRelinkToCanonical: %w", err)
	}
	canonicalDir := filepath.Dir(issue.CanonicalPath)
	if err := os.Symlink(canonicalDir, issue.TargetPath); err != nil {
		return fmt.Errorf("fixRelinkToCanonical: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) harnessDescriptors() []models.HarnessDescriptor {
	if u.deps.Registry == nil {
		return []models.HarnessDescriptor{}
	}
	return u.deps.Registry.Descriptors()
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

func findProfileByIDOrName(profiles []models.Profile, idOrName string) (models.Profile, error) {
	for _, profile := range profiles {
		if profile.ID == idOrName || profile.Name == idOrName {
			return profile, nil
		}
	}
	return models.Profile{}, fmt.Errorf("findProfileByIDOrName: %w: %s", models.ErrNotFound, idOrName)
}

func findDoctorIssueByID(issues []models.DoctorIssue, issueID string) (models.DoctorIssue, error) {
	for _, issue := range issues {
		if issue.ID == issueID {
			return issue, nil
		}
	}
	return models.DoctorIssue{}, fmt.Errorf("findDoctorIssueByID: %w: %s", models.ErrNotFound, issueID)
}

func findBackupByID(backups []models.BackupRecord, backupID string) (models.BackupRecord, error) {
	for _, record := range backups {
		if record.ID == backupID {
			return record, nil
		}
	}
	return models.BackupRecord{}, fmt.Errorf("findBackupByID: %w: %s", models.ErrNotFound, backupID)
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

func enrichSplitBrainDiffs(summary *models.DoctorSummary) {
	for index := range summary.Issues {
		issue := &summary.Issues[index]
		if issue.Kind != models.IssueSplitBrainDrift || issue.UnifiedDiff != "" {
			continue
		}
		canonicalBytes, errA := os.ReadFile(issue.CanonicalPath)
		targetPath := issue.TargetPath
		if info, statErr := os.Stat(targetPath); statErr == nil && info.IsDir() {
			targetPath = filepath.Join(targetPath, "SKILL.md")
		}
		targetBytes, errB := os.ReadFile(targetPath)
		if errA == nil && errB == nil {
			issue.UnifiedDiff = domain.UnifiedLineDiff(
				issue.CanonicalPath,
				string(canonicalBytes),
				targetPath,
				string(targetBytes),
			)
		}
	}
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

func harnessSupportsMode(
	descriptor models.HarnessDescriptor,
	kind models.EntityKind,
	mode models.VisibilityMode,
) bool {
	supported, ok := descriptor.SupportedModes[kind]
	if !ok {
		return false
	}
	for _, candidate := range supported {
		if candidate == mode {
			return true
		}
	}
	return false
}

func buildProfileEntityIndex(entities []models.Entity) map[profileEntryKey]string {
	index := make(map[profileEntryKey]string, len(entities)*2)
	for _, entity := range entities {
		scopedKey := profileEntryKey{
			canonicalName: entity.CanonicalName,
			entityKind:    entity.Kind,
			projectRoot:   entity.ProjectRoot,
		}
		index[scopedKey] = entity.ID
		globalKey := profileEntryKey{
			canonicalName: entity.CanonicalName,
			entityKind:    entity.Kind,
		}
		if _, exists := index[globalKey]; !exists {
			index[globalKey] = entity.ID
		}
	}
	return index
}

func lookupProfileEntityID(index map[profileEntryKey]string, entry models.ProfileEntry) (string, error) {
	scopedKey := profileEntryKey{
		canonicalName: entry.CanonicalName,
		entityKind:    entry.EntityKind,
		projectRoot:   entry.ProjectRoot,
	}
	if id, ok := index[scopedKey]; ok {
		return id, nil
	}
	globalKey := profileEntryKey{
		canonicalName: entry.CanonicalName,
		entityKind:    entry.EntityKind,
	}
	if id, ok := index[globalKey]; ok {
		return id, nil
	}
	return "", fmt.Errorf("lookupProfileEntityID: %w", models.ErrNotFound)
}

func buildContextStackLayers(instructionFiles []string, projectRoot string) []models.ContextStackLayer {
	layers := make([]models.ContextStackLayer, 0, len(instructionFiles))
	for index, filePath := range instructionFiles {
		raw, err := os.ReadFile(filePath)
		exists := err == nil
		tokens := 0
		if exists {
			tokens = domain.EstimateTokens(string(raw))
		}
		kind := classifyContextLayerKind(filePath, projectRoot)
		layers = append(layers, models.ContextStackLayer{
			Order:    index + 1,
			Kind:     kind,
			Label:    filepath.Base(filePath),
			FilePath: filePath,
			Tokens:   tokens,
			Exists:   exists,
		})
	}
	return layers
}

func classifyContextLayerKind(filePath, projectRoot string) models.ContextLayerKind {
	base := strings.ToUpper(filepath.Base(filePath))
	if strings.Contains(base, "APPEND_SYSTEM") {
		return models.ContextLayerAppendSystem
	}
	if projectRoot != "" && strings.HasPrefix(filePath, projectRoot) {
		return models.ContextLayerProjectInstructions
	}
	return models.ContextLayerGlobalInstructions
}

func filterAnalyzableEntities(entities []models.Entity) []models.Entity {
	out := make([]models.Entity, 0, len(entities))
	for _, entity := range entities {
		if entity.IsBuiltin {
			continue
		}
		switch entity.Kind {
		case models.EntityKindSkill, models.EntityKindPrompt, models.EntityKindAgent:
			out = append(out, entity)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

func filterActiveAutoSkills(entities []models.Entity, policies []models.PolicyRule) []models.Entity {
	explicitOff := make(map[string]bool)
	for _, policy := range policies {
		if policy.DesiredMode == models.VisibilityModeAuto {
			explicitOff[policy.EntityID] = false
		}
	}
	out := make([]models.Entity, 0)
	for _, entity := range entities {
		if entity.Kind != models.EntityKindSkill {
			continue
		}
		if off, ok := explicitOff[entity.ID]; ok && off {
			continue
		}
		out = append(out, entity)
	}
	return out
}

func nonNilSources(items []models.SourceRoot) []models.SourceRoot {
	if items == nil {
		return []models.SourceRoot{}
	}
	return items
}

func nonNilProjects(items []models.ProjectSummary) []models.ProjectSummary {
	if items == nil {
		return []models.ProjectSummary{}
	}
	return items
}

func nonNilEntities(items []models.Entity) []models.Entity {
	if items == nil {
		return []models.Entity{}
	}
	return items
}

func nonNilEdges(items []models.GraphEdge) []models.GraphEdge {
	if items == nil {
		return []models.GraphEdge{}
	}
	return items
}

func nonNilProfiles(items []models.Profile) []models.Profile {
	if items == nil {
		return []models.Profile{}
	}
	return items
}
