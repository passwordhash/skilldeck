package harnesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

const (
	codexManagedBegin = "# BEGIN SKILLDECK MANAGED BLOCK — DO NOT EDIT INSIDE"
	codexManagedEnd   = "# END SKILLDECK MANAGED BLOCK"
)

type CodexAdapter struct {
	homeDir   string
	converter EntityConverter
}

type buildCodexSkillMountParams struct {
	MountPath   string
	Name        string
	Scope       models.PolicyScope
	ProjectRoot string
	Disabled    map[string]bool
	IsBuiltin   bool
	IsPlugin    bool
}

type discoverCodexFlatFilesParams struct {
	DirPath     string
	Suffix      string
	Kind        models.EntityKind
	Scope       models.PolicyScope
	ProjectRoot string
}

type codexDisabledAgentMeta struct {
	OriginalPath string `json:"originalPath"`
}

func NewCodexAdapter(homeDir string, converter EntityConverter) *CodexAdapter {
	return &CodexAdapter{
		homeDir:   homeDir,
		converter: converter,
	}
}

func (a *CodexAdapter) Descriptor() models.HarnessDescriptor {
	globalRoot := filepath.Join(a.homeDir, ".codex")
	return models.HarnessDescriptor{
		ID:                models.HarnessCodex,
		DisplayName:       "Codex",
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
		ConvertibleKinds:     []models.EntityKind{models.EntityKindAgent},
	}
}

func (a *CodexAdapter) DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverGlobal: %w", err)
	}
	disabledSkills := a.loadDisabledSkillPaths()
	globalRoot := filepath.Join(a.homeDir, ".codex")
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverCodexSkillsDir(filepath.Join(globalRoot, "skills"), models.PolicyScopeGlobal, "", disabledSkills)...)
	mounts = append(mounts, a.discoverCodexSkillsDir(filepath.Join(a.homeDir, ".agents", "skills"), models.PolicyScopeGlobal, "", disabledSkills)...)
	mounts = append(mounts, a.discoverPluginSkills(filepath.Join(globalRoot, "plugins", "cache"), disabledSkills)...)
	mounts = append(mounts, a.discoverFlatFiles(discoverCodexFlatFilesParams{
		DirPath: filepath.Join(globalRoot, "prompts"),
		Suffix:  ".md",
		Kind:    models.EntityKindPrompt,
		Scope:   models.PolicyScopeGlobal,
	})...)
	mounts = append(mounts, a.discoverFlatFiles(discoverCodexFlatFilesParams{
		DirPath: filepath.Join(globalRoot, "agents"),
		Suffix:  ".toml",
		Kind:    models.EntityKindAgent,
		Scope:   models.PolicyScopeGlobal,
	})...)
	agentsDoc := filepath.Join(globalRoot, "AGENTS.md")
	if pathExists(agentsDoc) {
		mounts = append(mounts, buildContextDocMount(models.HarnessCodex, models.PolicyScopeGlobal, "", agentsDoc))
	}
	return mounts, nil
}

func (a *CodexAdapter) DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverProject: %w", err)
	}
	disabledSkills := a.loadDisabledSkillPaths()
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverCodexSkillsDir(filepath.Join(projectRoot, ".agents", "skills"), models.PolicyScopeProject, projectRoot, disabledSkills)...)
	mounts = append(mounts, a.discoverCodexSkillsDir(filepath.Join(projectRoot, ".codex", "skills"), models.PolicyScopeProject, projectRoot, disabledSkills)...)
	mounts = append(mounts, a.discoverFlatFiles(discoverCodexFlatFilesParams{
		DirPath:     filepath.Join(projectRoot, ".agents", "commands"),
		Suffix:      ".md",
		Kind:        models.EntityKindPrompt,
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
	})...)
	mounts = append(mounts, a.discoverFlatFiles(discoverCodexFlatFilesParams{
		DirPath:     filepath.Join(projectRoot, ".codex", "agents"),
		Suffix:      ".toml",
		Kind:        models.EntityKindAgent,
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
	})...)
	return mounts, nil
}

func (a *CodexAdapter) SyncPolicies(ctx context.Context, params SyncPoliciesParams) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	configPath := filepath.Join(a.homeDir, ".codex", "config.toml")
	managedDisabledSet := a.loadManagedDisabledSkillPaths()
	projectionManager := NewProjectionManager(params.ProjectionRoot)
	for _, item := range params.Items {
		switch item.Entity.Kind {
		case models.EntityKindSkill:
			if err := a.syncSkillPolicy(ctx, item, managedDisabledSet, projectionManager); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		case models.EntityKindAgent:
			if err := a.syncAgentPolicy(ctx, item, projectionManager); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		case models.EntityKindPrompt:
			if err := a.syncPromptPolicy(item); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		}
	}
	if err := a.writeManagedConfigBlock(configPath, managedDisabledSet); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	return nil
}

func (a *CodexAdapter) ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error) {
	if err := ctx.Err(); err != nil {
		return HarnessContextView{}, fmt.Errorf("ResolveContext: %w", err)
	}
	instructions := make([]string, 0)
	globalAgents := filepath.Join(a.homeDir, ".codex", "AGENTS.md")
	if pathExists(globalAgents) {
		instructions = append(instructions, globalAgents)
	}
	workStop := filepath.Join(a.homeDir, "work")
	instructions = append(instructions, ancestorInstructionFiles(params.ProjectRoot, workStop, "AGENTS.md")...)
	if params.ProjectRoot != "" {
		projectAgents := filepath.Join(params.ProjectRoot, "AGENTS.md")
		if pathExists(projectAgents) {
			instructions = append(instructions, projectAgents)
		}
	}
	autoSlugs, manualSlugs, offSlugs := resolvePolicySlugs(models.HarnessCodex, params)
	return HarnessContextView{
		InstructionFiles:  instructions,
		ActiveAutoSlugs:   autoSlugs,
		ActiveManualSlugs: manualSlugs,
		OffSlugs:          offSlugs,
	}, nil
}

func (a *CodexAdapter) ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".codex")
	active, err := scanJSONLSessions(ctx, filepath.Join(globalRoot, "sessions"), models.HarnessCodex, since)
	if err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	archived, err := scanJSONLSessions(ctx, filepath.Join(globalRoot, "archived_sessions"), models.HarnessCodex, since)
	if err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	return append(active, archived...), nil
}

type codexConfigTOML struct {
	Skills struct {
		Config []struct {
			Path    string `toml:"path"`
			Enabled bool   `toml:"enabled"`
		} `toml:"config"`
	} `toml:"skills"`
}

type codexOpenAIYAML struct {
	Policy struct {
		AllowImplicitInvocation *bool `yaml:"allow_implicit_invocation"`
	} `yaml:"policy"`
}

func (a *CodexAdapter) loadDisabledSkillPaths() map[string]bool {
	configPath := filepath.Join(a.homeDir, ".codex", "config.toml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return make(map[string]bool)
	}
	return decodeDisabledSkillPaths(string(raw))
}

func (a *CodexAdapter) loadManagedDisabledSkillPaths() map[string]bool {
	configPath := filepath.Join(a.homeDir, ".codex", "config.toml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return make(map[string]bool)
	}
	block := extractManagedBlock(string(raw))
	if block == "" {
		return make(map[string]bool)
	}
	return decodeDisabledSkillPaths(block)
}

func decodeDisabledSkillPaths(content string) map[string]bool {
	disabled := make(map[string]bool)
	var parsed codexConfigTOML
	if _, err := toml.Decode(content, &parsed); err != nil {
		return disabled
	}
	for _, entry := range parsed.Skills.Config {
		if !entry.Enabled && entry.Path != "" {
			disabled[filepath.Clean(entry.Path)] = true
		}
	}
	return disabled
}

func (a *CodexAdapter) discoverCodexSkillsDir(dirPath string, scope models.PolicyScope, projectRoot string, disabled map[string]bool) []models.MountInstance {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		if entry.Name() == ".system" {
			systemDir := filepath.Join(dirPath, ".system")
			systemEntries, systemErr := os.ReadDir(systemDir)
			if systemErr == nil {
				for _, systemEntry := range systemEntries {
					mount := a.buildCodexSkillMount(buildCodexSkillMountParams{
						MountPath:   filepath.Join(systemDir, systemEntry.Name()),
						Name:        systemEntry.Name(),
						Scope:       scope,
						ProjectRoot: projectRoot,
						Disabled:    disabled,
						IsBuiltin:   true,
					})
					if mount.MountPath != "" {
						mounts = append(mounts, mount)
					}
				}
			}
			continue
		}
		mount := a.buildCodexSkillMount(buildCodexSkillMountParams{
			MountPath:   filepath.Join(dirPath, entry.Name()),
			Name:        entry.Name(),
			Scope:       scope,
			ProjectRoot: projectRoot,
			Disabled:    disabled,
		})
		if mount.MountPath != "" {
			mounts = append(mounts, mount)
		}
	}
	return mounts
}

func (a *CodexAdapter) discoverPluginSkills(cacheDir string, disabled map[string]bool) []models.MountInstance {
	if !pathExists(cacheDir) {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	_ = filepath.WalkDir(cacheDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || entry.Name() != "SKILL.md" {
			return nil
		}
		skillDir := filepath.Dir(path)
		mount := a.buildCodexSkillMount(buildCodexSkillMountParams{
			MountPath: skillDir,
			Name:      filepath.Base(skillDir),
			Scope:     models.PolicyScopeGlobal,
			Disabled:  disabled,
			IsPlugin:  true,
		})
		if mount.MountPath != "" {
			mounts = append(mounts, mount)
		}
		return nil
	})
	return mounts
}

func (a *CodexAdapter) buildCodexSkillMount(params buildCodexSkillMountParams) models.MountInstance {
	resolved := resolveRealPath(params.MountPath)
	if !resolved.IsBroken {
		info, err := os.Stat(resolved.RealPath)
		if err != nil || !info.IsDir() {
			return models.MountInstance{}
		}
	}
	skillFile := filepath.Join(params.MountPath, "SKILL.md")
	realSkillFile := filepath.Join(resolved.RealPath, "SKILL.md")
	mode := models.VisibilityModeAuto
	if params.Disabled[filepath.Clean(skillFile)] || params.Disabled[filepath.Clean(realSkillFile)] {
		mode = models.VisibilityModeOff
	}
	if mode != models.VisibilityModeOff && isCodexManualSkill(resolved.RealPath) {
		mode = models.VisibilityModeManual
	}
	return models.MountInstance{
		ID:            fmt.Sprintf("%s:%s:%s", models.HarnessCodex, params.Scope, params.MountPath),
		CanonicalName: params.Name,
		EntityKind:    models.EntityKindSkill,
		HarnessID:     models.HarnessCodex,
		Scope:         params.Scope,
		ProjectRoot:   params.ProjectRoot,
		MountPath:     params.MountPath,
		RealPath:      resolved.RealPath,
		IsSymlink:     resolved.IsSymlink,
		IsBroken:      resolved.IsBroken,
		IsBuiltin:     params.IsBuiltin,
		IsPlugin:      params.IsPlugin,
		DetectedMode:  mode,
		MountSHA256:   fileSHA256(realSkillFile),
	}
}

func isCodexManualSkill(skillDir string) bool {
	openAIPath := filepath.Join(skillDir, "agents", "openai.yaml")
	raw, err := os.ReadFile(openAIPath)
	if err != nil {
		return false
	}
	var parsed codexOpenAIYAML
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return false
	}
	return parsed.Policy.AllowImplicitInvocation != nil && !*parsed.Policy.AllowImplicitInvocation
}

func (a *CodexAdapter) discoverFlatFiles(params discoverCodexFlatFilesParams) []models.MountInstance {
	entries, err := os.ReadDir(params.DirPath)
	if err != nil {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), params.Suffix) {
			continue
		}
		mountPath := filepath.Join(params.DirPath, entry.Name())
		resolved := resolveRealPath(mountPath)
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessCodex, params.Scope, mountPath),
			CanonicalName: strings.TrimSuffix(entry.Name(), params.Suffix),
			EntityKind:    params.Kind,
			HarnessID:     models.HarnessCodex,
			Scope:         params.Scope,
			ProjectRoot:   params.ProjectRoot,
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

func (a *CodexAdapter) syncSkillPolicy(ctx context.Context, item SyncPolicyItem, disabledSet map[string]bool, projectionManager *ProjectionManager) error {
	sharedSkillFile := filepath.Join(a.homeDir, ".agents", "skills", item.Entity.CanonicalName, "SKILL.md")
	codexMount := filepath.Join(a.homeDir, ".codex", "skills", item.Entity.CanonicalName)
	codexProjectionDir := filepath.Join(projectionManager.projectionRoot, "codex", "skills")
	projectedMount := filepath.Join(codexProjectionDir, item.Entity.CanonicalName)
	canonicalDir := item.Entity.CanonicalPath
	if filepath.Base(canonicalDir) == "SKILL.md" {
		canonicalDir = filepath.Dir(canonicalDir)
	}
	canonicalSkillFile := filepath.Join(canonicalDir, "SKILL.md")
	switch item.Mode {
	case models.VisibilityModeOff:
		if pathExists(sharedSkillFile) {
			disabledSet[filepath.Clean(sharedSkillFile)] = true
		}
		if item.ProjectRoot != "" {
			for _, projectSkillFile := range []string{
				filepath.Join(item.ProjectRoot, ".agents", "skills", item.Entity.CanonicalName, "SKILL.md"),
				filepath.Join(item.ProjectRoot, ".codex", "skills", item.Entity.CanonicalName, "SKILL.md"),
			} {
				if pathExists(projectSkillFile) {
					disabledSet[filepath.Clean(projectSkillFile)] = true
				}
			}
		}
		if !pathExists(sharedSkillFile) {
			disabledSet[filepath.Clean(canonicalSkillFile)] = true
		}
		if err := projectionManager.RemoveProjection(ctx, codexMount); err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
		if err := projectionManager.RemoveProjection(ctx, projectedMount); err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
	case models.VisibilityModeManual:
		if pathExists(sharedSkillFile) {
			disabledSet[filepath.Clean(sharedSkillFile)] = true
		}
		createdPath, err := projectionManager.EnsureCodexManualSkill(ctx, codexProjectionDir, item.Entity)
		if err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
		if err := ensureSymlink(createdPath, codexMount); err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
	case models.VisibilityModeAuto:
		delete(disabledSet, filepath.Clean(sharedSkillFile))
		delete(disabledSet, filepath.Clean(canonicalSkillFile))
		if item.ProjectRoot != "" {
			for _, projectSkillFile := range []string{
				filepath.Join(item.ProjectRoot, ".agents", "skills", item.Entity.CanonicalName, "SKILL.md"),
				filepath.Join(item.ProjectRoot, ".codex", "skills", item.Entity.CanonicalName, "SKILL.md"),
			} {
				delete(disabledSet, filepath.Clean(projectSkillFile))
			}
		}
		if err := projectionManager.RemoveProjection(ctx, codexMount); err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
		if err := projectionManager.RemoveProjection(ctx, projectedMount); err != nil {
			return fmt.Errorf("syncSkillPolicy: %w", err)
		}
		if !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".agents", "skills")) && !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".codex", "skills")) {
			if err := ensureSymlink(canonicalDir, codexMount); err != nil {
				return fmt.Errorf("syncSkillPolicy: %w", err)
			}
		}
	}
	return nil
}

func (a *CodexAdapter) syncAgentPolicy(ctx context.Context, item SyncPolicyItem, projectionManager *ProjectionManager) error {
	targetTOML := filepath.Join(a.homeDir, ".codex", "agents", item.Entity.CanonicalName+".toml")
	disabledAgentsDir := filepath.Join(projectionManager.projectionRoot, "codex", "disabled-agents")
	disabledTOML := filepath.Join(disabledAgentsDir, item.Entity.CanonicalName+".toml")
	disabledMetaPath := filepath.Join(disabledAgentsDir, item.Entity.CanonicalName+".origin.json")
	managedMarkerPath := filepath.Join(projectionManager.projectionRoot, "codex", "managed-agents", item.Entity.CanonicalName+".json")
	switch item.Mode {
	case models.VisibilityModeOff:
		info, err := os.Lstat(targetTOML)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("syncAgentPolicy: %w", err)
		}
		isManagedConverted := pathExists(managedMarkerPath)
		if info.Mode()&os.ModeSymlink != 0 || isManagedConverted {
			if err := os.Remove(targetTOML); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			_ = os.Remove(managedMarkerPath)
			return nil
		}
		if err := os.MkdirAll(disabledAgentsDir, 0o755); err != nil {
			return fmt.Errorf("syncAgentPolicy: %w", err)
		}
		if err := os.Rename(targetTOML, disabledTOML); err != nil {
			return fmt.Errorf("syncAgentPolicy: %w", err)
		}
		metaBytes, err := json.MarshalIndent(codexDisabledAgentMeta{OriginalPath: targetTOML}, "", "  ")
		if err != nil {
			return fmt.Errorf("syncAgentPolicy: %w", err)
		}
		metaBytes = append(metaBytes, '\n')
		if err := writeFileAtomic(disabledMetaPath, metaBytes, 0o644); err != nil {
			return fmt.Errorf("syncAgentPolicy: %w", err)
		}
	case models.VisibilityModeAuto:
		if pathExists(disabledTOML) && !pathExists(targetTOML) {
			if err := os.MkdirAll(filepath.Dir(targetTOML), 0o755); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			if err := os.Rename(disabledTOML, targetTOML); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			_ = os.Remove(disabledMetaPath)
			return nil
		}
		if strings.HasSuffix(item.Entity.CanonicalPath, ".md") && a.converter != nil && a.converter.CanConvert(models.EntityKindAgent, models.HarnessCodex) {
			converted, fileName, err := a.converter.Convert(ctx, item.Entity, models.HarnessCodex)
			if err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			destinationPath := filepath.Join(a.homeDir, ".codex", "agents", fileName)
			if err := writeFileAtomic(destinationPath, converted, 0o644); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			if err := writeFileAtomic(managedMarkerPath, []byte("{\"managed\":true}\n"), 0o644); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
			return nil
		}
		if !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".codex", "agents")) {
			if err := ensureSymlink(item.Entity.CanonicalPath, targetTOML); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
		}
	}
	return nil
}

func (a *CodexAdapter) syncPromptPolicy(item SyncPolicyItem) error {
	targetPrompt := filepath.Join(a.homeDir, ".codex", "prompts", item.Entity.CanonicalName+".md")
	switch item.Mode {
	case models.VisibilityModeOff:
		if err := removeSymlinkIfPresent(targetPrompt); err != nil {
			return fmt.Errorf("syncPromptPolicy: %w", err)
		}
	case models.VisibilityModeAuto:
		if !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".codex", "prompts")) {
			if err := ensureSymlink(item.Entity.CanonicalPath, targetPrompt); err != nil {
				return fmt.Errorf("syncPromptPolicy: %w", err)
			}
		}
	}
	return nil
}

func (a *CodexAdapter) writeManagedConfigBlock(configPath string, disabledSet map[string]bool) error {
	existingBytes, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("writeManagedConfigBlock: %w", err)
	}
	existing := string(existingBytes)
	before, after := stripManagedBlock(existing)
	paths := make([]string, 0, len(disabledSet))
	for skillPath := range disabledSet {
		paths = append(paths, skillPath)
	}
	sort.Strings(paths)
	var block strings.Builder
	block.WriteString(codexManagedBegin)
	block.WriteString("\n")
	for _, skillPath := range paths {
		block.WriteString("[[skills.config]]\n")
		block.WriteString("path = ")
		block.WriteString(strconv.Quote(skillPath))
		block.WriteString("\n")
		block.WriteString("enabled = false\n")
	}
	block.WriteString(codexManagedEnd)
	block.WriteString("\n")
	var finalContent strings.Builder
	trimmedBefore := strings.TrimRight(before, "\n")
	if trimmedBefore != "" {
		finalContent.WriteString(trimmedBefore)
		finalContent.WriteString("\n\n")
	}
	finalContent.WriteString(block.String())
	trimmedAfter := strings.TrimLeft(after, "\n")
	if trimmedAfter != "" {
		finalContent.WriteString("\n")
		finalContent.WriteString(trimmedAfter)
	}
	if err := writeFileAtomic(configPath, []byte(finalContent.String()), 0o644); err != nil {
		return fmt.Errorf("writeManagedConfigBlock: %w", err)
	}
	return nil
}

func extractManagedBlock(content string) string {
	startIndex := strings.Index(content, codexManagedBegin)
	if startIndex < 0 {
		return ""
	}
	bodyStart := startIndex + len(codexManagedBegin)
	endIndex := strings.Index(content[bodyStart:], codexManagedEnd)
	if endIndex < 0 {
		return ""
	}
	return content[bodyStart : bodyStart+endIndex]
}

func stripManagedBlock(content string) (string, string) {
	startIndex := strings.Index(content, codexManagedBegin)
	if startIndex < 0 {
		return content, ""
	}
	endIndex := strings.Index(content[startIndex:], codexManagedEnd)
	if endIndex < 0 {
		return content[:startIndex], ""
	}
	afterEnd := startIndex + endIndex + len(codexManagedEnd)
	if afterEnd < len(content) && content[afterEnd] == '\n' {
		afterEnd++
	}
	return content[:startIndex], content[afterEnd:]
}
