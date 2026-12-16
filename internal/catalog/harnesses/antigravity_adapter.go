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

type discoverAntigravitySkillsParams struct {
	DirPath     string
	Scope       models.PolicyScope
	ProjectRoot string
	Config      antigravitySkillsConfig
	IsBuiltin   bool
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
	mounts = append(mounts, a.discoverSkillsDir(discoverAntigravitySkillsParams{
		DirPath: filepath.Join(globalRoot, "skills"),
		Scope:   models.PolicyScopeGlobal,
		Config:  skillsConfig,
	})...)
	seenBuiltins := make(map[string]bool)
	for _, builtinDir := range []string{
		filepath.Join(a.homeDir, ".gemini", "antigravity", "builtin", "skills"),
		filepath.Join(a.homeDir, ".gemini", "antigravity-cli", "builtin", "skills"),
	} {
		for _, mount := range a.discoverSkillsDir(discoverAntigravitySkillsParams{
			DirPath:   builtinDir,
			Scope:     models.PolicyScopeGlobal,
			Config:    skillsConfig,
			IsBuiltin: true,
		}) {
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
	mounts = append(mounts, a.discoverSkillsDir(discoverAntigravitySkillsParams{
		DirPath:     filepath.Join(projectRoot, ".agents", "skills"),
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
		Config:      projectConfig,
	})...)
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
	config := antigravitySkillsConfig{
		excludedByParent: make(map[string]map[string]bool),
		includedByParent: make(map[string]map[string]bool),
		topLevelExcluded: make(map[string]bool),
	}
	raw, err := readJSONObject(filePath)
	if err != nil {
		return config
	}
	for _, name := range toStringSlice(raw["exclude"]) {
		config.topLevelExcluded[name] = true
	}
	entries, ok := raw["entries"].([]any)
	if !ok {
		return config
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
			if config.excludedByParent[cleanParent] == nil {
				config.excludedByParent[cleanParent] = make(map[string]bool)
			}
			config.excludedByParent[cleanParent][name] = true
		}
		for _, name := range toStringSlice(entryMap["include_only"]) {
			if config.includedByParent[cleanParent] == nil {
				config.includedByParent[cleanParent] = make(map[string]bool)
			}
			config.includedByParent[cleanParent][name] = true
		}
	}
	return config
}

func (a *AntigravityAdapter) discoverSkillsDir(params discoverAntigravitySkillsParams) []models.MountInstance {
	entries, err := os.ReadDir(params.DirPath)
	if err != nil {
		return nil
	}
	cleanParent := filepath.Clean(params.DirPath)
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		mountPath := filepath.Join(params.DirPath, entry.Name())
		resolved := resolveRealPath(mountPath)
		if !resolved.IsBroken {
			info, statErr := os.Stat(resolved.RealPath)
			if statErr != nil || !info.IsDir() {
				continue
			}
		}
		mode := models.VisibilityModeAuto
		if params.Config.topLevelExcluded[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if excluded := params.Config.excludedByParent[cleanParent]; excluded != nil && excluded[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if included := params.Config.includedByParent[cleanParent]; len(included) > 0 && !included[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessAntigravity, params.Scope, mountPath),
			CanonicalName: entry.Name(),
			EntityKind:    models.EntityKindSkill,
			HarnessID:     models.HarnessAntigravity,
			Scope:         params.Scope,
			ProjectRoot:   params.ProjectRoot,
			MountPath:     mountPath,
			RealPath:      resolved.RealPath,
			IsSymlink:     resolved.IsSymlink,
			IsBroken:      resolved.IsBroken,
			IsBuiltin:     params.IsBuiltin,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(filepath.Join(resolved.RealPath, "SKILL.md")),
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
		resolved := resolveRealPath(mountPath)
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessAntigravity, scope, mountPath),
			CanonicalName: strings.TrimSuffix(entry.Name(), ".md"),
			EntityKind:    models.EntityKindPrompt,
			HarnessID:     models.HarnessAntigravity,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      resolved.RealPath,
			IsSymlink:     resolved.IsSymlink,
			IsBroken:      resolved.IsBroken,
			DetectedMode:  models.VisibilityModeAuto,
			MountSHA256:   fileSHA256(resolved.RealPath),
		})
	}
	return mounts
}

func (a *AntigravityAdapter) isSharedOrDefaultSkillsDir(parentDir string) bool {
	cleanParent := filepath.Clean(parentDir)
	sharedAgents := filepath.Clean(filepath.Join(a.homeDir, ".agents", "skills"))
	globalGemini := filepath.Clean(filepath.Join(a.homeDir, ".gemini", "config", "skills"))
	if cleanParent == sharedAgents || cleanParent == globalGemini {
		return true
	}
	return filepath.Base(cleanParent) == "skills" && filepath.Base(filepath.Dir(cleanParent)) == ".agents"
}

func (a *AntigravityAdapter) syncGlobalSkillsJSON(items []SyncPolicyItem) error {
	skillsJSONPath := filepath.Join(a.homeDir, ".gemini", "config", "skills.json")
	payload, err := readJSONObject(skillsJSONPath)
	if err != nil {
		return fmt.Errorf("syncGlobalSkillsJSON: %w", err)
	}
	existingEntriesByPath := make(map[string]map[string]any)
	orderedPaths := make([]string, 0)
	if rawEntries, ok := payload["entries"].([]any); ok {
		for _, rawEntry := range rawEntries {
			entryMap, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			parentPath, _ := entryMap["path"].(string)
			if parentPath == "" {
				continue
			}
			cleanParent := filepath.Clean(parentPath)
			if _, exists := existingEntriesByPath[cleanParent]; !exists {
				orderedPaths = append(orderedPaths, cleanParent)
			}
			existingEntriesByPath[cleanParent] = entryMap
		}
	}
	for _, item := range items {
		skillDir := item.Entity.CanonicalPath
		if filepath.Base(skillDir) == "SKILL.md" {
			skillDir = filepath.Dir(skillDir)
		}
		parentDir := filepath.Clean(filepath.Dir(skillDir))
		entryMap, exists := existingEntriesByPath[parentDir]
		if !exists {
			entryMap = map[string]any{
				"path": parentDir,
			}
			existingEntriesByPath[parentDir] = entryMap
			orderedPaths = append(orderedPaths, parentDir)
		}
		excluded := toStringSlice(entryMap["exclude"])
		included := toStringSlice(entryMap["include_only"])
		isShared := a.isSharedOrDefaultSkillsDir(parentDir)
		switch item.Mode {
		case models.VisibilityModeOff:
			excluded = addUniqueListEntry(excluded, item.Entity.CanonicalName)
			included = removeListEntry(included, item.Entity.CanonicalName)
		default:
			excluded = removeListEntry(excluded, item.Entity.CanonicalName)
			if !isShared {
				included = addUniqueListEntry(included, item.Entity.CanonicalName)
			}
		}
		if len(excluded) > 0 {
			entryMap["exclude"] = uniqueSortedStrings(excluded)
		} else {
			delete(entryMap, "exclude")
		}
		if isShared {
			delete(entryMap, "include_only")
		} else {
			if len(included) > 0 {
				entryMap["include_only"] = uniqueSortedStrings(included)
			} else {
				delete(entryMap, "include_only")
			}
		}
	}
	sort.Strings(orderedPaths)
	entries := make([]map[string]any, 0, len(orderedPaths))
	for _, parentPath := range orderedPaths {
		entries = append(entries, existingEntriesByPath[parentPath])
	}
	payload["entries"] = entries
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("syncGlobalSkillsJSON: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(skillsJSONPath, encoded, 0o644); err != nil {
		return fmt.Errorf("syncGlobalSkillsJSON: %w", err)
	}
	return nil
}

func (a *AntigravityAdapter) syncProjectSkillsJSON(projectRoot string, items []SyncPolicyItem) error {
	skillsJSONPath := filepath.Join(projectRoot, ".agents", "skills.json")
	payload, err := readJSONObject(skillsJSONPath)
	if err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	excluded := toStringSlice(payload["exclude"])
	for _, item := range items {
		switch item.Mode {
		case models.VisibilityModeOff:
			excluded = addUniqueListEntry(excluded, item.Entity.CanonicalName)
		default:
			excluded = removeListEntry(excluded, item.Entity.CanonicalName)
		}
	}
	payload["exclude"] = uniqueSortedStrings(excluded)
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(skillsJSONPath, encoded, 0o644); err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	if err := ensureGitInfoExclude(projectRoot, ".agents/skills.json"); err != nil {
		return fmt.Errorf("syncProjectSkillsJSON: %w", err)
	}
	return nil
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
	if err := writeFileAtomic(excludePath, []byte(updated.String()), 0o644); err != nil {
		return fmt.Errorf("ensureGitInfoExclude: %w", err)
	}
	return nil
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
	commonRelativePath := strings.TrimSpace(string(commonRaw))
	if filepath.IsAbs(commonRelativePath) {
		return commonRelativePath, nil
	}
	return filepath.Clean(filepath.Join(gitDir, commonRelativePath)), nil
}
