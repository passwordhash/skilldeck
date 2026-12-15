package harnesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type PiAdapter struct {
	homeDir string
}

func NewPiAdapter(homeDir string) *PiAdapter {
	return &PiAdapter{homeDir: homeDir}
}

func (a *PiAdapter) Descriptor() models.HarnessDescriptor {
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	return models.HarnessDescriptor{
		ID:                models.HarnessPi,
		DisplayName:       "Pi",
		DetectedInstalled: pathExists(globalRoot),
		GlobalRoot:        globalRoot,
		SupportedKinds: []models.EntityKind{
			models.EntityKindSkill,
			models.EntityKindPrompt,
			models.EntityKindAgent,
			models.EntityKindContextDoc,
		},
		SupportedModes: map[models.EntityKind][]models.VisibilityMode{
			models.EntityKindSkill:  {models.VisibilityModeAuto, models.VisibilityModeManual, models.VisibilityModeOff},
			models.EntityKindPrompt: {models.VisibilityModeAuto, models.VisibilityModeOff},
			models.EntityKindAgent:  {models.VisibilityModeAuto, models.VisibilityModeOff},
		},
		SupportsProjectScope: true,
	}
}

func (a *PiAdapter) DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverGlobal: %w", err)
	}
	settings := a.loadSettingsState()
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(globalRoot, "skills"), models.PolicyScopeGlobal, "", settings)...)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(a.homeDir, ".agents", "skills"), models.PolicyScopeGlobal, "", settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(filepath.Join(globalRoot, "prompts"), models.EntityKindPrompt, models.PolicyScopeGlobal, "", settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(filepath.Join(globalRoot, "agents"), models.EntityKindAgent, models.PolicyScopeGlobal, "", settings)...)
	for _, docName := range []string{"AGENTS.md", "APPEND_SYSTEM.md"} {
		docPath := filepath.Join(globalRoot, docName)
		if pathExists(docPath) {
			mounts = append(mounts, buildContextDocMount(models.HarnessPi, models.PolicyScopeGlobal, "", docPath))
		}
	}
	return mounts, nil
}

func (a *PiAdapter) DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverProject: %w", err)
	}
	settings := a.loadSettingsState()
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(projectRoot, ".agents", "skills"), models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(projectRoot, ".pi", "skills"), models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(filepath.Join(projectRoot, ".agents", "commands"), models.EntityKindPrompt, models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(filepath.Join(projectRoot, ".pi", "prompts"), models.EntityKindPrompt, models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(filepath.Join(projectRoot, ".pi", "agents"), models.EntityKindAgent, models.PolicyScopeProject, projectRoot, settings)...)
	appendPath := filepath.Join(projectRoot, ".pi", "APPEND_SYSTEM.md")
	if pathExists(appendPath) {
		mounts = append(mounts, buildContextDocMount(models.HarnessPi, models.PolicyScopeProject, projectRoot, appendPath))
	}
	return mounts, nil
}

func (a *PiAdapter) SyncPolicies(ctx context.Context, params SyncPoliciesParams) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	settingsPath := filepath.Join(globalRoot, "settings.json")
	settingsMap, err := readJSONObject(settingsPath)
	if err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	skillsList := toStringSlice(settingsMap["skills"])
	promptsList := toStringSlice(settingsMap["prompts"])
	projectionManager := NewProjectionManager(params.ProjectionRoot)
	for _, item := range params.Items {
		switch item.Entity.Kind {
		case models.EntityKindSkill:
			skillsList, err = a.syncSkillPolicy(ctx, item, skillsList, projectionManager)
			if err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		case models.EntityKindPrompt:
			promptsList, err = a.syncPromptPolicy(item, promptsList)
			if err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		case models.EntityKindAgent:
			if err := a.syncAgentPolicy(item, settingsMap); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		}
	}
	settingsMap["skills"] = skillsList
	settingsMap["prompts"] = promptsList
	encoded, err := json.MarshalIndent(settingsMap, "", "  ")
	if err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(settingsPath, encoded, 0o644); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	return nil
}

func (a *PiAdapter) ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error) {
	if err := ctx.Err(); err != nil {
		return HarnessContextView{}, fmt.Errorf("ResolveContext: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	instructions := make([]string, 0)
	for _, candidate := range []string{
		filepath.Join(globalRoot, "AGENTS.md"),
		filepath.Join(globalRoot, "APPEND_SYSTEM.md"),
	} {
		if pathExists(candidate) {
			instructions = append(instructions, candidate)
		}
	}
	workStop := filepath.Join(a.homeDir, "work")
	instructions = append(instructions, ancestorInstructionFiles(params.ProjectRoot, workStop, "AGENTS.md")...)
	if params.ProjectRoot != "" {
		for _, candidate := range []string{
			filepath.Join(params.ProjectRoot, "AGENTS.md"),
			filepath.Join(params.ProjectRoot, ".pi", "APPEND_SYSTEM.md"),
		} {
			if pathExists(candidate) {
				instructions = append(instructions, candidate)
			}
		}
	}
	autoSlugs, manualSlugs, offSlugs := resolvePolicySlugs(models.HarnessPi, params)
	return HarnessContextView{
		InstructionFiles:  instructions,
		ActiveAutoSlugs:   autoSlugs,
		ActiveManualSlugs: manualSlugs,
		OffSlugs:          offSlugs,
	}, nil
}

func (a *PiAdapter) ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	sessionsDir := filepath.Join(a.homeDir, ".pi", "agent", "sessions")
	return scanJSONLSessions(ctx, sessionsDir, models.HarnessPi, since)
}

type piSettingsState struct {
	excludedPaths    map[string]bool
	includedPaths    map[string]bool
	disabledAgents   map[string]bool
	skillGateDisable map[string]bool
}

func (a *PiAdapter) loadSettingsState() piSettingsState {
	state := piSettingsState{
		excludedPaths:    make(map[string]bool),
		includedPaths:    make(map[string]bool),
		disabledAgents:   make(map[string]bool),
		skillGateDisable: make(map[string]bool),
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	if settingsMap, err := readJSONObject(filepath.Join(globalRoot, "settings.json")); err == nil {
		for _, entry := range append(toStringSlice(settingsMap["skills"]), toStringSlice(settingsMap["prompts"])...) {
			switch {
			case strings.HasPrefix(entry, "-"):
				state.excludedPaths[filepath.Clean(strings.TrimPrefix(entry, "-"))] = true
			case strings.HasPrefix(entry, "+"):
				state.includedPaths[filepath.Clean(strings.TrimPrefix(entry, "+"))] = true
			}
		}
		if subagentsMap, ok := settingsMap["subagents"].(map[string]any); ok {
			if overridesMap, ok := subagentsMap["agentOverrides"].(map[string]any); ok {
				for name, rawOverride := range overridesMap {
					if overrideMap, ok := rawOverride.(map[string]any); ok {
						if disabled, ok := overrideMap["disabled"].(bool); ok && disabled {
							state.disabledAgents[name] = true
						}
					}
				}
			}
		}
	}
	if gateMap, err := readJSONObject(filepath.Join(globalRoot, "skill-gate.json")); err == nil {
		for _, name := range toStringSlice(gateMap["disabled"]) {
			state.skillGateDisable[name] = true
		}
	}
	return state
}

func (a *PiAdapter) discoverSkillDir(dirPath string, scope models.PolicyScope, projectRoot string, state piSettingsState) []models.MountInstance {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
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
		skillFile := filepath.Join(realPath, "SKILL.md")
		mode := models.VisibilityModeAuto
		if state.excludedPaths[filepath.Clean(mountPath)] || state.excludedPaths[filepath.Clean(realPath)] || state.skillGateDisable[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if mode != models.VisibilityModeOff && hasFrontmatterBool(skillFile, "disable-model-invocation") {
			mode = models.VisibilityModeManual
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessPi, scope, mountPath),
			CanonicalName: entry.Name(),
			EntityKind:    models.EntityKindSkill,
			HarnessID:     models.HarnessPi,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      realPath,
			IsSymlink:     isSymlink,
			IsBroken:      isBroken,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(skillFile),
		})
	}
	return mounts
}

func (a *PiAdapter) discoverMarkdownDir(dirPath string, kind models.EntityKind, scope models.PolicyScope, projectRoot string, state piSettingsState) []models.MountInstance {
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
		name := strings.TrimSuffix(entry.Name(), ".md")
		mode := models.VisibilityModeAuto
		switch kind {
		case models.EntityKindAgent:
			if state.disabledAgents[name] {
				mode = models.VisibilityModeOff
			}
		default:
			if state.excludedPaths[filepath.Clean(mountPath)] || state.excludedPaths[filepath.Clean(realPath)] {
				mode = models.VisibilityModeOff
			}
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessPi, scope, mountPath),
			CanonicalName: name,
			EntityKind:    kind,
			HarnessID:     models.HarnessPi,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      realPath,
			IsSymlink:     isSymlink,
			IsBroken:      isBroken,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(realPath),
		})
	}
	return mounts
}

func (a *PiAdapter) syncSkillPolicy(ctx context.Context, item SyncPolicyItem, skillsList []string, projectionManager *ProjectionManager) ([]string, error) {
	sharedMount := filepath.Join(a.homeDir, ".agents", "skills", item.Entity.CanonicalName)
	piMount := filepath.Join(a.homeDir, ".pi", "agent", "skills", item.Entity.CanonicalName)
	projectionPath := filepath.Join(projectionManager.projectionRoot, "pi", "skills", item.Entity.CanonicalName)
	canonicalDir := item.Entity.CanonicalPath
	if !strings.HasSuffix(canonicalDir, item.Entity.CanonicalName) && filepath.Base(canonicalDir) == "SKILL.md" {
		canonicalDir = filepath.Dir(canonicalDir)
	}
	switch item.Mode {
	case models.VisibilityModeOff:
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
		skillsList = addUniqueListEntry(skillsList, "-"+canonicalDir)
		if pathExists(sharedMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+sharedMount)
		}
		if err := projectionManager.RemoveProjection(ctx, projectionPath); err != nil {
			return nil, err
		}
		if err := removeSymlinkIfPresent(piMount); err != nil {
			return nil, err
		}
	case models.VisibilityModeManual:
		createdPath, err := projectionManager.EnsurePiManualSkill(ctx, item.Entity)
		if err != nil {
			return nil, err
		}
		originalMount := canonicalDir
		if pathExists(sharedMount) {
			originalMount = sharedMount
		}
		skillsList = addUniqueListEntry(skillsList, "-"+originalMount)
		skillsList = addUniqueListEntry(skillsList, "+"+createdPath)
	case models.VisibilityModeAuto:
		skillsList = removeListEntry(skillsList, "-"+canonicalDir)
		skillsList = removeListEntry(skillsList, "-"+sharedMount)
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
		if err := projectionManager.RemoveProjection(ctx, projectionPath); err != nil {
			return nil, err
		}
		if !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".agents", "skills")) && !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".pi", "agent")) {
			if err := ensureSymlink(canonicalDir, piMount); err != nil {
				return nil, err
			}
		}
	}
	return skillsList, nil
}

func (a *PiAdapter) syncPromptPolicy(item SyncPolicyItem, promptsList []string) ([]string, error) {
	piPromptPath := filepath.Join(a.homeDir, ".pi", "agent", "prompts", item.Entity.CanonicalName+".md")
	switch item.Mode {
	case models.VisibilityModeOff:
		promptsList = addUniqueListEntry(promptsList, "-"+item.Entity.CanonicalPath)
		if err := removeSymlinkIfPresent(piPromptPath); err != nil {
			return nil, err
		}
	case models.VisibilityModeAuto:
		promptsList = removeListEntry(promptsList, "-"+item.Entity.CanonicalPath)
		if !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".pi", "agent")) {
			if err := ensureSymlink(item.Entity.CanonicalPath, piPromptPath); err != nil {
				return nil, err
			}
		}
	}
	return promptsList, nil
}

func (a *PiAdapter) syncAgentPolicy(item SyncPolicyItem, settingsMap map[string]any) error {
	piAgentPath := filepath.Join(a.homeDir, ".pi", "agent", "agents", item.Entity.CanonicalName+".md")
	subagentsMap, ok := settingsMap["subagents"].(map[string]any)
	if !ok {
		subagentsMap = make(map[string]any)
		settingsMap["subagents"] = subagentsMap
	}
	overridesMap, ok := subagentsMap["agentOverrides"].(map[string]any)
	if !ok {
		overridesMap = make(map[string]any)
		subagentsMap["agentOverrides"] = overridesMap
	}
	switch item.Mode {
	case models.VisibilityModeOff:
		overrideMap, ok := overridesMap[item.Entity.CanonicalName].(map[string]any)
		if !ok {
			overrideMap = make(map[string]any)
		}
		overrideMap["disabled"] = true
		overridesMap[item.Entity.CanonicalName] = overrideMap
		return removeSymlinkIfPresent(piAgentPath)
	case models.VisibilityModeAuto:
		if overrideMap, ok := overridesMap[item.Entity.CanonicalName].(map[string]any); ok {
			delete(overrideMap, "disabled")
			if len(overrideMap) == 0 {
				delete(overridesMap, item.Entity.CanonicalName)
			}
		}
		if !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".pi", "agent")) {
			return ensureSymlink(item.Entity.CanonicalPath, piAgentPath)
		}
	}
	return nil
}

func buildContextDocMount(harnessID models.HarnessID, scope models.PolicyScope, projectRoot, docPath string) models.MountInstance {
	realPath, isSymlink, isBroken := resolveRealPath(docPath)
	return models.MountInstance{
		ID:            fmt.Sprintf("%s:%s:%s", harnessID, scope, docPath),
		CanonicalName: filepath.Base(docPath),
		EntityKind:    models.EntityKindContextDoc,
		HarnessID:     harnessID,
		Scope:         scope,
		ProjectRoot:   projectRoot,
		MountPath:     docPath,
		RealPath:      realPath,
		IsSymlink:     isSymlink,
		IsBroken:      isBroken,
		DetectedMode:  models.VisibilityModeAuto,
		MountSHA256:   fileSHA256(realPath),
	}
}

func readJSONObject(filePath string) (map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]any), nil
	}
	if err != nil {
		return nil, fmt.Errorf("readJSONObject: %w", err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return make(map[string]any), nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("readJSONObject: %w", err)
	}
	if parsed == nil {
		parsed = make(map[string]any)
	}
	return parsed, nil
}

func toStringSlice(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		if strItems, strOK := raw.([]string); strOK {
			return append([]string(nil), strItems...)
		}
		return make([]string, 0)
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if str, ok := item.(string); ok {
			result = append(result, str)
		}
	}
	return result
}

func addUniqueListEntry(list []string, value string) []string {
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func removeListEntry(list []string, value string) []string {
	result := make([]string, 0, len(list))
	for _, existing := range list {
		if existing == value {
			continue
		}
		result = append(result, existing)
	}
	return result
}

func removeSymlinkIfPresent(targetPath string) error {
	info, err := os.Lstat(targetPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("removeSymlinkIfPresent: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(targetPath); err != nil {
			return fmt.Errorf("removeSymlinkIfPresent: %w", err)
		}
	}
	return nil
}

func isUnderRoot(targetPath, rootDir string) bool {
	cleanTarget := filepath.Clean(targetPath)
	cleanRoot := filepath.Clean(rootDir)
	return cleanTarget == cleanRoot || strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator))
}

func hasFrontmatterBool(filePath, key string) bool {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	frontmatter, _, hasFrontmatter := splitFrontmatter(string(raw))
	if !hasFrontmatter {
		return false
	}
	for _, line := range strings.Split(frontmatter, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+":") {
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			return value == "true"
		}
	}
	return false
}
