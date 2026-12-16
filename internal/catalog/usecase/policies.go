package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

type syncTarget struct {
	harnessID   models.HarnessID
	projectRoot string
}

type profileEntryKey struct {
	canonicalName string
	entityKind    models.EntityKind
	projectRoot   string
}

func (u *CatalogUseCase) SetPolicy(ctx context.Context, input models.SetPolicyIn) (models.SetPolicyOut, error) {
	if err := ctx.Err(); err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	rule, err := u.validatePolicyInput(catalog.Entities, input)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	if err := u.dependencies.Store.SavePolicy(ctx, rule); err != nil {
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

func (u *CatalogUseCase) SetPoliciesBulk(ctx context.Context, input models.BulkPolicyIn) (models.BulkPolicyOut, error) {
	if err := ctx.Err(); err != nil {
		return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", err)
	}
	if len(input.Items) == 0 {
		return models.BulkPolicyOut{
			UpdatedCount: 0,
			BrokenIssues: []models.DoctorIssue{},
		}, nil
	}
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	rules := make([]models.PolicyRule, 0, len(input.Items))
	targetSet := make(map[syncTarget]struct{}, len(input.Items))
	targets := make([]syncTarget, 0, len(input.Items))
	projectRootSet := make(map[string]struct{}, len(input.Items))
	projectRoots := make([]string, 0, len(input.Items))
	for _, item := range input.Items {
		rule, validationErr := u.validatePolicyInput(catalog.Entities, item)
		if validationErr != nil {
			return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", validationErr)
		}
		rules = append(rules, rule)
		target := syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot}
		if _, seen := targetSet[target]; !seen {
			targetSet[target] = struct{}{}
			targets = append(targets, target)
		}
		if _, seenRoot := projectRootSet[rule.ProjectRoot]; !seenRoot {
			projectRootSet[rule.ProjectRoot] = struct{}{}
			projectRoots = append(projectRoots, rule.ProjectRoot)
		}
	}

	if err := u.dependencies.Store.SavePoliciesBulk(ctx, rules); err != nil {
		return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", err)
	}
	if err := u.syncHarnessTargets(ctx, catalog.Entities, targets); err != nil {
		return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	brokenIssues, err := u.detectBrokenForProjectRoots(ctx, catalog, projectRoots)
	if err != nil {
		return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", err)
	}

	return models.BulkPolicyOut{
		UpdatedCount: len(rules),
		BrokenIssues: brokenIssues,
	}, nil
}

func (u *CatalogUseCase) ListProfiles(ctx context.Context) ([]models.Profile, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ListProfiles: %w", err)
	}
	profiles, err := u.dependencies.Store.GetProfiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("ListProfiles: %w", err)
	}
	return nonNilSlice(profiles), nil
}

func (u *CatalogUseCase) CreateProfile(ctx context.Context, input models.CreateProfileIn) (models.Profile, error) {
	if err := ctx.Err(); err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w: name is required", models.ErrInvalidInput)
	}

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	policies, err := u.dependencies.Store.GetPolicies(ctx)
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
	if err := u.dependencies.Store.SaveProfile(ctx, profile); err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	return profile, nil
}

func (u *CatalogUseCase) ApplyProfile(ctx context.Context, profileID string) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	profiles, err := u.dependencies.Store.GetProfiles(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	profile, err := findProfileByIDOrName(profiles, profileID)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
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
		if err := u.dependencies.Store.SavePoliciesBulk(ctx, rules); err != nil {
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
	if err := u.dependencies.Store.DeleteProfile(ctx, profileID); err != nil {
		return fmt.Errorf("DeleteProfile: %w", err)
	}
	return nil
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
	if u.dependencies.Registry != nil {
		adapter, registryErr := u.dependencies.Registry.Get(input.HarnessID)
		if registryErr != nil {
			return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", registryErr)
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
	if u.dependencies.Registry == nil || len(targets) == 0 {
		return nil
	}
	policies, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return fmt.Errorf("syncHarnessTargets: %w", err)
	}
	entityByID := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		entityByID[entity.ID] = entity
	}

	for _, target := range targets {
		adapter, registryErr := u.dependencies.Registry.Get(target.harnessID)
		if registryErr != nil {
			continue
		}
		items := make([]harnesses.SyncPolicyItem, 0)
		for _, policy := range policies {
			if policy.HarnessID != target.harnessID {
				continue
			}
			if !matchesSyncTargetScope(policy, target.projectRoot) {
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
			ProjectionRoot: u.dependencies.ProjectionRoot,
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
	policies, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("detectBrokenForCurrentPolicies: %w", err)
	}
	overrides, err := u.dependencies.Store.GetEdgeOverrides(ctx)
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
	return nonNilSlice(result.Issues), nil
}

func (u *CatalogUseCase) detectBrokenForProjectRoots(
	ctx context.Context,
	catalog sqlite.CatalogData,
	projectRoots []string,
) ([]models.DoctorIssue, error) {
	seenIssueIDs := make(map[string]struct{})
	collected := make([]models.DoctorIssue, 0)
	for _, projectRoot := range projectRoots {
		issues, err := u.detectBrokenForCurrentPolicies(ctx, catalog, projectRoot)
		if err != nil {
			return nil, fmt.Errorf("detectBrokenForProjectRoots: %w", err)
		}
		for _, issue := range issues {
			if _, seen := seenIssueIDs[issue.ID]; seen {
				continue
			}
			seenIssueIDs[issue.ID] = struct{}{}
			collected = append(collected, issue)
		}
	}
	return collected, nil
}

func matchesSyncTargetScope(policy models.PolicyRule, targetProjectRoot string) bool {
	if targetProjectRoot != "" {
		return policy.Scope == models.PolicyScopeProject && policy.ProjectRoot == targetProjectRoot
	}
	return policy.Scope == models.PolicyScopeGlobal && policy.ProjectRoot == ""
}

func findProfileByIDOrName(profiles []models.Profile, idOrName string) (models.Profile, error) {
	for _, profile := range profiles {
		if profile.ID == idOrName || profile.Name == idOrName {
			return profile, nil
		}
	}
	return models.Profile{}, fmt.Errorf("findProfileByIDOrName: %w: %s", models.ErrNotFound, idOrName)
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
