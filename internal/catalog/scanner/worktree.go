package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

var skippedCustomizationSubdirs = map[string]struct{}{
	"worktrees":         {},
	"sessions":          {},
	"archived_sessions": {},
	"npm":               {},
	"node_modules":      {},
	"cache":             {},
	"sqlite":            {},
	"logs":              {},
	"plugins":           {},
	".git":              {},
	"brain":             {},
}

type RepoResolution struct {
	CheckoutRoot string
	GitCommonDir string
	IsWorktree   bool
}

type WorktreeGroup struct {
	GitCommonDir string
	Name         string
	PrimaryRoot  string
	Worktrees    []string
}

type WorktreeResolver struct {
	mu    sync.RWMutex
	cache map[string]RepoResolution
}

type trackedFileSnapshot struct {
	sha256  string
	content string
}

func NewWorktreeResolver() *WorktreeResolver {
	return &WorktreeResolver{
		cache: make(map[string]RepoResolution),
	}
}

func (r *WorktreeResolver) ResolveRepo(ctx context.Context, dir string) (RepoResolution, error) {
	if err := ctx.Err(); err != nil {
		return RepoResolution{}, fmt.Errorf("ResolveRepo: %w", err)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return RepoResolution{}, fmt.Errorf("ResolveRepo: %w", err)
	}
	absDir = filepath.Clean(absDir)

	r.mu.RLock()
	cached, exists := r.cache[absDir]
	r.mu.RUnlock()
	if exists {
		return cached, nil
	}

	resolution, err := resolveRepoUncached(ctx, absDir)
	if err != nil {
		return RepoResolution{}, fmt.Errorf("ResolveRepo: %w", err)
	}

	r.mu.Lock()
	r.cache[absDir] = resolution
	r.mu.Unlock()
	return resolution, nil
}

func (r *WorktreeResolver) GroupWorktrees(ctx context.Context, candidateDirs []string) ([]WorktreeGroup, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("GroupWorktrees: %w", err)
	}

	byCommon := make(map[string][]RepoResolution)
	seenRoots := make(map[string]struct{})

	for _, dir := range candidateDirs {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("GroupWorktrees: %w", err)
		}
		resolution, err := r.ResolveRepo(ctx, dir)
		if err != nil {
			continue
		}
		if _, exists := seenRoots[resolution.CheckoutRoot]; exists {
			continue
		}
		seenRoots[resolution.CheckoutRoot] = struct{}{}
		byCommon[resolution.GitCommonDir] = append(byCommon[resolution.GitCommonDir], resolution)
	}

	groups := make([]WorktreeGroup, 0, len(byCommon))
	for commonDir, items := range byCommon {
		sort.SliceStable(items, func(i int, j int) bool {
			return rankPrimaryCandidate(items[i], items[j])
		})
		primary := items[0]
		secondary := make([]string, 0, len(items)-1)
		for _, item := range items[1:] {
			secondary = append(secondary, item.CheckoutRoot)
		}
		sort.Strings(secondary)

		name := filepath.Base(primary.CheckoutRoot)
		if filepath.Base(commonDir) == ".git" {
			parentName := filepath.Base(filepath.Dir(commonDir))
			if parentName != "" && parentName != "." && parentName != string(filepath.Separator) {
				name = parentName
			}
		}

		groups = append(groups, WorktreeGroup{
			GitCommonDir: commonDir,
			Name:         name,
			PrimaryRoot:  primary.CheckoutRoot,
			Worktrees:    secondary,
		})
	}

	sort.SliceStable(groups, func(i int, j int) bool {
		if groups[i].Name != groups[j].Name {
			return groups[i].Name < groups[j].Name
		}
		return groups[i].PrimaryRoot < groups[j].PrimaryRoot
	})
	return groups, nil
}

func (r *WorktreeResolver) ComputeWorktreeDeltas(ctx context.Context, group WorktreeGroup) ([]models.WorktreeDelta, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ComputeWorktreeDeltas: %w", err)
	}
	primaryFiles, err := collectTrackedCustomizationFiles(ctx, group.PrimaryRoot)
	if err != nil {
		return nil, fmt.Errorf("ComputeWorktreeDeltas: %w", err)
	}

	deltas := make([]models.WorktreeDelta, 0)
	for _, worktreePath := range group.Worktrees {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("ComputeWorktreeDeltas: %w", err)
		}
		if filepath.Clean(worktreePath) == filepath.Clean(group.PrimaryRoot) {
			continue
		}
		worktreeFiles, walkErr := collectTrackedCustomizationFiles(ctx, worktreePath)
		if walkErr != nil {
			if ctx.Err() != nil {
				return nil, fmt.Errorf("ComputeWorktreeDeltas: %w", walkErr)
			}
			continue
		}
		worktreeName := filepath.Base(worktreePath)
		for relPath, worktreeFile := range worktreeFiles {
			baseFile, exists := primaryFiles[relPath]
			if !exists {
				deltas = append(deltas, models.WorktreeDelta{
					WorktreeName:  worktreeName,
					WorktreePath:  worktreePath,
					RelativePath:  relPath,
					Status:        models.WorktreeDeltaAdded,
					ContentSHA256: worktreeFile.sha256,
					UnifiedDiff:   domain.UnifiedLineDiff("a/"+relPath, "", "b/"+relPath, worktreeFile.content),
				})
				continue
			}
			if baseFile.sha256 == worktreeFile.sha256 {
				continue
			}
			deltas = append(deltas, models.WorktreeDelta{
				WorktreeName:  worktreeName,
				WorktreePath:  worktreePath,
				RelativePath:  relPath,
				Status:        models.WorktreeDeltaModified,
				ContentSHA256: worktreeFile.sha256,
				UnifiedDiff:   domain.UnifiedLineDiff("a/"+relPath, baseFile.content, "b/"+relPath, worktreeFile.content),
			})
		}
	}

	sort.SliceStable(deltas, func(i int, j int) bool {
		if deltas[i].WorktreePath != deltas[j].WorktreePath {
			return deltas[i].WorktreePath < deltas[j].WorktreePath
		}
		return deltas[i].RelativePath < deltas[j].RelativePath
	})
	return deltas, nil
}

func resolveRepoUncached(ctx context.Context, absDir string) (RepoResolution, error) {
	dotGitPath := filepath.Join(absDir, ".git")
	info, err := os.Stat(dotGitPath)
	if err == nil {
		if info.IsDir() {
			return RepoResolution{
				CheckoutRoot: absDir,
				GitCommonDir: canonicalizePath(dotGitPath),
				IsWorktree:   false,
			}, nil
		}
		commonDir, parseErr := resolveGitFileCommonDir(absDir, dotGitPath)
		if parseErr == nil && commonDir != "" {
			return RepoResolution{
				CheckoutRoot: absDir,
				GitCommonDir: canonicalizePath(commonDir),
				IsWorktree:   true,
			}, nil
		}
	}

	commonDir, err := runGitRevParse(ctx, absDir, "--git-common-dir")
	if err != nil {
		return RepoResolution{}, fmt.Errorf("resolveRepoUncached: %w", err)
	}
	topLevel, err := runGitRevParse(ctx, absDir, "--show-toplevel")
	if err != nil {
		topLevel = absDir
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(absDir, commonDir)
	}
	commonDir = canonicalizePath(commonDir)
	topLevel = filepath.Clean(topLevel)

	expectedPrimaryGit := canonicalizePath(filepath.Join(topLevel, ".git"))
	isWorktree := commonDir != expectedPrimaryGit

	return RepoResolution{
		CheckoutRoot: topLevel,
		GitCommonDir: commonDir,
		IsWorktree:   isWorktree,
	}, nil
}

func resolveGitFileCommonDir(absDir string, dotGitPath string) (string, error) {
	raw, err := os.ReadFile(dotGitPath)
	if err != nil {
		return "", fmt.Errorf("resolveGitFileCommonDir: %w", err)
	}
	firstLine, _, _ := strings.Cut(string(raw), "\n")
	line := strings.TrimSpace(firstLine)
	const prefix = "gitdir:"
	if !strings.HasPrefix(line, prefix) {
		return "", fmt.Errorf("resolveGitFileCommonDir: %w", models.ErrInvalidInput)
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(absDir, gitDir)
	}
	gitDir = filepath.Clean(gitDir)

	commonDirFile := filepath.Join(gitDir, "commondir")
	commonRaw, err := os.ReadFile(commonDirFile)
	if err == nil {
		commonFirstLine, _, _ := strings.Cut(string(commonRaw), "\n")
		relCommon := strings.TrimSpace(commonFirstLine)
		if relCommon != "" {
			if !filepath.IsAbs(relCommon) {
				relCommon = filepath.Join(gitDir, relCommon)
			}
			return filepath.Clean(relCommon), nil
		}
	}

	parentDir := filepath.Dir(gitDir)
	if filepath.Base(parentDir) == "worktrees" {
		return filepath.Clean(filepath.Dir(parentDir)), nil
	}
	return gitDir, nil
}

func runGitRevParse(ctx context.Context, dir string, flag string) (string, error) {
	command := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", flag)
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("runGitRevParse: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func rankPrimaryCandidate(left RepoResolution, right RepoResolution) bool {
	leftTech := isTechnicalWorktreePath(left.CheckoutRoot)
	rightTech := isTechnicalWorktreePath(right.CheckoutRoot)
	if leftTech != rightTech {
		return !leftTech
	}
	if left.IsWorktree != right.IsWorktree {
		return !left.IsWorktree
	}
	if len(left.CheckoutRoot) != len(right.CheckoutRoot) {
		return len(left.CheckoutRoot) < len(right.CheckoutRoot)
	}
	return left.CheckoutRoot < right.CheckoutRoot
}

func isTechnicalWorktreePath(path string) bool {
	slashed := filepath.ToSlash(path)
	return strings.Contains(slashed, "/.codex/worktrees/") || strings.Contains(slashed, "/.t3/worktrees/")
}

func collectTrackedCustomizationFiles(ctx context.Context, root string) (map[string]trackedFileSnapshot, error) {
	result := make(map[string]trackedFileSnapshot)
	if root == "" {
		return result, nil
	}

	rootFiles := []string{"AGENTS.md", "GEMINI.md", "CLAUDE.md"}
	for _, name := range rootFiles {
		fullPath := filepath.Join(root, name)
		snapshot, err := readTrackedFile(fullPath)
		if err == nil {
			result[name] = snapshot
		}
	}

	trackedDirs := []string{".agents", ".pi", ".codex"}
	for _, dirName := range trackedDirs {
		baseDir := filepath.Join(root, dirName)
		info, err := os.Stat(baseDir)
		if err != nil || !info.IsDir() {
			continue
		}
		walkErr := filepath.WalkDir(baseDir, func(path string, entry fs.DirEntry, walkItemErr error) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if walkItemErr != nil {
				return nil
			}
			if entry.IsDir() {
				if path != baseDir {
					if _, shouldSkip := skippedCustomizationSubdirs[entry.Name()]; shouldSkip {
						return filepath.SkipDir
					}
				}
				return nil
			}
			relPath, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			slashedRel := filepath.ToSlash(relPath)
			if !isTrackedCustomizationPath(slashedRel) {
				return nil
			}
			snapshot, readErr := readTrackedFile(path)
			if readErr != nil {
				return nil
			}
			result[slashedRel] = snapshot
			return nil
		})
		if walkErr != nil {
			return nil, fmt.Errorf("collectTrackedCustomizationFiles: %w", walkErr)
		}
	}
	return result, nil
}

func isTrackedCustomizationPath(slashedRel string) bool {
	switch slashedRel {
	case "AGENTS.md", "GEMINI.md", "CLAUDE.md", ".pi/APPEND_SYSTEM.md":
		return true
	}
	trackedPrefixes := []string{
		".agents/skills/",
		".agents/commands/",
		".agents/rules/",
		".agents/workflows/",
		".pi/skills/",
		".pi/prompts/",
		".pi/agents/",
		".codex/skills/",
		".codex/agents/",
	}
	for _, prefix := range trackedPrefixes {
		if strings.HasPrefix(slashedRel, prefix) {
			return true
		}
	}
	return false
}

func readTrackedFile(path string) (trackedFileSnapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return trackedFileSnapshot{}, fmt.Errorf("readTrackedFile: %w", err)
	}
	sum := sha256.Sum256(data)
	return trackedFileSnapshot{
		sha256:  hex.EncodeToString(sum[:]),
		content: string(data),
	}, nil
}

func canonicalizePath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}
