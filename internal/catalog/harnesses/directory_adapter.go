package harnesses

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

type DirectoryHarnessConfig struct {
	ID                    string `yaml:"id"`
	DisplayName           string `yaml:"display_name"`
	GlobalSkillsDir       string `yaml:"global_skills_dir"`
	GlobalPromptsDir      string `yaml:"global_prompts_dir"`
	GlobalAgentsDir       string `yaml:"global_agents_dir"`
	ManualFrontmatterFlag string `yaml:"manual_frontmatter_flag"`
	SessionGlob           string `yaml:"session_glob"`
}

type DirectoryAdapter struct {
	config  DirectoryHarnessConfig
	homeDir string
}

func LoadDirectoryAdapters(ctx context.Context, configDir, homeDir string) ([]HarnessAdapter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("LoadDirectoryAdapters: %w", err)
	}
	entries, err := os.ReadDir(configDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LoadDirectoryAdapters: %w", err)
	}
	adapters := make([]HarnessAdapter, 0)
	for _, entry := range entries {
		if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasSuffix(entry.Name(), ".yml")) {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(configDir, entry.Name()))
		if readErr != nil {
			return nil, fmt.Errorf("LoadDirectoryAdapters: %w", readErr)
		}
		var config DirectoryHarnessConfig
		if unmarshalErr := yaml.Unmarshal(raw, &config); unmarshalErr != nil {
			return nil, fmt.Errorf("LoadDirectoryAdapters: %w", unmarshalErr)
		}
		if config.ID == "" {
			continue
		}
		if config.DisplayName == "" {
			config.DisplayName = config.ID
		}
		adapters = append(adapters, &DirectoryAdapter{
			config:  config,
			homeDir: homeDir,
		})
	}
	return adapters, nil
}

func (a *DirectoryAdapter) Descriptor() models.HarnessDescriptor {
	skillsDir := expandHomePath(a.config.GlobalSkillsDir, a.homeDir)
	supportedKinds := make([]models.EntityKind, 0, 3)
	supportedModes := make(map[models.EntityKind][]models.VisibilityMode)
	if a.config.GlobalSkillsDir != "" {
		supportedKinds = append(supportedKinds, models.EntityKindSkill)
		modes := []models.VisibilityMode{models.VisibilityModeAuto, models.VisibilityModeOff}
		if a.config.ManualFrontmatterFlag != "" {
			modes = []models.VisibilityMode{models.VisibilityModeAuto, models.VisibilityModeManual, models.VisibilityModeOff}
		}
		supportedModes[models.EntityKindSkill] = modes
	}
	if a.config.GlobalPromptsDir != "" {
		supportedKinds = append(supportedKinds, models.EntityKindPrompt)
		supportedModes[models.EntityKindPrompt] = []models.VisibilityMode{models.VisibilityModeAuto, models.VisibilityModeOff}
	}
	if a.config.GlobalAgentsDir != "" {
		supportedKinds = append(supportedKinds, models.EntityKindAgent)
		supportedModes[models.EntityKindAgent] = []models.VisibilityMode{models.VisibilityModeAuto, models.VisibilityModeOff}
	}
	return models.HarnessDescriptor{
		ID:                   models.HarnessID(a.config.ID),
		DisplayName:          a.config.DisplayName,
		DetectedInstalled:    skillsDir != "" && pathExists(skillsDir),
		GlobalRoot:           filepath.Dir(skillsDir),
		SupportedKinds:       supportedKinds,
		SupportedModes:       supportedModes,
		SupportsProjectScope: false,
	}
}

func (a *DirectoryAdapter) DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverGlobal: %w", err)
	}
	mounts := make([]models.MountInstance, 0)
	if a.config.GlobalSkillsDir != "" {
		skillsDir := expandHomePath(a.config.GlobalSkillsDir, a.homeDir)
		entries, err := os.ReadDir(skillsDir)
		if err == nil {
			for _, entry := range entries {
				mountPath := filepath.Join(skillsDir, entry.Name())
				resolved := resolveRealPath(mountPath)
				mode := models.VisibilityModeAuto
				if a.config.ManualFrontmatterFlag != "" && hasFrontmatterBool(filepath.Join(resolved.RealPath, "SKILL.md"), a.config.ManualFrontmatterFlag) {
					mode = models.VisibilityModeManual
				}
				mounts = append(mounts, models.MountInstance{
					ID:            fmt.Sprintf("%s:global:%s", a.config.ID, mountPath),
					CanonicalName: entry.Name(),
					EntityKind:    models.EntityKindSkill,
					HarnessID:     models.HarnessID(a.config.ID),
					Scope:         models.PolicyScopeGlobal,
					MountPath:     mountPath,
					RealPath:      resolved.RealPath,
					IsSymlink:     resolved.IsSymlink,
					IsBroken:      resolved.IsBroken,
					DetectedMode:  mode,
					MountSHA256:   fileSHA256(filepath.Join(resolved.RealPath, "SKILL.md")),
				})
			}
		}
	}
	mounts = append(mounts, a.discoverFlatMarkdown(expandHomePath(a.config.GlobalPromptsDir, a.homeDir), models.EntityKindPrompt)...)
	mounts = append(mounts, a.discoverFlatMarkdown(expandHomePath(a.config.GlobalAgentsDir, a.homeDir), models.EntityKindAgent)...)
	return mounts, nil
}

func (a *DirectoryAdapter) DiscoverProject(ctx context.Context, _ string) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverProject: %w", err)
	}
	return nil, nil
}

func (a *DirectoryAdapter) SyncPolicies(ctx context.Context, params SyncPoliciesParams) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	projectionManager := NewProjectionManager(params.ProjectionRoot)
	for _, item := range params.Items {
		switch item.Entity.Kind {
		case models.EntityKindSkill:
			if a.config.GlobalSkillsDir == "" {
				continue
			}
			skillsDir := expandHomePath(a.config.GlobalSkillsDir, a.homeDir)
			targetPath := filepath.Join(skillsDir, item.Entity.CanonicalName)
			canonicalDir := item.Entity.CanonicalPath
			if filepath.Base(canonicalDir) == "SKILL.md" {
				canonicalDir = filepath.Dir(canonicalDir)
			}
			switch item.Mode {
			case models.VisibilityModeOff:
				if err := projectionManager.RemoveProjection(ctx, targetPath); err != nil {
					return fmt.Errorf("SyncPolicies: %w", err)
				}
			case models.VisibilityModeManual:
				if a.config.ManualFrontmatterFlag == "" {
					return fmt.Errorf("SyncPolicies: %w", models.ErrUnsupportedMode)
				}
				if err := a.ensureManualSkill(targetPath, item.Entity); err != nil {
					return fmt.Errorf("SyncPolicies: %w", err)
				}
			case models.VisibilityModeAuto:
				if err := projectionManager.RemoveProjection(ctx, targetPath); err != nil {
					return fmt.Errorf("SyncPolicies: %w", err)
				}
				if err := ensureSymlink(canonicalDir, targetPath); err != nil {
					return fmt.Errorf("SyncPolicies: %w", err)
				}
			}
		case models.EntityKindPrompt:
			if err := a.syncFlatMarkdown(expandHomePath(a.config.GlobalPromptsDir, a.homeDir), item); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		case models.EntityKindAgent:
			if err := a.syncFlatMarkdown(expandHomePath(a.config.GlobalAgentsDir, a.homeDir), item); err != nil {
				return fmt.Errorf("SyncPolicies: %w", err)
			}
		}
	}
	return nil
}

func (a *DirectoryAdapter) ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error) {
	if err := ctx.Err(); err != nil {
		return HarnessContextView{}, fmt.Errorf("ResolveContext: %w", err)
	}
	autoSlugs, manualSlugs, offSlugs := resolvePolicySlugs(models.HarnessID(a.config.ID), params)
	return HarnessContextView{
		ActiveAutoSlugs:   autoSlugs,
		ActiveManualSlugs: manualSlugs,
		OffSlugs:          offSlugs,
	}, nil
}

func (a *DirectoryAdapter) ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	if a.config.SessionGlob == "" {
		return nil, nil
	}
	pattern := expandHomePath(a.config.SessionGlob, a.homeDir)
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	activations := make([]models.SessionActivation, 0)
	for _, match := range matches {
		info, statErr := os.Stat(match)
		if statErr != nil || info.IsDir() {
			continue
		}
		if !since.IsZero() && info.ModTime().Before(since) {
			continue
		}
		activations = append(activations, parseSessionJSONL(match, models.HarnessID(a.config.ID), info.ModTime())...)
	}
	return activations, nil
}

func (a *DirectoryAdapter) discoverFlatMarkdown(dirPath string, kind models.EntityKind) []models.MountInstance {
	if dirPath == "" {
		return nil
	}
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
			ID:            fmt.Sprintf("%s:global:%s", a.config.ID, mountPath),
			CanonicalName: strings.TrimSuffix(entry.Name(), ".md"),
			EntityKind:    kind,
			HarnessID:     models.HarnessID(a.config.ID),
			Scope:         models.PolicyScopeGlobal,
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

func (a *DirectoryAdapter) syncFlatMarkdown(dirPath string, item SyncPolicyItem) error {
	if dirPath == "" {
		return nil
	}
	targetPath := filepath.Join(dirPath, item.Entity.CanonicalName+".md")
	switch item.Mode {
	case models.VisibilityModeOff:
		if err := removeSymlinkIfPresent(targetPath); err != nil {
			return fmt.Errorf("syncFlatMarkdown: %w", err)
		}
	case models.VisibilityModeAuto:
		if err := ensureSymlink(item.Entity.CanonicalPath, targetPath); err != nil {
			return fmt.Errorf("syncFlatMarkdown: %w", err)
		}
	}
	return nil
}

func (a *DirectoryAdapter) ensureManualSkill(targetDir string, entity models.Entity) error {
	sourceSkillFile, sourceDir, err := resolveSkillSource(entity.CanonicalPath)
	if err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	if err := removeSymlinkIfPresent(targetDir); err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	if err := linkSiblingEntries(sourceDir, targetDir, false); err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	raw, err := os.ReadFile(sourceSkillFile)
	if err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	patched, err := patchFrontmatterBool(raw, a.config.ManualFrontmatterFlag, true)
	if err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(targetDir, "SKILL.md"), patched, 0o644); err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	info, err := os.Stat(sourceSkillFile)
	if err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	if err := writeOriginFile(targetDir, ProjectionOrigin{
		CanonicalPath:      entity.CanonicalPath,
		SourceModifiedUnix: info.ModTime().Unix(),
		Mode:               models.VisibilityModeManual,
		HarnessID:          models.HarnessID(a.config.ID),
	}); err != nil {
		return fmt.Errorf("ensureManualSkill: %w", err)
	}
	return nil
}

func expandHomePath(rawPath, homeDir string) string {
	if rawPath == "" {
		return ""
	}
	if rawPath == "~" {
		return homeDir
	}
	if strings.HasPrefix(rawPath, "~/") {
		return filepath.Join(homeDir, strings.TrimPrefix(rawPath, "~/"))
	}
	return rawPath
}
