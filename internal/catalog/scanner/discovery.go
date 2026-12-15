package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type DocumentParserFunc func(kind models.EntityKind, raw string) (models.FrontmatterMeta, string, []models.MarkdownBlock, error)

type ScanOptions struct {
	HomeDir        string
	WorkRoots      []string
	ExtraRoots     []string
	DocumentParser DocumentParserFunc
}

type ScanResult struct {
	Sources   []models.SourceRoot
	Projects  []models.ProjectSummary
	Entities  []models.Entity
	Mounts    []models.MountInstance
	Anomalies []models.DoctorIssue
}

type Scanner struct {
	registry *harnesses.Registry
	resolver *WorktreeResolver
	options  ScanOptions
}

func NewScanner(registry *harnesses.Registry, options ScanOptions) *Scanner {
	return &Scanner{
		registry: registry,
		resolver: NewWorktreeResolver(),
		options:  options,
	}
}

type scanAccumulator struct {
	homeDir       string
	parser        DocumentParserFunc
	sources       map[string]models.SourceRoot
	mounts        []models.MountInstance
	anomalies     []models.DoctorIssue
	seenMountKeys map[string]struct{}
	seenIssueKeys map[string]struct{}
	projectDeltas map[string][]models.WorktreeDelta
	projects      []models.ProjectSummary
}

func (s *Scanner) Scan(ctx context.Context) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, fmt.Errorf("Scan: %w", err)
	}

	homeDir := s.options.HomeDir
	if homeDir == "" {
		resolvedHome, err := os.UserHomeDir()
		if err != nil {
			return ScanResult{}, fmt.Errorf("Scan: %w", err)
		}
		homeDir = resolvedHome
	}
	homeDir = canonicalizePath(homeDir)

	parser := s.options.DocumentParser
	if parser == nil {
		parser = parseDocumentFallback
	}

	acc := &scanAccumulator{
		homeDir:       homeDir,
		parser:        parser,
		sources:       make(map[string]models.SourceRoot),
		seenMountKeys: make(map[string]struct{}),
		seenIssueKeys: make(map[string]struct{}),
		projectDeltas: make(map[string][]models.WorktreeDelta),
	}

	s.discoverGlobalSources(ctx, acc)
	if err := s.discoverProjects(ctx, acc); err != nil {
		return ScanResult{}, fmt.Errorf("Scan: %w", err)
	}

	entities, allMounts := buildEntitiesAndResolve(acc)

	projectEntityCounts := make(map[string]int)
	for _, entity := range entities {
		if entity.ProjectRoot != "" {
			projectEntityCounts[entity.ProjectRoot]++
		}
	}
	for index := range acc.projects {
		acc.projects[index].EntityCount = projectEntityCounts[acc.projects[index].RootPath]
	}

	sources := make([]models.SourceRoot, 0, len(acc.sources))
	for _, source := range acc.sources {
		sources = append(sources, source)
	}
	sort.SliceStable(sources, func(i int, j int) bool {
		return sources[i].ID < sources[j].ID
	})

	sort.SliceStable(acc.anomalies, func(i int, j int) bool {
		if acc.anomalies[i].Kind != acc.anomalies[j].Kind {
			return acc.anomalies[i].Kind < acc.anomalies[j].Kind
		}
		return acc.anomalies[i].TargetPath < acc.anomalies[j].TargetPath
	})

	return ScanResult{
		Sources:   sources,
		Projects:  acc.projects,
		Entities:  entities,
		Mounts:    allMounts,
		Anomalies: acc.anomalies,
	}, nil
}

func (s *Scanner) discoverGlobalSources(ctx context.Context, acc *scanAccumulator) {
	sharedSkillsDir := filepath.Join(acc.homeDir, ".agents", "skills")
	if dirExists(sharedSkillsDir) {
		acc.registerSource(models.SourceRoot{
			ID:       "source:shared-global",
			Kind:     models.SourceKindSharedGlobal,
			RootPath: sharedSkillsDir,
			Label:    "~/.agents/skills",
			Enabled:  true,
		})
		acc.scanSkillsDirectory(skillDirScanParams{
			dirPath: sharedSkillsDir,
			scope:   models.PolicyScopeGlobal,
		})
	}

	engStandardsBase := filepath.Join(acc.homeDir, "work", "engineering-standards", "agents")
	if dirExists(engStandardsBase) {
		acc.registerSource(models.SourceRoot{
			ID:       "source:engineering-standards",
			Kind:     models.SourceKindGitRepo,
			RootPath: filepath.Join(acc.homeDir, "work", "engineering-standards"),
			Label:    "engineering-standards",
			Enabled:  true,
		})
		acc.scanSkillsDirectory(skillDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "skills"),
			scope:   models.PolicyScopeGlobal,
		})
		acc.scanMarkdownDirectory(markdownDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "prompts"),
			kind:    models.EntityKindPrompt,
			scope:   models.PolicyScopeGlobal,
		})
		acc.scanMarkdownDirectory(markdownDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "agents"),
			kind:    models.EntityKindAgent,
			scope:   models.PolicyScopeGlobal,
		})
	}

	dotfilesDir := filepath.Join(acc.homeDir, "dotfiles")
	if dirExists(dotfilesDir) {
		acc.registerSource(models.SourceRoot{
			ID:       "source:dotfiles",
			Kind:     models.SourceKindGitRepo,
			RootPath: dotfilesDir,
			Label:    "dotfiles",
			Enabled:  true,
		})
		acc.scanDotfilesHarness(filepath.Join(dotfilesDir, "codex"), models.HarnessCodex)
		acc.scanDotfilesHarness(filepath.Join(dotfilesDir, "pi"), models.HarnessPi)
	}

	for _, extraRoot := range s.options.ExtraRoots {
		if !dirExists(extraRoot) {
			continue
		}
		acc.scanSkillsDirectory(skillDirScanParams{
			dirPath: filepath.Join(extraRoot, "skills"),
			scope:   models.PolicyScopeGlobal,
		})
	}

	if s.registry == nil {
		return
	}
	for _, adapter := range s.registry.List() {
		descriptor := adapter.Descriptor()
		if descriptor.GlobalRoot != "" {
			acc.registerSource(models.SourceRoot{
				ID:       "source:harness-" + string(descriptor.ID),
				Kind:     models.SourceKindHarnessGlobal,
				RootPath: descriptor.GlobalRoot,
				Label:    descriptor.DisplayName,
				Enabled:  true,
			})
		}
		adapterMounts, err := adapter.DiscoverGlobal(ctx)
		if err != nil {
			continue
		}
		for _, mount := range adapterMounts {
			acc.addMount(mount)
		}
	}
}

func (acc *scanAccumulator) scanDotfilesHarness(root string, harnessID models.HarnessID) {
	if !dirExists(root) {
		return
	}
	acc.scanSkillsDirectory(skillDirScanParams{
		dirPath:   filepath.Join(root, "skills"),
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
	acc.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:   filepath.Join(root, "prompts"),
		kind:      models.EntityKindPrompt,
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
	acc.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:   filepath.Join(root, "agents"),
		kind:      models.EntityKindAgent,
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
}

func (s *Scanner) discoverProjects(ctx context.Context, acc *scanAccumulator) error {
	workRoots := s.options.WorkRoots
	if len(workRoots) == 0 {
		workRoots = []string{filepath.Join(acc.homeDir, "work")}
	}

	candidateDirs := make([]string, 0)
	for _, root := range workRoots {
		if !dirExists(root) {
			continue
		}
		found, err := findGitCandidateDirs(ctx, root, 4)
		if err != nil {
			return fmt.Errorf("discoverProjects: %w", err)
		}
		candidateDirs = append(candidateDirs, found...)
	}

	groups, err := s.resolver.GroupWorktrees(ctx, candidateDirs)
	if err != nil {
		return fmt.Errorf("discoverProjects: %w", err)
	}

	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("discoverProjects: %w", err)
		}
		acc.registerSource(models.SourceRoot{
			ID:           "source:project-" + shortHash(group.PrimaryRoot),
			Kind:         models.SourceKindProject,
			RootPath:     group.PrimaryRoot,
			Label:        group.Name,
			GitCommonDir: group.GitCommonDir,
			Enabled:      true,
		})

		s.scanProjectRoot(ctx, acc, group.PrimaryRoot)

		deltas, deltaErr := s.resolver.ComputeWorktreeDeltas(ctx, group)
		if deltaErr == nil && len(deltas) > 0 {
			acc.projectDeltas[group.PrimaryRoot] = deltas
		}

		acc.projects = append(acc.projects, models.ProjectSummary{
			RootPath:      group.PrimaryRoot,
			Name:          group.Name,
			GitCommonDir:  group.GitCommonDir,
			WorktreeCount: len(group.Worktrees),
			DeltaCount:    len(deltas),
		})
	}
	return nil
}

func (s *Scanner) scanProjectRoot(ctx context.Context, acc *scanAccumulator, projectRoot string) {
	if s.registry != nil {
		for _, adapter := range s.registry.List() {
			adapterMounts, err := adapter.DiscoverProject(ctx, projectRoot)
			if err != nil {
				continue
			}
			for _, mount := range adapterMounts {
				acc.addMount(mount)
			}
		}
	}

	acc.scanSkillsDirectory(skillDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".agents", "skills"),
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	acc.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".agents", "commands"),
		kind:        models.EntityKindPrompt,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	acc.scanSkillsDirectory(skillDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".pi", "skills"),
		harnessID:   models.HarnessPi,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	acc.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".pi", "prompts"),
		kind:        models.EntityKindPrompt,
		harnessID:   models.HarnessPi,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	acc.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".pi", "agents"),
		kind:        models.EntityKindAgent,
		harnessID:   models.HarnessPi,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})

	contextDocs := []struct {
		relPath   string
		name      string
		harnessID models.HarnessID
	}{
		{relPath: "AGENTS.md", name: "AGENTS.md"},
		{relPath: "GEMINI.md", name: "GEMINI.md", harnessID: models.HarnessAntigravity},
		{relPath: "CLAUDE.md", name: "CLAUDE.md"},
		{relPath: filepath.Join(".pi", "APPEND_SYSTEM.md"), name: "APPEND_SYSTEM.md", harnessID: models.HarnessPi},
	}
	for _, doc := range contextDocs {
		fullPath := filepath.Join(projectRoot, doc.relPath)
		if !fileExists(fullPath) {
			continue
		}
		mount := buildMountFromPath(mountBuildParams{
			mountPath:   fullPath,
			slug:        doc.name,
			kind:        models.EntityKindContextDoc,
			harnessID:   doc.harnessID,
			scope:       models.PolicyScopeProject,
			projectRoot: projectRoot,
		})
		acc.addMount(mount)
	}
}

func findGitCandidateDirs(ctx context.Context, root string, maxDepth int) ([]string, error) {
	root = filepath.Clean(root)
	rootDepth := pathDepth(root)
	results := make([]string, 0)

	skipDirs := map[string]struct{}{
		"node_modules": {},
		"vendor":       {},
		".git":         {},
		"dist":         {},
		"target":       {},
		".venv":        {},
	}

	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if path != root {
			if _, shouldSkip := skipDirs[name]; shouldSkip {
				return filepath.SkipDir
			}
		}
		depth := pathDepth(path) - rootDepth
		if depth > maxDepth {
			return filepath.SkipDir
		}
		dotGit := filepath.Join(path, ".git")
		if _, statErr := os.Stat(dotGit); statErr == nil {
			results = append(results, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("findGitCandidateDirs: %w", walkErr)
	}
	return results, nil
}

type skillDirScanParams struct {
	dirPath     string
	harnessID   models.HarnessID
	scope       models.PolicyScope
	projectRoot string
}

func (acc *scanAccumulator) scanSkillsDirectory(params skillDirScanParams) {
	entries, err := os.ReadDir(params.dirPath)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(params.dirPath, name)
		lstatInfo, lstatErr := os.Lstat(fullPath)
		if lstatErr != nil {
			continue
		}
		isSymlink := lstatInfo.Mode()&os.ModeSymlink != 0
		statInfo, statErr := os.Stat(fullPath)
		if statErr != nil {
			if isSymlink {
				acc.addAnomaly(models.DoctorIssue{
					ID:               "issue:broken-symlink:" + shortHash(fullPath),
					Kind:             models.IssueBrokenSymlink,
					Severity:         models.IssueSeverityError,
					Title:            fmt.Sprintf("Broken symlink: %s", name),
					Detail:           fmt.Sprintf("Symlink %s points to a missing target", fullPath),
					EntityName:       name,
					HarnessID:        params.harnessID,
					TargetPath:       fullPath,
					SuggestedActions: []models.FixAction{models.FixActionRemoveBrokenLink},
				})
				acc.addMount(models.MountInstance{
					ID:            "mount:" + shortHash(fullPath+":"+string(params.harnessID)),
					CanonicalName: name,
					EntityKind:    models.EntityKindSkill,
					HarnessID:     params.harnessID,
					Scope:         params.scope,
					ProjectRoot:   params.projectRoot,
					MountPath:     fullPath,
					IsSymlink:     true,
					IsBroken:      true,
					DetectedMode:  models.VisibilityModeOff,
				})
			}
			continue
		}
		if !statInfo.IsDir() {
			continue
		}

		skillMDPath := filepath.Join(fullPath, "SKILL.md")
		if fileExists(skillMDPath) {
			mount := buildMountFromPath(mountBuildParams{
				mountPath:   skillMDPath,
				slug:        name,
				kind:        models.EntityKindSkill,
				harnessID:   params.harnessID,
				scope:       params.scope,
				projectRoot: params.projectRoot,
				dirSymlink:  isSymlink,
			})
			acc.addMount(mount)
			continue
		}

		if hasNestedSkillPacks(fullPath) {
			acc.addAnomaly(models.DoctorIssue{
				ID:         "issue:nested-pack:" + shortHash(fullPath),
				Kind:       models.IssueNestedSkillPack,
				Severity:   models.IssueSeverityWarning,
				Title:      fmt.Sprintf("Nested skill pack: %s", name),
				Detail:     fmt.Sprintf("Directory %s contains child skill directories instead of a direct SKILL.md", fullPath),
				EntityName: name,
				HarnessID:  params.harnessID,
				TargetPath: fullPath,
			})
			continue
		}

		acc.addAnomaly(models.DoctorIssue{
			ID:         "issue:missing-skill-md:" + shortHash(fullPath),
			Kind:       models.IssueMissingSkillMD,
			Severity:   models.IssueSeverityWarning,
			Title:      fmt.Sprintf("Missing SKILL.md: %s", name),
			Detail:     fmt.Sprintf("Directory %s inside skills root does not contain SKILL.md", fullPath),
			EntityName: name,
			HarnessID:  params.harnessID,
			TargetPath: fullPath,
		})
	}
}

func hasNestedSkillPacks(dirPath string) bool {
	children, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}
	for _, child := range children {
		if !child.IsDir() {
			continue
		}
		if fileExists(filepath.Join(dirPath, child.Name(), "SKILL.md")) {
			return true
		}
	}
	return false
}

type markdownDirScanParams struct {
	dirPath     string
	kind        models.EntityKind
	harnessID   models.HarnessID
	scope       models.PolicyScope
	projectRoot string
}

func (acc *scanAccumulator) scanMarkdownDirectory(params markdownDirScanParams) {
	entries, err := os.ReadDir(params.dirPath)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		fullPath := filepath.Join(params.dirPath, name)
		lstatInfo, lstatErr := os.Lstat(fullPath)
		if lstatErr != nil {
			continue
		}
		isSymlink := lstatInfo.Mode()&os.ModeSymlink != 0
		statInfo, statErr := os.Stat(fullPath)
		if statErr != nil {
			if isSymlink {
				acc.addAnomaly(models.DoctorIssue{
					ID:               "issue:broken-symlink:" + shortHash(fullPath),
					Kind:             models.IssueBrokenSymlink,
					Severity:         models.IssueSeverityError,
					Title:            fmt.Sprintf("Broken symlink: %s", name),
					Detail:           fmt.Sprintf("Symlink %s points to a missing target", fullPath),
					EntityName:       strings.TrimSuffix(name, filepath.Ext(name)),
					HarnessID:        params.harnessID,
					TargetPath:       fullPath,
					SuggestedActions: []models.FixAction{models.FixActionRemoveBrokenLink},
				})
			}
			continue
		}
		if statInfo.IsDir() {
			continue
		}
		slug := strings.TrimSuffix(name, filepath.Ext(name))
		mount := buildMountFromPath(mountBuildParams{
			mountPath:   fullPath,
			slug:        slug,
			kind:        params.kind,
			harnessID:   params.harnessID,
			scope:       params.scope,
			projectRoot: params.projectRoot,
			dirSymlink:  isSymlink,
		})
		acc.addMount(mount)
	}
}

type mountBuildParams struct {
	mountPath   string
	slug        string
	kind        models.EntityKind
	harnessID   models.HarnessID
	scope       models.PolicyScope
	projectRoot string
	dirSymlink  bool
}

func buildMountFromPath(params mountBuildParams) models.MountInstance {
	lstatInfo, err := os.Lstat(params.mountPath)
	isSymlink := params.dirSymlink
	if err == nil && lstatInfo.Mode()&os.ModeSymlink != 0 {
		isSymlink = true
	}
	realPath, evalErr := filepath.EvalSymlinks(params.mountPath)
	if evalErr != nil {
		realPath = filepath.Clean(params.mountPath)
	}
	mountSHA := ""
	if data, readErr := os.ReadFile(params.mountPath); readErr == nil {
		sum := sha256.Sum256(data)
		mountSHA = hex.EncodeToString(sum[:])
	}
	return models.MountInstance{
		ID:            "mount:" + shortHash(params.mountPath+":"+string(params.harnessID)),
		CanonicalName: params.slug,
		EntityKind:    params.kind,
		HarnessID:     params.harnessID,
		Scope:         params.scope,
		ProjectRoot:   params.projectRoot,
		MountPath:     filepath.Clean(params.mountPath),
		RealPath:      filepath.Clean(realPath),
		IsSymlink:     isSymlink,
		DetectedMode:  models.VisibilityModeAuto,
		MountSHA256:   mountSHA,
	}
}

func (acc *scanAccumulator) registerSource(source models.SourceRoot) {
	if source.ID == "" {
		return
	}
	if _, exists := acc.sources[source.ID]; !exists {
		acc.sources[source.ID] = source
	}
}

func (acc *scanAccumulator) addMount(mount models.MountInstance) {
	key := fmt.Sprintf("%s|%s|%s", mount.MountPath, mount.HarnessID, mount.EntityKind)
	if _, exists := acc.seenMountKeys[key]; exists {
		return
	}
	acc.seenMountKeys[key] = struct{}{}
	acc.mounts = append(acc.mounts, mount)
}

func (acc *scanAccumulator) addAnomaly(issue models.DoctorIssue) {
	key := fmt.Sprintf("%s|%s", issue.Kind, issue.TargetPath)
	if _, exists := acc.seenIssueKeys[key]; exists {
		return
	}
	acc.seenIssueKeys[key] = struct{}{}
	acc.anomalies = append(acc.anomalies, issue)
}

func buildEntitiesAndResolve(acc *scanAccumulator) ([]models.Entity, []models.MountInstance) {
	byRealPath := make(map[string]*models.Entity)
	entityOrder := make([]string, 0)

	for _, mount := range acc.mounts {
		if mount.IsBroken {
			continue
		}
		realPath := mount.RealPath
		if realPath == "" {
			resolved, err := filepath.EvalSymlinks(mount.MountPath)
			if err == nil {
				realPath = filepath.Clean(resolved)
			} else {
				realPath = filepath.Clean(mount.MountPath)
			}
			mount.RealPath = realPath
		}

		entity, exists := byRealPath[realPath]
		if !exists {
			created := createEntityFromMount(acc, mount)
			byRealPath[realPath] = &created
			entityOrder = append(entityOrder, realPath)
			entity = &created
		}
		mount.EntityID = entity.ID
		entity.Mounts = append(entity.Mounts, mount)
	}

	entities := make([]models.Entity, 0, len(entityOrder))
	for _, realPath := range entityOrder {
		entities = append(entities, *byRealPath[realPath])
	}

	entities = mergeSplitBrainGlobalSkills(acc, entities)

	allMounts := make([]models.MountInstance, 0, len(acc.mounts))
	for _, entity := range entities {
		allMounts = append(allMounts, entity.Mounts...)
	}
	for _, mount := range acc.mounts {
		if mount.IsBroken {
			allMounts = append(allMounts, mount)
		}
	}

	sort.SliceStable(entities, func(i int, j int) bool {
		if entities[i].Kind != entities[j].Kind {
			return entities[i].Kind < entities[j].Kind
		}
		if entities[i].CanonicalName != entities[j].CanonicalName {
			return entities[i].CanonicalName < entities[j].CanonicalName
		}
		return entities[i].ID < entities[j].ID
	})

	return entities, allMounts
}

func createEntityFromMount(acc *scanAccumulator, mount models.MountInstance) models.Entity {
	source := classifySourceForPath(acc, mount.RealPath, mount.ProjectRoot)
	acc.registerSource(source)

	rawBytes, readErr := os.ReadFile(mount.RealPath)
	rawContent := ""
	contentSHA := mount.MountSHA256
	updatedAt := time.Now().UTC()
	if readErr == nil {
		rawContent = string(rawBytes)
		sum := sha256.Sum256(rawBytes)
		contentSHA = hex.EncodeToString(sum[:])
	}
	if statInfo, statErr := os.Stat(mount.RealPath); statErr == nil {
		updatedAt = statInfo.ModTime().UTC()
	}

	frontmatter, body, blocks, _ := acc.parser(mount.EntityKind, rawContent)

	canonicalName := mount.CanonicalName
	if canonicalName == "" {
		canonicalName = deriveSlugFromPath(mount.RealPath, mount.EntityKind)
	}
	displayName := canonicalName
	if frontmatter.Name != "" {
		displayName = frontmatter.Name
		if mount.EntityKind == models.EntityKindSkill && frontmatter.Name != canonicalName {
			acc.addAnomaly(models.DoctorIssue{
				ID:            "issue:name-mismatch:" + shortHash(mount.RealPath),
				Kind:          models.IssueNameMismatch,
				Severity:      models.IssueSeverityWarning,
				Title:         fmt.Sprintf("Name mismatch: %s vs %s", canonicalName, frontmatter.Name),
				Detail:        fmt.Sprintf("Directory slug %q does not match frontmatter name %q", canonicalName, frontmatter.Name),
				EntityName:    canonicalName,
				HarnessID:     mount.HarnessID,
				TargetPath:    mount.MountPath,
				CanonicalPath: mount.RealPath,
			})
		}
	}

	entityID := fmt.Sprintf("entity:%s:%s", mount.EntityKind, shortHash(mount.RealPath))

	var deltas []models.WorktreeDelta
	if mount.ProjectRoot != "" {
		if projectDeltas, hasDeltas := acc.projectDeltas[mount.ProjectRoot]; hasDeltas {
			relPath, relErr := filepath.Rel(mount.ProjectRoot, mount.MountPath)
			if relErr == nil {
				slashedRel := filepath.ToSlash(relPath)
				for _, delta := range projectDeltas {
					if delta.RelativePath == slashedRel {
						deltas = append(deltas, delta)
					}
				}
			}
		}
	}

	return models.Entity{
		ID:             entityID,
		Kind:           mount.EntityKind,
		CanonicalName:  canonicalName,
		DisplayName:    displayName,
		CanonicalPath:  mount.RealPath,
		SourceID:       source.ID,
		SourceLabel:    source.Label,
		ProjectRoot:    mount.ProjectRoot,
		ContentSHA256:  contentSHA,
		Description:    frontmatter.Description,
		Frontmatter:    frontmatter,
		Blocks:         blocks,
		WorktreeDeltas: deltas,
		BodyTokens:     estimateTokens(body),
		DescTokens:     estimateTokens(frontmatter.Description),
		IsBuiltin:      mount.IsBuiltin,
		UpdatedAt:      updatedAt,
	}
}

func mergeSplitBrainGlobalSkills(acc *scanAccumulator, entities []models.Entity) []models.Entity {
	sharedPrefix := filepath.Clean(filepath.Join(acc.homeDir, ".agents", "skills")) + string(filepath.Separator)

	gitSkillByName := make(map[string]int)
	for index, entity := range entities {
		if entity.Kind != models.EntityKindSkill || entity.ProjectRoot != "" {
			continue
		}
		source, exists := acc.sources[entity.SourceID]
		if exists && source.Kind == models.SourceKindGitRepo {
			gitSkillByName[entity.CanonicalName] = index
		}
	}

	mergedIndices := make(map[int]struct{})
	for index, entity := range entities {
		if entity.Kind != models.EntityKindSkill || entity.ProjectRoot != "" {
			continue
		}
		if !strings.HasPrefix(entity.CanonicalPath, sharedPrefix) {
			continue
		}
		gitIndex, hasGit := gitSkillByName[entity.CanonicalName]
		if !hasGit || gitIndex == index {
			continue
		}

		canonical := &entities[gitIndex]
		for _, mount := range entity.Mounts {
			mount.EntityID = canonical.ID
			canonical.Mounts = append(canonical.Mounts, mount)
		}
		if canonical.ContentSHA256 != entity.ContentSHA256 {
			canonical.HasDrift = true
		}
		mergedIndices[index] = struct{}{}
	}

	if len(mergedIndices) == 0 {
		return entities
	}
	filtered := make([]models.Entity, 0, len(entities)-len(mergedIndices))
	for index, entity := range entities {
		if _, merged := mergedIndices[index]; merged {
			continue
		}
		filtered = append(filtered, entity)
	}
	return filtered
}

func classifySourceForPath(acc *scanAccumulator, realPath string, projectRoot string) models.SourceRoot {
	slashed := filepath.ToSlash(realPath)
	switch {
	case strings.Contains(slashed, "/opt/homebrew/") || strings.Contains(slashed, "/usr/local/Cellar/"):
		return models.SourceRoot{
			ID:         "source:homebrew",
			Kind:       models.SourceKindPackage,
			RootPath:   "/opt/homebrew",
			Label:      "Homebrew",
			IsReadOnly: true,
			Enabled:    true,
		}
	case strings.Contains(slashed, "/engineering-standards/"):
		return models.SourceRoot{
			ID:       "source:engineering-standards",
			Kind:     models.SourceKindGitRepo,
			RootPath: filepath.Join(acc.homeDir, "work", "engineering-standards"),
			Label:    "engineering-standards",
			Enabled:  true,
		}
	case strings.HasPrefix(realPath, filepath.Join(acc.homeDir, "dotfiles")):
		return models.SourceRoot{
			ID:       "source:dotfiles",
			Kind:     models.SourceKindGitRepo,
			RootPath: filepath.Join(acc.homeDir, "dotfiles"),
			Label:    "dotfiles",
			Enabled:  true,
		}
	case strings.HasPrefix(realPath, filepath.Join(acc.homeDir, ".agents", "skills")):
		return models.SourceRoot{
			ID:       "source:shared-global",
			Kind:     models.SourceKindSharedGlobal,
			RootPath: filepath.Join(acc.homeDir, ".agents", "skills"),
			Label:    "~/.agents/skills",
			Enabled:  true,
		}
	case projectRoot != "":
		return models.SourceRoot{
			ID:       "source:project-" + shortHash(projectRoot),
			Kind:     models.SourceKindProject,
			RootPath: projectRoot,
			Label:    filepath.Base(projectRoot),
			Enabled:  true,
		}
	default:
		return models.SourceRoot{
			ID:       "source:local-" + shortHash(filepath.Dir(realPath)),
			Kind:     models.SourceKindHarnessGlobal,
			RootPath: filepath.Dir(realPath),
			Label:    filepath.Base(filepath.Dir(realPath)),
			Enabled:  true,
		}
	}
}

func parseDocumentFallback(kind models.EntityKind, raw string) (models.FrontmatterMeta, string, []models.MarkdownBlock, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var meta models.FrontmatterMeta
	bodyStartLine := 0

	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		endIndex := -1
		for index := 1; index < len(lines); index++ {
			if strings.TrimSpace(lines[index]) == "---" {
				endIndex = index
				break
			}
		}
		if endIndex > 0 {
			yamlText := strings.Join(lines[1:endIndex], "\n")
			meta = parseFrontmatterYAML(yamlText)
			bodyStartLine = endIndex + 1
		}
	}

	bodyLines := lines[bodyStartLine:]
	body := strings.Join(bodyLines, "\n")
	blocks := splitMarkdownBlocks(bodyLines, bodyStartLine+1)
	_ = kind
	return meta, body, blocks, nil
}

func parseFrontmatterYAML(yamlText string) models.FrontmatterMeta {
	rawFields := make(map[string]any)
	lines := strings.Split(yamlText, "\n")
	currentListKey := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") && currentListKey != "" {
			item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
			existing, _ := rawFields[currentListKey].([]any)
			rawFields[currentListKey] = append(existing, item)
			continue
		}
		colonIndex := strings.Index(trimmed, ":")
		if colonIndex <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:colonIndex])
		val := strings.TrimSpace(trimmed[colonIndex+1:])
		currentListKey = ""
		if val == "" {
			currentListKey = key
			continue
		}
		unquoted := strings.Trim(val, `"'`)
		switch strings.ToLower(unquoted) {
		case "true":
			rawFields[key] = true
		case "false":
			rawFields[key] = false
		default:
			rawFields[key] = unquoted
		}
	}

	meta := models.FrontmatterMeta{
		Name:         stringFromMap(rawFields, "name"),
		Description:  stringFromMap(rawFields, "description"),
		ArgumentHint: stringFromMap(rawFields, "argument-hint"),
		Skills:       stringSliceFromMap(rawFields, "skills"),
		ExcludeTools: stringSliceFromMap(rawFields, "exclude-tools"),
		RawFields:    rawFields,
	}
	if value, ok := rawFields["disable-model-invocation"].(bool); ok {
		meta.DisableModelInvocation = value
	}
	if value, ok := rawFields["allow-implicit-invocation"].(bool); ok {
		meta.AllowImplicitInvocation = &value
	}
	return meta
}

func splitMarkdownBlocks(lines []string, startLineOffset int) []models.MarkdownBlock {
	blocks := make([]models.MarkdownBlock, 0)
	currentHeading := ""
	currentStart := -1
	currentLines := make([]string, 0)

	flush := func(endLine int) {
		text := strings.TrimSpace(strings.Join(currentLines, "\n"))
		if text == "" {
			currentLines = nil
			currentStart = -1
			return
		}
		blockID := fmt.Sprintf("B%d", len(blocks)+1)
		blocks = append(blocks, models.MarkdownBlock{
			ID:        blockID,
			LineStart: currentStart,
			LineEnd:   endLine,
			Heading:   currentHeading,
			Text:      text,
		})
		currentLines = nil
		currentStart = -1
	}

	for index, line := range lines {
		lineNum := startLineOffset + index
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "#"):
			if len(currentLines) > 0 {
				flush(lineNum - 1)
			}
			currentHeading = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			currentStart = lineNum
			currentLines = []string{line}
		case trimmed == "":
			if len(currentLines) > 0 {
				flush(lineNum - 1)
			}
		default:
			if currentStart < 0 {
				currentStart = lineNum
			}
			currentLines = append(currentLines, line)
		}
	}
	if len(currentLines) > 0 {
		flush(startLineOffset + len(lines) - 1)
	}
	return blocks
}

func stringFromMap(values map[string]any, key string) string {
	raw, exists := values[key]
	if !exists || raw == nil {
		return ""
	}
	text, ok := raw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func stringSliceFromMap(values map[string]any, key string) []string {
	raw, exists := values[key]
	if !exists || raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, isStr := item.(string); isStr && strings.TrimSpace(text) != "" {
			result = append(result, strings.TrimSpace(text))
		}
	}
	return result
}

func deriveSlugFromPath(path string, kind models.EntityKind) string {
	if kind == models.EntityKindSkill && filepath.Base(path) == "SKILL.md" {
		return filepath.Base(filepath.Dir(path))
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func estimateTokens(text string) int {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	return (len(trimmed) + 3) / 4
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

func pathDepth(path string) int {
	cleaned := filepath.Clean(path)
	return strings.Count(cleaned, string(filepath.Separator))
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
