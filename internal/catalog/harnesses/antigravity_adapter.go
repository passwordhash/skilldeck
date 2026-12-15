package harnesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type AntigravityAdapter struct {
	homeDir string
}

func NewAntigravityAdapter(homeDir string) *AntigravityAdapter {
	return &AntigravityAdapter{homeDir: homeDir}
}

func (a *AntigravityAdapter) Descriptor() models.HarnessDescriptor {
	globalRoot := filepath.Join(a.homeDir, ".gemini", "config")
	return models.HarnessDescriptor{
		ID:                models.HarnessAntigravity,
		DisplayName:       "Antigravity",
		DetectedInstalled: pathExists(globalRoot),
		GlobalRoot:        globalRoot,
		SupportedKinds: []models.EntityKind{
			models.EntityKindSkill,
			models.EntityKindPrompt,
			models.EntityKindContextDoc,
		},
		SupportedModes: map[models.EntityKind][]models.VisibilityMode{
			models.EntityKindSkill:  {models.VisibilityModeAuto, models.VisibilityModeOff},
			models.EntityKindPrompt: {models.VisibilityModeAuto, models.VisibilityModeOff},
		},
		SupportsProjectScope: true,
	}
}

func (a *AntigravityAdapter) DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverGlobal: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".gemini", "config")
	skillsConfig := loadAntigravitySkillsJSON(filepath.Join(globalRoot, "skills.json"))
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillsDir(filepath.Join(globalRoot, "skills"), models.PolicyScopeGlobal, "", skillsConfig, false)...)
	seenBuiltins := make(map[string]bool)
	for _, builtinDir := range []string{
		filepath.Join(a.homeDir, ".gemini", "antigravity", "builtin", "skills"),
		filepath.Join(a.homeDir, ".gemini", "antigravity-cli", "builtin", "skills"),
	} {
		for _, mount := range a.discoverSkillsDir(builtinDir, models.PolicyScopeGlobal, "", skillsConfig, true) {
			if seenBuiltins[mount.CanonicalName] {
				continue
			}
			seenBuiltins[mount.CanonicalName] = true
			mounts = append(mounts, mount)
		}
	}
	mounts = append(mounts, a.discoverPromptsDir(filepath.Join(globalRoot, "rules"), models.PolicyScopeGlobal, "")...)
	geminiDoc := filepath.Join(globalRoot, "GEMINI.md")
	if pathExists(geminiDoc) {
		mounts = append(mounts, buildContextDocMount(models.HarnessAntigravity, models.PolicyScopeGlobal, "", geminiDoc))
	}
	return mounts, nil
}

func (a *AntigravityAdapter) DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverProject: %w", err)
	}
	projectConfig := loadAntigravitySkillsJSON(filepath.Join(projectRoot, ".agents", "skills.json"))
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillsDir(filepath.Join(projectRoot, ".agents", "skills"), models.PolicyScopeProject, projectRoot, projectConfig, false)...)
	mounts = append(mounts, a.discoverPromptsDir(filepath.Join(projectRoot, ".agents", "workflows"), models.PolicyScopeProject, projectRoot)...)
	mounts = append(mounts, a.discoverPromptsDir(filepath.Join(projectRoot, ".agents", "commands"), models.PolicyScopeProject, projectRoot)...)
	for _, docName := range []string{"GEMINI.md", "AGENTS.md"} {
		docPath := filepath.Join(projectRoot, docName)
		if pathExists(docPath) {
			mounts = append(mounts, buildContextDocMount(models.HarnessAntigravity, models.PolicyScopeProject, projectRoot, docPath))
		}
	}
	return mounts, nil
}

func (a *AntigravityAdapter) SyncPolicies(ctx context.Context, params SyncPoliciesParams) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	globalItems := make([]SyncPolicyItem, 0)
	projectItemsByRoot := make(map[string][]SyncPolicyItem)
	for _, item := range params.Items {
		if item.Entity.Kind != models.EntityKindSkill {
			continue
		}
		if item.Scope == models.PolicyScopeProject && item.ProjectRoot != "" {
			projectItemsByRoot[item.ProjectRoot] = append(projectItemsByRoot[item.ProjectRoot], item)
			continue
		}
		globalItems = append(globalItems, item)
	}
	if len(globalItems) > 0 {
		if err := a.syncGlobalSkillsJSON(globalItems); err != nil {
			return fmt.Errorf("SyncPolicies: %w", err)
		}
	}
	for projectRoot, items := range projectItemsByRoot {
		if err := a.syncProjectSkillsJSON(projectRoot, items); err != nil {
			return fmt.Errorf("SyncPolicies: %w", err)
		}
	}
	return nil
}

func (a *AntigravityAdapter) ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error) {
	if err := ctx.Err(); err != nil {
		return HarnessContextView{}, fmt.Errorf("ResolveContext: %w", err)
	}
	instructions := make([]string, 0)
	globalGemini := filepath.Join(a.homeDir, ".gemini", "config", "GEMINI.md")
	if pathExists(globalGemini) {
		instructions = append(instructions, globalGemini)
	}
	if params.ProjectRoot != "" {
		for _, docName := range []string{"GEMINI.md", "AGENTS.md"} {
			candidate := filepath.Join(params.ProjectRoot, docName)
			if pathExists(candidate) {
				instructions = append(instructions, candidate)
			}
		}
	}
	autoSlugs, manualSlugs, offSlugs := resolvePolicySlugs(models.HarnessAntigravity, params)
	return HarnessContextView{
		InstructionFiles:  instructions,
		ActiveAutoSlugs:   autoSlugs,
		ActiveManualSlugs: manualSlugs,
		OffSlugs:          offSlugs,
	}, nil
}

func (a *AntigravityAdapter) ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	sessionsDir := filepath.Join(a.homeDir, ".gemini", "sessions")
	return scanJSONLSessions(ctx, sessionsDir, models.HarnessAntigravity, since)
}

type antigravitySkillsConfig struct {
	excludedByParent map[string]map[string]bool
	includedByParent map[string]map[string]bool
	topLevelExcluded map[string]bool
}

func loadAntigravitySkillsJSON(filePath string) antigravitySkillsConfig {
	cfg := antigravitySkillsConfig{
		excludedByParent: make(map[string]map[string]bool),
		includedByParent: make(map[string]map[string]bool),
		topLevelExcluded: make(map[string]bool),
	}
	raw, err := readJSONObject(filePath)
	if err != nil {
		return cfg
	}
	for _, name := range toStringSlice(raw["exclude"]) {
		cfg.topLevelExcluded[name] = true
	}
	entries, ok := raw["entries"].([]any)
	if !ok {
		return cfg
	}
	for _, rawEntry := range entries {
		entryMap, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		parentPath, _ := entryMap["path"].(string)
		if parentPath == "" {
			continue
		}
		cleanParent := filepath.Clean(parentPath)
		for _, name := range toStringSlice(entryMap["exclude"]) {
			if cfg.excludedByParent[cleanParent] == nil {
				cfg.excludedByParent[cleanParent] = make(map[string]bool)
			}
			cfg.excludedByParent[cleanParent][name] = true
		}
		for _, name := range toStringSlice(entryMap["include_only"]) {
			if cfg.includedByParent[cleanParent] == nil {
				cfg.includedByParent[cleanParent] = make(map[string]bool)
			}
			cfg.includedByParent[cleanParent][name] = true
		}
	}
	return cfg
}

func (a *AntigravityAdapter) discoverSkillsDir(dirPath string, scope models.PolicyScope, projectRoot string, cfg antigravitySkillsConfig, isBuiltin bool) []models.MountInstance {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
	cleanParent := filepath.Clean(dirPath)
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		mountPath := filepath.Join(dirPath, entry.Name())
		realPath, isSymlink, isBroken := resolveRealPath(mountPath)
		if !isBroken {
			info, statErr := os.Stat(realPath)
			if statErr != nil || !info.IsDir() {
				continue
			}
		}
		mode := models.VisibilityModeAuto
		if cfg.topLevelExcluded[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if excluded := cfg.excludedByParent[cleanParent]; excluded != nil && excluded[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if included := cfg.includedByParent[cleanParent]; len(included) > 0 && !included[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessAntigravity, scope, mountPath),
			CanonicalName: entry.Name(),
			EntityKind:    models.EntityKindSkill,
			HarnessID:     models.HarnessAntigravity,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      realPath,
			IsSymlink:     isSymlink,
			IsBroken:      isBroken,
			IsBuiltin:     isBuiltin,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(filepath.Join(realPath, "SKILL.md")),
		})
	}
	return mounts
}

func (a *AntigravityAdapter) discoverPromptsDir(dirPath string, scope models.PolicyScope, projectRoot string) []models.MountInstance {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		mountPath := filepath.Join(dirPath, entry.Name())
		realPath, isSymlink, isBroken := resolveRealPath(mountPath)
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessAntigravity, scope, mountPath),
			CanonicalName: strings.TrimSuffix(entry.Name(), ".md"),
			EntityKind:    models.EntityKindPrompt,
			HarnessID:     models.HarnessAntigravity,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      realPath,
			IsSymlink:     isSymlink,
			IsBroken:      isBroken,
			DetectedMode:  models.VisibilityModeAuto,
			MountSHA256:   fileSHA256(realPath),
		})
	}
	return mounts
}

func (a *AntigravityAdapter) syncGlobalSkillsJSON(items []SyncPolicyItem) error {
	skillsJSONPath := filepath.Join(a.homeDir, ".gemini", "config", "skills.json")
	type parentGroup struct {
		includeOnly []string
		exclude     []string
	}
	groups := make(map[string]*parentGroup)
	for _, item := range items {
		skillDir := item.Entity.CanonicalPath
		if filepath.Base(skillDir) == "SKILL.md" {
			skillDir = filepath.Dir(skillDir)
		}
		parentDir := filepath.Clean(filepath.Dir(skillDir))
		group, exists := groups[parentDir]
		if !exists {
			group = &parentGroup{}
			groups[parentDir] = group
		}
		switch item.Mode {
		case models.VisibilityModeOff:
			group.exclude = append(group.exclude, item.Entity.CanonicalName)
		default:
			group.includeOnly = append(group.includeOnly, item.Entity.CanonicalName)
		}
	}
	parentPaths := make([]string, 0, len(groups))
	for parentPath := range groups {
		parentPaths = append(parentPaths, parentPath)
	}
	sort.Strings(parentPaths)
	entries := make([]map[string]any, 0, len(parentPaths))
	for _, parentPath := range parentPaths {
		group := groups[parentPath]
		entry := map[string]any{
			"path": parentPath,
		}
		if len(group.includeOnly) > 0 {
			entry["include_only"] = uniqueSortedStrings(group.includeOnly)
		}
		if len(group.exclude) > 0 {
			entry["exclude"] = uniqueSortedStrings(group.exclude)
		}
		entries = append(entries, entry)
	}
	payload := map[string]any{
		"entries": entries,
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("syncGlobalSkillsJSON: %w", err)
	}
	encoded = append(encoded, '\n')
	return writeFileAtomic(skillsJSONPath, encoded, 0o644)
}

func (a *AntigravityAdapter) syncProjectSkillsJSON(projectRoot string, items []SyncPolicyItem) error {
	excluded := make([]string, 0)
	for _, item := range items {
		if item.Mode == models.VisibilityModeOff {
			excluded = append(excluded, item.Entity.CanonicalName)
		}
	}
	skillsJSONPath := filepath.Join(projectRoot, ".agents", "skills.json")
	payload := map[string]any{
		"exclude": uniqueSortedStrings(excluded),
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(skillsJSONPath, encoded, 0o644); err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	return ensureGitInfoExclude(projectRoot, ".agents/skills.json")
}

func ensureGitInfoExclude(projectRoot, pattern string) error {
	gitCommonDir, err := resolveGitCommonDir(projectRoot)
	if err != nil {
		return nil
	}
	excludePath := filepath.Join(gitCommonDir, "info", "exclude")
	existingBytes, err := os.ReadFile(excludePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ensureGitInfoExclude: %w", err)
	}
	lines := strings.Split(string(existingBytes), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == pattern {
			return nil
		}
	}
	var updated strings.Builder
	updated.WriteString(strings.TrimRight(string(existingBytes), "\n"))
	if updated.Len() > 0 {
		updated.WriteString("\n")
	}
	updated.WriteString(pattern)
	updated.WriteString("\n")
	return writeFileAtomic(excludePath, []byte(updated.String()), 0o644)
}

func resolveGitCommonDir(projectRoot string) (string, error) {
	dotGitPath := filepath.Join(projectRoot, ".git")
	info, err := os.Stat(dotGitPath)
	if err != nil {
		return "", fmt.Errorf("resolveGitCommonDir: %w", err)
	}
	if info.IsDir() {
		return dotGitPath, nil
	}
	raw, err := os.ReadFile(dotGitPath)
	if err != nil {
		return "", fmt.Errorf("resolveGitCommonDir: %w", err)
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "gitdir:") {
		return "", fmt.Errorf("resolveGitCommonDir: %w", models.ErrInvalidInput)
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(projectRoot, gitDir)
	}
	commonDirFile := filepath.Join(gitDir, "commondir")
	commonRaw, err := os.ReadFile(commonDirFile)
	if err != nil {
		return gitDir, nil
	}
	commonRel := strings.TrimSpace(string(commonRaw))
	if filepath.IsAbs(commonRel) {
		return commonRel, nil
	}
	return filepath.Clean(filepath.Join(gitDir, commonRel)), nil
}
