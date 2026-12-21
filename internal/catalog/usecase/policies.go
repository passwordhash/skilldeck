package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()
	return u.setPolicyLocked(ctx, input)
}

func (u *CatalogUseCase) setPolicyLocked(ctx context.Context, input models.SetPolicyIn) (models.SetPolicyOut, error) {
	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}
	rule, err := u.validatePolicyInput(catalog.Entities, input)
	if err != nil {
		return models.SetPolicyOut{}, fmt.Errorf("SetPolicy: %w", err)
	}

	targets := []syncTarget{{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot}}
	if err := u.commitPolicyRules(ctx, catalog.Entities, targets, []models.PolicyRule{rule}); err != nil {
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
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()
	return u.setPoliciesBulkLocked(ctx, input)
}

func (u *CatalogUseCase) setPoliciesBulkLocked(ctx context.Context, input models.BulkPolicyIn) (models.BulkPolicyOut, error) {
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
	targets := make([]syncTarget, 0, len(input.Items))
	projectRootSet := make(map[string]struct{}, len(input.Items))
	projectRoots := make([]string, 0, len(input.Items))
	for _, item := range input.Items {
		rule, validationErr := u.validatePolicyInput(catalog.Entities, item)
		if validationErr != nil {
			return models.BulkPolicyOut{}, fmt.Errorf("SetPoliciesBulk: %w", validationErr)
		}
		rules = append(rules, rule)
		targets = append(targets, syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot})
		if _, seenRoot := projectRootSet[rule.ProjectRoot]; !seenRoot {
			projectRootSet[rule.ProjectRoot] = struct{}{}
			projectRoots = append(projectRoots, rule.ProjectRoot)
		}
	}

	if err := u.commitPolicyRules(ctx, catalog.Entities, targets, rules); err != nil {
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

// commitPolicyRules writes rules to the harness configs first and to the store second, so a
// failed sync leaves both unchanged. If the store write fails after a successful sync, the
// configs are re-synced from the previous rules.
func (u *CatalogUseCase) commitPolicyRules(
	ctx context.Context,
	entities []models.Entity,
	targets []syncTarget,
	rules []models.PolicyRule,
) error {
	current, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return fmt.Errorf("commitPolicyRules: %w", err)
	}
	effective := upsertPolicies(current, rules)
	targetList := dedupeSyncTargets(targets)
	if err := u.syncHarnessTargets(ctx, entities, targetList, effective, nil); err != nil {
		return fmt.Errorf("commitPolicyRules: %w", err)
	}
	if err := u.dependencies.Store.SavePoliciesBulk(ctx, rules); err != nil {
		return fmt.Errorf("commitPolicyRules: %w", errors.Join(
			err,
			u.rollbackHarnessTargets(ctx, entities, targetList, current, nil),
		))
	}
	return nil
}

// rollbackTimeout bounds a rollback that must run even when the caller's context is
// already cancelled: until it succeeds the harness configs hold a rule the store rejected.
const rollbackTimeout = 10 * time.Second

// rollbackHarnessTargets restores the harness configs to the previous rules, treating
// released rules as removed from every matched target. The caller's cancellation does not
// stop it: a rolled-back store write must not leave half-applied configs behind.
func (u *CatalogUseCase) rollbackHarnessTargets(
	ctx context.Context,
	entities []models.Entity,
	targets []syncTarget,
	previous []models.PolicyRule,
	released []models.PolicyRule,
) error {
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	if err := u.syncHarnessTargets(rollbackCtx, entities, targets, previous, released); err != nil {
		return fmt.Errorf("rollback harness configs: %w", err)
	}
	return nil
}

func upsertPolicies(current []models.PolicyRule, rules []models.PolicyRule) []models.PolicyRule {
	result := make([]models.PolicyRule, 0, len(current)+len(rules))
	result = append(result, current...)
	for _, rule := range rules {
		replaced := false
		for index := range result {
			if samePolicyKey(result[index], rule) {
				result[index] = rule
				replaced = true
				break
			}
		}
		if !replaced {
			result = append(result, rule)
		}
	}
	return result
}

func samePolicyKey(a models.PolicyRule, b models.PolicyRule) bool {
	return a.EntityID == b.EntityID && a.HarnessID == b.HarnessID && a.Scope == b.Scope && a.ProjectRoot == b.ProjectRoot
}

func dedupeSyncTargets(targets []syncTarget) []syncTarget {
	seen := make(map[syncTarget]struct{}, len(targets))
	result := make([]syncTarget, 0, len(targets))
	for _, target := range targets {
		if _, exists := seen[target]; exists {
			continue
		}
		seen[target] = struct{}{}
		result = append(result, target)
	}
	return result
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
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w: name is required", models.ErrInvalidInput)
	}
	projectRoot := strings.TrimSpace(input.ProjectRoot)
	if projectRoot != "" {
		resolved, resolveErr := resolveProjectRoot(projectRoot)
		if resolveErr != nil {
			return models.Profile{}, fmt.Errorf("CreateProfile: %w", resolveErr)
		}
		projectRoot = resolved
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
		// A project profile holds the rules of that project only; a global profile holds all rules.
		if projectRoot != "" && policy.ProjectRoot != projectRoot {
			continue
		}
		// Auto means "no explicit visibility decision": a preset records the manual/off
		// overrides only, so it stays applicable after unrelated project rules appear.
		if policy.DesiredMode == models.VisibilityModeAuto {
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
		ProjectRoot: projectRoot,
		Entries:     entries,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := u.dependencies.Store.SaveProfile(ctx, profile); err != nil {
		return models.Profile{}, fmt.Errorf("CreateProfile: %w", err)
	}
	return profile, nil
}

// ApplyProfile restores the snapshot of explicit rules stored in the profile. Rules of the
// profile are upserted. Explicit rules that are not in the profile are deleted: for a
// project profile only rules with the same projectRoot, for a global profile every rule.
func (u *CatalogUseCase) ApplyProfile(ctx context.Context, profileID string) (models.CatalogSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()

	profiles, err := u.dependencies.Store.GetProfiles(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	profile, err := findProfileByIDOrName(profiles, profileID)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	projectRoot := profileProjectRoot(profile)

	// A legacy profile stored before the projectRoot field existed is ambiguous when its
	// entries span projects: applying it as a global profile would delete unrelated rules.
	if profile.ProjectRoot == "" && projectRoot == "" && len(profile.Entries) > 0 {
		for _, entry := range profile.Entries {
			if entry.ProjectRoot != "" {
				return models.CatalogSnapshot{}, fmt.Errorf("%w: profile %q mixes project entries without a stored project root", models.ErrInvalidInput, profile.Name)
			}
		}
	}

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	current, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}

	entityIndex := buildProfileEntityIndex(catalog.Entities)
	now := time.Now().UTC()
	rules := make([]models.PolicyRule, 0, len(profile.Entries))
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
		targets = append(targets, syncTarget{harnessID: entry.HarnessID, projectRoot: entry.ProjectRoot})
	}

	effective := make([]models.PolicyRule, 0, len(current)+len(rules))
	released := make([]models.PolicyRule, 0)
	for _, rule := range current {
		if !profileReplacesRule(projectRoot, rule) {
			effective = append(effective, rule)
			continue
		}
		released = append(released, rule)
		targets = append(targets, syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot})
	}
	effective = upsertPolicies(effective, rules)
	// Rules the profile replaces (or deletes) must still reach their harness configs: a
	// preset with no entries contributes no targets of its own, but its stale config
	// entries still need cleanup.
	for _, rule := range current {
		targets = append(targets, syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot})
	}
	targetList := dedupeSyncTargets(targets)

	if err := u.syncHarnessTargets(ctx, catalog.Entities, targetList, effective, released); err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}

	selection := sqlite.PolicySelection{All: projectRoot == ""}
	if projectRoot != "" {
		selection = sqlite.PolicySelection{Scope: models.PolicyScopeProject, ProjectRoot: projectRoot}
	}
	removed, err := u.dependencies.Store.ReplacePolicies(ctx, selection, rules)
	if err != nil {
		err = fmt.Errorf("ApplyProfile: %w", errors.Join(
			err,
			u.rollbackHarnessTargets(ctx, catalog.Entities, targetList, current, released),
			u.restoreDeletedPolicies(ctx, removed),
		))
		return models.CatalogSnapshot{}, err
	}

	snapshot, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.CatalogSnapshot{}, fmt.Errorf("ApplyProfile: %w", err)
	}
	return snapshot, nil
}

// profileProjectRoot returns the project root of a profile. Profiles saved before the field
// existed get it derived from their entries.
func profileProjectRoot(profile models.Profile) string {
	if profile.ProjectRoot != "" {
		return profile.ProjectRoot
	}
	derived := ""
	for _, entry := range profile.Entries {
		if entry.ProjectRoot == "" || (derived != "" && derived != entry.ProjectRoot) {
			return ""
		}
		derived = entry.ProjectRoot
	}
	return derived
}

// profileReplacesRule reports whether ApplyProfile deletes the stored rule before upserting
// the profile rules.
func profileReplacesRule(projectRoot string, rule models.PolicyRule) bool {
	if projectRoot == "" {
		return true
	}
	return rule.Scope == models.PolicyScopeProject && rule.ProjectRoot == projectRoot
}

// restoreDeletedPolicies puts back the rules a failed ApplyProfile removed from the store,
// after the harness configs were rolled back. A nil result means the store matches the
// rules again. Re-upserting is idempotent, so a partially filled removed list from a rolled
// back transaction is safe.
func (u *CatalogUseCase) restoreDeletedPolicies(ctx context.Context, removed []models.PolicyRule) error {
	if len(removed) == 0 {
		return nil
	}
	if err := u.dependencies.Store.SavePoliciesBulk(ctx, removed); err != nil {
		return fmt.Errorf("restore deleted policies: %w", err)
	}
	return nil
}

// SyncPoliciesFromStore writes the stored policies to the harness configs of every
// (harness, projectRoot) pair that has a rule. Callers use it once at startup.
func (u *CatalogUseCase) SyncPoliciesFromStore(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPoliciesFromStore: %w", err)
	}
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()

	catalog, err := u.dependencies.Store.LoadCatalog(ctx)
	if err != nil {
		return fmt.Errorf("SyncPoliciesFromStore: %w", err)
	}
	policies, err := u.dependencies.Store.GetPolicies(ctx)
	if err != nil {
		return fmt.Errorf("SyncPoliciesFromStore: %w", err)
	}
	targets := make([]syncTarget, 0, len(policies))
	for _, rule := range policies {
		targets = append(targets, syncTarget{harnessID: rule.HarnessID, projectRoot: rule.ProjectRoot})
	}
	if err := u.syncHarnessTargets(ctx, catalog.Entities, dedupeSyncTargets(targets), policies, nil); err != nil {
		return fmt.Errorf("SyncPoliciesFromStore: %w", err)
	}
	return nil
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
	projectRoot, err := normalizePolicyProjectRoot(scope, input.ProjectRoot)
	if err != nil {
		return models.PolicyRule{}, fmt.Errorf("validatePolicyInput: %w", err)
	}
	return models.PolicyRule{
		EntityID:    entity.ID,
		HarnessID:   input.HarnessID,
		Scope:       scope,
		ProjectRoot: projectRoot,
		DesiredMode: mode,
		UpdatedAt:   time.Now().UTC(),
	}, nil
}

// normalizePolicyProjectRoot enforces scope/projectRoot consistency: project scope requires
// an existing directory and global scope always stores an empty projectRoot.
func normalizePolicyProjectRoot(scope models.PolicyScope, projectRoot string) (string, error) {
	if scope == models.PolicyScopeGlobal {
		return "", nil
	}
	if strings.TrimSpace(projectRoot) == "" {
		return "", fmt.Errorf("%w: projectRoot is required for scope=project", models.ErrInvalidInput)
	}
	resolved, err := resolveProjectRoot(projectRoot)
	if err != nil {
		return "", fmt.Errorf("%w: %w", models.ErrInvalidInput, err)
	}
	return resolved, nil
}

// resolveProjectRoot returns projectRoot as an absolute, cleaned path of an existing directory.
func resolveProjectRoot(projectRoot string) (string, error) {
	trimmed := strings.TrimSpace(projectRoot)
	absolute, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve project root %q: %w", trimmed, err)
	}
	absolute = filepath.Clean(absolute)
	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("project root %q is not an existing directory", absolute)
	}
	return absolute, nil
}

func (u *CatalogUseCase) syncHarnessTargets(
	ctx context.Context,
	entities []models.Entity,
	targets []syncTarget,
	policies []models.PolicyRule,
	released []models.PolicyRule,
) error {
	if u.dependencies.Registry == nil || len(targets) == 0 {
		return nil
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
		// A rule that no longer exists must also leave the config. Adapters only change what
		// an item tells them, so released rules are sent once more with mode auto.
		applied := make(map[string]struct{}, len(items))
		for _, item := range items {
			applied[item.Entity.ID+"|"+string(item.Scope)+"|"+item.ProjectRoot] = struct{}{}
		}
		for _, policy := range released {
			if policy.HarnessID != target.harnessID || !matchesSyncTargetScope(policy, target.projectRoot) {
				continue
			}
			entity, exists := entityByID[policy.EntityID]
			if !exists {
				continue
			}
			// A released rule replaced by a rule with the same key must not be re-sent as
			// auto: the replacement item already carries the new mode, and a trailing auto
			// item would erase it from the config.
			key := policy.EntityID + "|" + string(policy.Scope) + "|" + policy.ProjectRoot
			if _, duplicate := applied[key]; duplicate {
				continue
			}
			applied[key] = struct{}{}
			items = append(items, harnesses.SyncPolicyItem{
				Entity:      entity,
				Scope:       policy.Scope,
				ProjectRoot: policy.ProjectRoot,
				Mode:        models.VisibilityModeAuto,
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
