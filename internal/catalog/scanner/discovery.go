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

	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type DocumentParseOutput struct {
	Frontmatter models.FrontmatterMeta
	Body        string
	Blocks      []models.MarkdownBlock
}

type DocumentParserFunc func(kind models.EntityKind, raw string) (DocumentParseOutput, error)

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

type skillDirScanParams struct {
	dirPath     string
	harnessID   models.HarnessID
	scope       models.PolicyScope
	projectRoot string
}

type markdownDirScanParams struct {
	dirPath     string
	kind        models.EntityKind
	harnessID   models.HarnessID
	scope       models.PolicyScope
	projectRoot string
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

type resolvedEntitiesResult struct {
	entities []models.Entity
	mounts   []models.MountInstance
}

func NewScanner(registry *harnesses.Registry, options ScanOptions) *Scanner {
	return &Scanner{
		registry: registry,
		resolver: NewWorktreeResolver(),
		options:  options,
	}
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

	accumulator := &scanAccumulator{
		homeDir:       homeDir,
		parser:        parser,
		sources:       make(map[string]models.SourceRoot),
		seenMountKeys: make(map[string]struct{}),
		seenIssueKeys: make(map[string]struct{}),
		projectDeltas: make(map[string][]models.WorktreeDelta),
	}

	s.discoverGlobalSources(ctx, accumulator)
	if err := s.discoverProjects(ctx, accumulator); err != nil {
		return ScanResult{}, fmt.Errorf("Scan: %w", err)
	}

	resolved := buildEntitiesAndResolve(accumulator)

	projectEntityCounts := make(map[string]int)
	for _, entity := range resolved.entities {
		if entity.ProjectRoot != "" {
			projectEntityCounts[entity.ProjectRoot]++
		}
	}
	for index := range accumulator.projects {
		accumulator.projects[index].EntityCount = projectEntityCounts[accumulator.projects[index].RootPath]
	}

	sources := make([]models.SourceRoot, 0, len(accumulator.sources))
	for _, source := range accumulator.sources {
		sources = append(sources, source)
	}
	sort.SliceStable(sources, func(i int, j int) bool {
		return sources[i].ID < sources[j].ID
	})

	sort.SliceStable(accumulator.anomalies, func(i int, j int) bool {
		if accumulator.anomalies[i].Kind != accumulator.anomalies[j].Kind {
			return accumulator.anomalies[i].Kind < accumulator.anomalies[j].Kind
		}
		return accumulator.anomalies[i].TargetPath < accumulator.anomalies[j].TargetPath
	})

	return ScanResult{
		Sources:   sources,
		Projects:  accumulator.projects,
		Entities:  resolved.entities,
		Mounts:    resolved.mounts,
		Anomalies: accumulator.anomalies,
	}, nil
}

func (s *Scanner) discoverGlobalSources(ctx context.Context, accumulator *scanAccumulator) {
	sharedSkillsDir := filepath.Join(accumulator.homeDir, ".agents", "skills")
	if dirExists(sharedSkillsDir) {
		accumulator.registerSource(models.SourceRoot{
			ID:       "source:shared-global",
			Kind:     models.SourceKindSharedGlobal,
			RootPath: sharedSkillsDir,
			Label:    "~/.agents/skills",
			Enabled:  true,
		})
		accumulator.scanSkillsDirectory(skillDirScanParams{
			dirPath: sharedSkillsDir,
			scope:   models.PolicyScopeGlobal,
		})
	}

	engStandardsBase := filepath.Join(accumulator.homeDir, "work", "engineering-standards", "agents")
	if dirExists(engStandardsBase) {
		accumulator.registerSource(models.SourceRoot{
			ID:       "source:engineering-standards",
			Kind:     models.SourceKindGitRepo,
			RootPath: filepath.Join(accumulator.homeDir, "work", "engineering-standards"),
			Label:    "engineering-standards",
			Enabled:  true,
		})
		accumulator.scanSkillsDirectory(skillDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "skills"),
			scope:   models.PolicyScopeGlobal,
		})
		accumulator.scanMarkdownDirectory(markdownDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "prompts"),
			kind:    models.EntityKindPrompt,
			scope:   models.PolicyScopeGlobal,
		})
		accumulator.scanMarkdownDirectory(markdownDirScanParams{
			dirPath: filepath.Join(engStandardsBase, "agents"),
			kind:    models.EntityKindAgent,
			scope:   models.PolicyScopeGlobal,
		})
	}

	dotfilesDir := filepath.Join(accumulator.homeDir, "dotfiles")
	if dirExists(dotfilesDir) {
		accumulator.registerSource(models.SourceRoot{
			ID:       "source:dotfiles",
			Kind:     models.SourceKindGitRepo,
			RootPath: dotfilesDir,
			Label:    "dotfiles",
			Enabled:  true,
		})
		accumulator.scanDotfilesHarness(filepath.Join(dotfilesDir, "codex"), models.HarnessCodex)
		accumulator.scanDotfilesHarness(filepath.Join(dotfilesDir, "pi"), models.HarnessPi)
	}

	for _, extraRoot := range s.options.ExtraRoots {
		if !dirExists(extraRoot) {
			continue
		}
		accumulator.scanSkillsDirectory(skillDirScanParams{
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
			accumulator.registerSource(models.SourceRoot{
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
			accumulator.addMount(mount)
		}
	}
}

func (s *Scanner) discoverProjects(ctx context.Context, accumulator *scanAccumulator) error {
	workRoots := s.options.WorkRoots
	if len(workRoots) == 0 {
		workRoots = []string{filepath.Join(accumulator.homeDir, "work")}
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
		accumulator.registerSource(models.SourceRoot{
			ID:           "source:project-" + shortHash(group.PrimaryRoot),
			Kind:         models.SourceKindProject,
			RootPath:     group.PrimaryRoot,
			Label:        group.Name,
			GitCommonDir: group.GitCommonDir,
			Enabled:      true,
		})

		s.scanProjectRoot(ctx, accumulator, group.PrimaryRoot)

		deltas, deltaErr := s.resolver.ComputeWorktreeDeltas(ctx, group)
		if deltaErr != nil {
			return fmt.Errorf("discoverProjects: %w", deltaErr)
		}
		if len(deltas) > 0 {
			accumulator.projectDeltas[group.PrimaryRoot] = deltas
		}

		accumulator.projects = append(accumulator.projects, models.ProjectSummary{
			RootPath:      group.PrimaryRoot,
			Name:          group.Name,
			GitCommonDir:  group.GitCommonDir,
			WorktreeCount: len(group.Worktrees),
			DeltaCount:    len(deltas),
		})
	}
	return nil
}

func (s *Scanner) scanProjectRoot(ctx context.Context, accumulator *scanAccumulator, projectRoot string) {
	if s.registry != nil {
		for _, adapter := range s.registry.List() {
			adapterMounts, err := adapter.DiscoverProject(ctx, projectRoot)
			if err != nil {
				continue
			}
			for _, mount := range adapterMounts {
				accumulator.addMount(mount)
			}
		}
	}

	accumulator.scanSkillsDirectory(skillDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".agents", "skills"),
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	accumulator.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".agents", "commands"),
		kind:        models.EntityKindPrompt,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	accumulator.scanSkillsDirectory(skillDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".pi", "skills"),
		harnessID:   models.HarnessPi,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	accumulator.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:     filepath.Join(projectRoot, ".pi", "prompts"),
		kind:        models.EntityKindPrompt,
		harnessID:   models.HarnessPi,
		scope:       models.PolicyScopeProject,
		projectRoot: projectRoot,
	})
	accumulator.scanMarkdownDirectory(markdownDirScanParams{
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
		accumulator.addMount(mount)
	}
}

func (accumulator *scanAccumulator) scanDotfilesHarness(root string, harnessID models.HarnessID) {
	if !dirExists(root) {
		return
	}
	accumulator.scanSkillsDirectory(skillDirScanParams{
		dirPath:   filepath.Join(root, "skills"),
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
	accumulator.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:   filepath.Join(root, "prompts"),
		kind:      models.EntityKindPrompt,
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
	accumulator.scanMarkdownDirectory(markdownDirScanParams{
		dirPath:   filepath.Join(root, "agents"),
		kind:      models.EntityKindAgent,
		harnessID: harnessID,
		scope:     models.PolicyScopeGlobal,
	})
}

func (accumulator *scanAccumulator) scanSkillsDirectory(params skillDirScanParams) {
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
				accumulator.addAnomaly(models.DoctorIssue{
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
				accumulator.addMount(models.MountInstance{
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
			accumulator.addMount(mount)
			continue
		}

		if hasNestedSkillPacks(fullPath) {
			accumulator.addAnomaly(models.DoctorIssue{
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

		accumulator.addAnomaly(models.DoctorIssue{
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

func (accumulator *scanAccumulator) scanMarkdownDirectory(params markdownDirScanParams) {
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
				accumulator.addAnomaly(models.DoctorIssue{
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
		accumulator.addMount(mount)
	}
}

func (accumulator *scanAccumulator) registerSource(source models.SourceRoot) {
	if source.ID == "" {
		return
	}
	if _, exists := accumulator.sources[source.ID]; !exists {
		accumulator.sources[source.ID] = source
	}
}

func (accumulator *scanAccumulator) addMount(mount models.MountInstance) {
	key := fmt.Sprintf("%s|%s|%s", mount.MountPath, mount.HarnessID, mount.EntityKind)
	if _, exists := accumulator.seenMountKeys[key]; exists {
		return
	}
	accumulator.seenMountKeys[key] = struct{}{}
	accumulator.mounts = append(accumulator.mounts, mount)
}

func (accumulator *scanAccumulator) addAnomaly(issue models.DoctorIssue) {
	key := fmt.Sprintf("%s|%s", issue.Kind, issue.TargetPath)
	if _, exists := accumulator.seenIssueKeys[key]; exists {
		return
	}
	accumulator.seenIssueKeys[key] = struct{}{}
	accumulator.anomalies = append(accumulator.anomalies, issue)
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

type entityKey struct {
	kind        models.EntityKind
	name        string
	projectRoot string
}

type entityGroup struct {
	entity            models.Entity
	canonicalPriority int
	sourceKind        models.SourceKind
}

// buildEntitiesAndResolve groups mounts into entities. Skills are keyed by
// (CanonicalName, ProjectRoot), so exactly one entity exists per skill and every physical or
// symlinked copy of it is a mount of that entity. Other kinds are keyed by document path, so
// same-named context documents in different locations stay separate entities. The canonical
// document of a skill mount whose RealPath is a directory is <RealPath>/SKILL.md: scanner
// mounts and adapter mounts of one skill resolve to the same entity. A skill mount without a
// document and a broken mount without an entity are dropped from the result; the
// missing_skill_md and broken_symlink anomalies already report them.
func buildEntitiesAndResolve(accumulator *scanAccumulator) resolvedEntitiesResult {
	groups := make(map[string]*entityGroup)
	groupOrder := make([]string, 0)

	for index := range accumulator.mounts {
		mount := &accumulator.mounts[index]
		if mount.IsBroken {
			continue
		}
		if mount.RealPath == "" {
			resolved, err := filepath.EvalSymlinks(mount.MountPath)
			if err == nil {
				mount.RealPath = filepath.Clean(resolved)
			} else {
				mount.RealPath = filepath.Clean(mount.MountPath)
			}
		}
		documentPath := resolveMountDocument(*mount)

		if mount.EntityKind == models.EntityKindSkill && documentPath == mount.RealPath && dirExists(documentPath) {
			continue
		}
		key := entityKey{kind: mount.EntityKind, projectRoot: mount.ProjectRoot}
		if mount.EntityKind == models.EntityKindSkill {
			key.name = mount.CanonicalName
			if key.name == "" {
				key.name = deriveSlugFromPath(documentPath, mount.EntityKind)
				mount.CanonicalName = key.name
			}
		} else {
			key.name = documentPath
		}
		group, exists := groups[mountKey(key)]
		if !exists {
			source := classifySourceForPath(accumulator, documentPath, mount.ProjectRoot)
			accumulator.registerSource(source)
			group = &entityGroup{
				entity:            createEntityFromMount(accumulator, *mount, documentPath, source),
				canonicalPriority: sourcePriority(source.Kind),
				sourceKind:        source.Kind,
			}
			groups[mountKey(key)] = group
			groupOrder = append(groupOrder, mountKey(key))
		} else if priority := sourcePriority(classifySourceForPath(accumulator, documentPath, mount.ProjectRoot).Kind); priority < group.canonicalPriority {
			source := classifySourceForPath(accumulator, documentPath, mount.ProjectRoot)
			accumulator.registerSource(source)
			rebuilt := createEntityFromMount(accumulator, *mount, documentPath, source)
			rebuilt.Mounts = group.entity.Mounts
			rebuilt.WorktreeDeltas = group.entity.WorktreeDeltas
			for mountIndex := range rebuilt.Mounts {
				rebuilt.Mounts[mountIndex].EntityID = rebuilt.ID
			}
			group.entity = rebuilt
			group.canonicalPriority = priority
			group.sourceKind = source.Kind
		}

		attachMatchingWorktreeDeltas(accumulator, &group.entity, *mount)
		mount.EntityID = group.entity.ID
		group.entity.Mounts = append(group.entity.Mounts, *mount)
	}

	for index := range accumulator.mounts {
		mount := &accumulator.mounts[index]
		if !mount.IsBroken {
			continue
		}
		key := entityKey{kind: mount.EntityKind, name: mount.CanonicalName, projectRoot: mount.ProjectRoot}
		if mount.EntityKind != models.EntityKindSkill {
			continue
		}
		group, exists := groups[mountKey(key)]
		if !exists {
			continue
		}
		mount.EntityID = group.entity.ID
		group.entity.Mounts = append(group.entity.Mounts, *mount)
	}

	entities := make([]models.Entity, 0, len(groupOrder))
	for _, key := range groupOrder {
		entity := groups[key].entity
		entity.HasDrift = hasPhysicalDrift(entity.Mounts)
		entities = append(entities, entity)
	}

	allMounts := make([]models.MountInstance, 0, len(accumulator.mounts))
	for _, entity := range entities {
		allMounts = append(allMounts, entity.Mounts...)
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

	return resolvedEntitiesResult{
		entities: entities,
		mounts:   allMounts,
	}
}

func mountKey(key entityKey) string {
	return string(key.kind) + "\x00" + key.name + "\x00" + key.projectRoot
}

// resolveMountDocument returns the path of the document that backs a mount. Skill mounts
// whose real path is a directory are backed by <dir>/SKILL.md when that file exists.
func resolveMountDocument(mount models.MountInstance) string {
	documentPath := filepath.Clean(mount.RealPath)
	if mount.EntityKind != models.EntityKindSkill {
		return documentPath
	}
	info, err := os.Stat(documentPath)
	if err != nil || !info.IsDir() {
		return documentPath
	}
	skillFile := filepath.Join(documentPath, "SKILL.md")
	if fileExists(skillFile) {
		return skillFile
	}
	return documentPath
}

// sourcePriority orders candidate canonical documents: git-tracked copies first, then the
// shared ~/.agents/skills root, then everything else.
func sourcePriority(kind models.SourceKind) int {
	switch kind {
	case models.SourceKindGitRepo:
		return 0
	case models.SourceKindSharedGlobal:
		return 1
	default:
		return 2
	}
}

// hasPhysicalDrift reports whether several physical (non-symlink) mounts of one entity
// carry different content.
func hasPhysicalDrift(mounts []models.MountInstance) bool {
	hashes := make(map[string]struct{})
	physicalCount := 0
	for _, mount := range mounts {
		if mount.IsSymlink || mount.IsBroken || mount.MountSHA256 == "" {
			continue
		}
		physicalCount++
		hashes[mount.MountSHA256] = struct{}{}
	}
	return physicalCount > 1 && len(hashes) > 1
}

func attachMatchingWorktreeDeltas(accumulator *scanAccumulator, entity *models.Entity, mount models.MountInstance) {
	if mount.ProjectRoot == "" {
		return
	}
	projectDeltas, hasDeltas := accumulator.projectDeltas[mount.ProjectRoot]
	if !hasDeltas {
		return
	}
	relativePath, relativeErr := filepath.Rel(mount.ProjectRoot, mount.MountPath)
	if relativeErr != nil {
		return
	}
	slashedRel := filepath.ToSlash(relativePath)
	existingKeys := make(map[string]struct{}, len(entity.WorktreeDeltas))
	for _, existing := range entity.WorktreeDeltas {
		existingKeys[existing.WorktreePath+"|"+existing.RelativePath] = struct{}{}
	}
	for _, delta := range projectDeltas {
		if delta.RelativePath != slashedRel {
			continue
		}
		key := delta.WorktreePath + "|" + delta.RelativePath
		if _, exists := existingKeys[key]; exists {
			continue
		}
		existingKeys[key] = struct{}{}
		entity.WorktreeDeltas = append(entity.WorktreeDeltas, delta)
	}
}

func createEntityFromMount(
	accumulator *scanAccumulator,
	mount models.MountInstance,
	documentPath string,
	source models.SourceRoot,
) models.Entity {

	rawBytes, readErr := os.ReadFile(documentPath)
	rawContent := ""
	contentSHA := mount.MountSHA256
	updatedAt := time.Now().UTC()
	if readErr == nil {
		rawContent = string(rawBytes)
		sum := sha256.Sum256(rawBytes)
		contentSHA = hex.EncodeToString(sum[:])
	}
	if statInfo, statErr := os.Stat(documentPath); statErr == nil {
		updatedAt = statInfo.ModTime().UTC()
	}

	parsed, _ := accumulator.parser(mount.EntityKind, rawContent)

	canonicalName := mount.CanonicalName
	if canonicalName == "" {
		canonicalName = deriveSlugFromPath(documentPath, mount.EntityKind)
	}
	displayName := canonicalName
	if parsed.Frontmatter.Name != "" {
		displayName = parsed.Frontmatter.Name
	}

	identityTarget := documentPath
	if mount.EntityKind == models.EntityKindSkill {
		identityTarget = canonicalName
	}
	if mount.ProjectRoot != "" {
		identityTarget = identityTarget + "\x00" + mount.ProjectRoot
	}
	entityID := fmt.Sprintf("entity:%s:%s", mount.EntityKind, shortHash(identityTarget))

	return models.Entity{
		ID:            entityID,
		Kind:          mount.EntityKind,
		CanonicalName: canonicalName,
		DisplayName:   displayName,
		CanonicalPath: documentPath,
		SourceID:      source.ID,
		SourceLabel:   source.Label,
		ProjectRoot:   mount.ProjectRoot,
		ContentSHA256: contentSHA,
		Description:   parsed.Frontmatter.Description,
		Frontmatter:   parsed.Frontmatter,
		Blocks:        parsed.Blocks,
		BodyTokens:    domain.EstimateTokens(parsed.Body),
		DescTokens:    domain.EstimateTokens(parsed.Frontmatter.Description),
		IsBuiltin:     mount.IsBuiltin,
		UpdatedAt:     updatedAt,
	}
}

func classifySourceForPath(accumulator *scanAccumulator, realPath string, projectRoot string) models.SourceRoot {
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
			RootPath: filepath.Join(accumulator.homeDir, "work", "engineering-standards"),
			Label:    "engineering-standards",
			Enabled:  true,
		}
	case strings.HasPrefix(realPath, filepath.Join(accumulator.homeDir, "dotfiles")):
		return models.SourceRoot{
			ID:       "source:dotfiles",
			Kind:     models.SourceKindGitRepo,
			RootPath: filepath.Join(accumulator.homeDir, "dotfiles"),
			Label:    "dotfiles",
			Enabled:  true,
		}
	case strings.HasPrefix(realPath, filepath.Join(accumulator.homeDir, ".agents", "skills")):
		return models.SourceRoot{
			ID:       "source:shared-global",
			Kind:     models.SourceKindSharedGlobal,
			RootPath: filepath.Join(accumulator.homeDir, ".agents", "skills"),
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

func parseDocumentFallback(kind models.EntityKind, raw string) (DocumentParseOutput, error) {
	parsed, err := domain.ParseDocument(kind, raw)
	if err != nil {
		return DocumentParseOutput{}, fmt.Errorf("parseDocumentFallback: %w", err)
	}
	return DocumentParseOutput{
		Frontmatter: parsed.Frontmatter,
		Body:        parsed.Body,
		Blocks:      parsed.Blocks,
	}, nil
}

func deriveSlugFromPath(path string, kind models.EntityKind) string {
	if kind == models.EntityKindSkill && filepath.Base(path) == "SKILL.md" {
		return filepath.Base(filepath.Dir(path))
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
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
