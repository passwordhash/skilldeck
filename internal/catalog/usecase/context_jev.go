package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

type cachedJevPayload struct {
	DomainTag           string             `json:"domainTag"`
	ManualRecommendProb float64            `json:"manualRecommendProb"`
	Edges               []models.GraphEdge `json:"edges"`
}

type fileJevConfigStore struct{}

func (fileJevConfigStore) LoadConfig(ctx context.Context, configPath string) (models.JevConfig, error) {
	return jev.LoadConfig(ctx, configPath)
}

func (fileJevConfigStore) SaveConfig(ctx context.Context, configPath string, config models.JevConfig) error {
	return jev.SaveConfig(ctx, configPath, config)
}

func (u *CatalogUseCase) GetContextPreview(
	ctx context.Context,
	harnessID models.HarnessID,
	projectRoot string,
) (models.ContextPreview, error) {
	if err := ctx.Err(); err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}
	if u.dependencies.Registry == nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", models.ErrNotFound)
	}
	adapter, err := u.dependencies.Registry.Get(harnessID)
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.ContextPreview{}, fmt.Errorf("GetContextPreview: %w", err)
	}
	policies, err := u.dependencies.Store.GetPolicies(ctx)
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
	config, err := u.dependencies.ConfigStore.LoadConfig(ctx, u.dependencies.ConfigPath)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}
	if strings.TrimSpace(config.APIKey) == "" {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", models.ErrJevNotConfigured)
	}
	if u.dependencies.JevClient == nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", models.ErrJevNotConfigured)
	}

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}

	analyzable := filterAnalyzableEntities(catalog.Entities)
	catalogHash := jev.ComputeCatalogHash(analyzable)

	var summary models.JevAnalysisSummary
	uncachedEntities := make([]models.Entity, 0, len(analyzable))
	for _, entity := range analyzable {
		applied, cacheErr := u.applyCachedJevEntity(ctx, entity, catalogHash)
		if cacheErr != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", cacheErr)
		}
		if applied {
			summary.CachedEntities++
			continue
		}
		uncachedEntities = append(uncachedEntities, entity)
	}

	const jevPersistChunkSize = 6
	for start := 0; start < len(uncachedEntities); start += jevPersistChunkSize {
		end := min(start+jevPersistChunkSize, len(uncachedEntities))
		chunkInputs := make([]jev.EntityAnalysisInput, 0, end-start)
		seenChunkSHAs := make(map[string]struct{}, end-start)
		deferredDuplicates := make([]models.Entity, 0)

		for _, entity := range uncachedEntities[start:end] {
			applied, cacheErr := u.applyCachedJevEntity(ctx, entity, catalogHash)
			if cacheErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", cacheErr)
			}
			if applied {
				summary.CachedEntities++
				continue
			}
			if entity.ContentSHA256 != "" {
				if _, alreadyInChunk := seenChunkSHAs[entity.ContentSHA256]; alreadyInChunk {
					deferredDuplicates = append(deferredDuplicates, entity)
					continue
				}
				seenChunkSHAs[entity.ContentSHA256] = struct{}{}
			}
			chunkInputs = append(chunkInputs, jev.EntityAnalysisInput{
				Entity:     entity,
				Candidates: analyzable,
			})
		}

		if len(chunkInputs) > 0 {
			results, batchErr := u.dependencies.JevClient.AnalyzeEntitiesBatch(ctx, config, chunkInputs)
			if batchErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", batchErr)
			}
			for _, result := range results {
				reboundEdges := jev.RebindEdgesForEntity(result.EntityID, result.ContentSHA256, result.Edges)
				summary.AnalyzedEntities++
				summary.DiscoveredEdges += len(reboundEdges)
				summary.InputTokens += result.InputTokens
				summary.EstimatedCostUSD += result.CostUSD

				payloadBytes, marshalErr := json.Marshal(cachedJevPayload{
					DomainTag:           result.DomainTag,
					ManualRecommendProb: result.ManualRecommendProb,
					Edges:               reboundEdges,
				})
				if marshalErr != nil {
					return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", marshalErr)
				}
				saveCacheErr := u.dependencies.Store.SaveJevCache(ctx, models.JevCacheEntry{
					ContentSHA256: result.ContentSHA256,
					CatalogHash:   catalogHash,
					Model:         config.Model,
					ResponseJSON:  string(payloadBytes),
					AnalyzedAt:    time.Now().UTC(),
				})
				if saveCacheErr != nil {
					return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", saveCacheErr)
				}
				upsertErr := u.dependencies.Store.UpsertJevEntityResult(ctx, sqlite.UpsertJevEntityResultParams{
					EntityID:     result.EntityID,
					SourceSHA256: result.ContentSHA256,
					DomainTag:    result.DomainTag,
					ManualProb:   result.ManualRecommendProb,
					JevEdges:     reboundEdges,
				})
				if upsertErr != nil {
					return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", upsertErr)
				}
			}
		}

		for _, duplicate := range deferredDuplicates {
			applied, cacheErr := u.applyCachedJevEntity(ctx, duplicate, catalogHash)
			if cacheErr != nil {
				return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", cacheErr)
			}
			if applied {
				summary.CachedEntities++
			}
		}
	}

	policies, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", err)
	}
	autoSkills := filterActiveAutoSkills(analyzable, policies, u.harnessDescriptors())
	if len(autoSkills) > 1 {
		collisionResult, collisionErr := u.dependencies.JevClient.AnalyzeCollisions(ctx, config, autoSkills)
		if collisionErr != nil {
			return models.JevAnalysisSummary{}, fmt.Errorf("AnalyzeJev: %w", collisionErr)
		}
		if err := u.dependencies.Store.ReplaceJevCollisions(ctx, collisionResult.Records); err != nil {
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
	if err := u.dependencies.Store.SaveEdgeOverride(ctx, input); err != nil {
		return models.EdgeOverride{}, fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	return input, nil
}

func (u *CatalogUseCase) GetJevSettings(ctx context.Context) (models.JevStatus, error) {
	if err := ctx.Err(); err != nil {
		return models.JevStatus{}, fmt.Errorf("GetJevSettings: %w", err)
	}
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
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
	existing, err := u.dependencies.ConfigStore.LoadConfig(ctx, u.dependencies.ConfigPath)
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
	if err := u.dependencies.ConfigStore.SaveConfig(ctx, u.dependencies.ConfigPath, config); err != nil {
		return models.JevStatus{}, fmt.Errorf("UpdateJevSettings: %w", err)
	}
	return u.GetJevSettings(ctx)
}

func (u *CatalogUseCase) applyCachedJevEntity(
	ctx context.Context,
	entity models.Entity,
	catalogHash string,
) (bool, error) {
	cached, err := u.dependencies.Store.GetJevCache(ctx, entity.ContentSHA256, catalogHash)
	if err != nil {
		return false, err
	}
	if cached == nil {
		return false, nil
	}
	var payload cachedJevPayload
	if unmarshalErr := json.Unmarshal([]byte(cached.ResponseJSON), &payload); unmarshalErr == nil {
		reboundEdges := jev.RebindEdgesForEntity(entity.ID, entity.ContentSHA256, payload.Edges)
		upsertErr := u.dependencies.Store.UpsertJevEntityResult(ctx, sqlite.UpsertJevEntityResultParams{
			EntityID:     entity.ID,
			SourceSHA256: entity.ContentSHA256,
			DomainTag:    payload.DomainTag,
			ManualProb:   payload.ManualRecommendProb,
			JevEdges:     reboundEdges,
		})
		if upsertErr != nil {
			return false, upsertErr
		}
	}
	return true, nil
}

func (u *CatalogUseCase) buildJevStatus(ctx context.Context, entities []models.Entity) (models.JevStatus, error) {
	config, err := u.dependencies.ConfigStore.LoadConfig(ctx, u.dependencies.ConfigPath)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}
	cacheStats, err := u.dependencies.Store.CountJevCache(ctx)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}
	collisions, err := u.dependencies.Store.GetJevCollisions(ctx)
	if err != nil {
		return models.JevStatus{}, fmt.Errorf("buildJevStatus: %w", err)
	}

	analyzable := filterAnalyzableEntities(entities)
	analyzableCount := len(analyzable)
	indexedEntities := 0
	for _, entity := range analyzable {
		if entity.DomainTag != "" {
			indexedEntities++
		}
	}
	cachedCount := max(indexedEntities, min(cacheStats.Count, analyzableCount))
	unindexed := max(analyzableCount-cachedCount, 0)

	return models.JevStatus{
		Configured:        strings.TrimSpace(config.APIKey) != "",
		Provider:          config.Provider,
		MaskedKey:         config.MaskedKey,
		Model:             config.Model,
		BaseURL:           config.BaseURL,
		AutoAnalyzeOnScan: config.AutoAnalyzeOnScan,
		CachedCount:       cachedCount,
		UnindexedCount:    unindexed,
		CollisionCount:    len(collisions),
		LastAnalyzedAt:    cacheStats.LastAnalyzedAt,
	}, nil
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
	if projectRoot != "" && pathIsUnder(filePath, projectRoot) {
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

func filterActiveAutoSkills(
	entities []models.Entity,
	policies []models.PolicyRule,
	descriptors []models.HarnessDescriptor,
) []models.Entity {
	installed := make([]models.HarnessDescriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if descriptor.DetectedInstalled {
			installed = append(installed, descriptor)
		}
	}
	if len(installed) == 0 {
		return []models.Entity{}
	}

	out := make([]models.Entity, 0)
	for _, entity := range entities {
		if entity.Kind != models.EntityKindSkill {
			continue
		}
		for _, descriptor := range installed {
			if resolveEntityEffectiveMode(entity, descriptor.ID, policies) == models.VisibilityModeAuto {
				out = append(out, entity)
				break
			}
		}
	}
	return out
}

func resolveEntityEffectiveMode(
	entity models.Entity,
	harnessID models.HarnessID,
	policies []models.PolicyRule,
) models.VisibilityMode {
	if entity.ProjectRoot != "" {
		for _, policy := range policies {
			if policy.EntityID == entity.ID &&
				policy.HarnessID == harnessID &&
				policy.Scope == models.PolicyScopeProject &&
				policy.ProjectRoot == entity.ProjectRoot {
				return policy.DesiredMode
			}
		}
	}
	for _, policy := range policies {
		if policy.EntityID == entity.ID &&
			policy.HarnessID == harnessID &&
			policy.Scope == models.PolicyScopeGlobal {
			return policy.DesiredMode
		}
	}
	for _, mount := range entity.Mounts {
		if mount.HarnessID == harnessID && !mount.IsBroken {
			if mount.DetectedMode != "" {
				return mount.DetectedMode
			}
			return models.VisibilityModeAuto
		}
	}
	return models.VisibilityModeOff
}

// pathIsUnder reports whether filePath is projectRoot itself or lies inside it. The
// comparison respects directory boundaries, so /a/bc is not under /a/b.
func pathIsUnder(filePath, projectRoot string) bool {
	cleanRoot := filepath.Clean(projectRoot)
	cleanFile := filepath.Clean(filePath)
	if cleanFile == cleanRoot {
		return true
	}
	return strings.HasPrefix(cleanFile, cleanRoot+string(filepath.Separator))
}
