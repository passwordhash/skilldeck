package harnesses

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

const originFileName = ".skilldeck-origin.json"

type ProjectionOrigin struct {
	CanonicalPath      string                `json:"canonicalPath"`
	SourceModifiedUnix int64                 `json:"sourceModifiedUnix"`
	Mode               models.VisibilityMode `json:"mode"`
	HarnessID          models.HarnessID      `json:"harnessId"`
}

type frontmatterSplit struct {
	Frontmatter    string
	Body           string
	HasFrontmatter bool
}

type resolvedPathInfo struct {
	RealPath  string
	IsSymlink bool
	IsBroken  bool
}

type ProjectionManager struct {
	projectionRoot string
}

func NewProjectionManager(projectionRoot string) *ProjectionManager {
	return &ProjectionManager{projectionRoot: projectionRoot}
}

func (p *ProjectionManager) EnsurePiManualSkill(ctx context.Context, entity models.Entity) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	sourceSkillFile, sourceDir, err := resolveSkillSource(entity.CanonicalPath)
	if err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	targetDir := filepath.Join(p.projectionRoot, "pi", "skills", entity.CanonicalName)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	if err := linkSiblingEntries(sourceDir, targetDir, false); err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	sourceBytes, err := os.ReadFile(sourceSkillFile)
	if err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	patched, err := patchFrontmatterBool(sourceBytes, "disable-model-invocation", true)
	if err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(targetDir, "SKILL.md"), patched, 0o644); err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	info, err := os.Stat(sourceSkillFile)
	if err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	origin := ProjectionOrigin{
		CanonicalPath:      entity.CanonicalPath,
		SourceModifiedUnix: info.ModTime().Unix(),
		Mode:               models.VisibilityModeManual,
		HarnessID:          models.HarnessPi,
	}
	if err := writeOriginFile(targetDir, origin); err != nil {
		return "", fmt.Errorf("EnsurePiManualSkill: %w", err)
	}
	return targetDir, nil
}

func (p *ProjectionManager) EnsureCodexManualSkill(ctx context.Context, targetSkillsDir string, entity models.Entity) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	sourceSkillFile, sourceDir, err := resolveSkillSource(entity.CanonicalPath)
	if err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	targetDir := filepath.Join(targetSkillsDir, entity.CanonicalName)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	if err := linkSiblingEntries(sourceDir, targetDir, true); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	agentsDir := filepath.Join(targetDir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	sourceAgentsDir := filepath.Join(sourceDir, "agents")
	if err := linkAgentsSubdirEntries(sourceAgentsDir, agentsDir); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	openAIYAML, err := mergeCodexOpenAIYAML(filepath.Join(sourceAgentsDir, "openai.yaml"))
	if err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(agentsDir, "openai.yaml"), openAIYAML, 0o644); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	info, err := os.Stat(sourceSkillFile)
	if err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	origin := ProjectionOrigin{
		CanonicalPath:      entity.CanonicalPath,
		SourceModifiedUnix: info.ModTime().Unix(),
		Mode:               models.VisibilityModeManual,
		HarnessID:          models.HarnessCodex,
	}
	if err := writeOriginFile(targetDir, origin); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	return targetDir, nil
}

func (p *ProjectionManager) RemoveProjection(ctx context.Context, dirPath string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("RemoveProjection: %w", err)
	}
	info, err := os.Lstat(dirPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("RemoveProjection: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		linkTarget, readErr := os.Readlink(dirPath)
		if readErr != nil {
			return fmt.Errorf("RemoveProjection: %w", readErr)
		}
		if !p.isManagedSymlinkTarget(dirPath, linkTarget) {
			return nil
		}
		if err := os.Remove(dirPath); err != nil {
			return fmt.Errorf("RemoveProjection: %w", err)
		}
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	originPath := filepath.Join(dirPath, originFileName)
	if _, err := os.Lstat(originPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("RemoveProjection: %w", err)
	}
	if err := os.RemoveAll(dirPath); err != nil {
		return fmt.Errorf("RemoveProjection: %w", err)
	}
	return nil
}

func (p *ProjectionManager) isManagedSymlinkTarget(dirPath, linkTarget string) bool {
	resolvedTarget := linkTarget
	if !filepath.IsAbs(resolvedTarget) {
		resolvedTarget = filepath.Join(filepath.Dir(dirPath), linkTarget)
	}
	resolvedTarget = filepath.Clean(resolvedTarget)
	if p.projectionRoot != "" && isUnderRoot(resolvedTarget, p.projectionRoot) {
		return true
	}
	if _, err := os.Lstat(filepath.Join(resolvedTarget, originFileName)); err == nil {
		return true
	}
	return false
}

func mergeCodexOpenAIYAML(sourcePath string) ([]byte, error) {
	document := make(map[string]any)
	raw, err := os.ReadFile(sourcePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("mergeCodexOpenAIYAML: %w", err)
	}
	if err == nil && strings.TrimSpace(string(raw)) != "" {
		if unmarshalErr := yaml.Unmarshal(raw, &document); unmarshalErr != nil {
			return nil, fmt.Errorf("mergeCodexOpenAIYAML: %w", unmarshalErr)
		}
		if document == nil {
			document = make(map[string]any)
		}
	}
	policyMap, ok := document["policy"].(map[string]any)
	if !ok {
		policyMap = make(map[string]any)
	}
	policyMap["allow_implicit_invocation"] = false
	document["policy"] = policyMap
	encoded, err := yaml.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("mergeCodexOpenAIYAML: %w", err)
	}
	return encoded, nil
}

func linkAgentsSubdirEntries(sourceAgentsDir, targetAgentsDir string) error {
	sourceEntries, err := os.ReadDir(sourceAgentsDir)
	expected := make(map[string]bool)
	if err == nil {
		for _, entry := range sourceEntries {
			name := entry.Name()
			if name == "openai.yaml" {
				continue
			}
			expected[name] = true
			if linkErr := ensureSymlink(filepath.Join(sourceAgentsDir, name), filepath.Join(targetAgentsDir, name)); linkErr != nil {
				return fmt.Errorf("linkAgentsSubdirEntries: %w", linkErr)
			}
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("linkAgentsSubdirEntries: %w", err)
	}
	if cleanErr := cleanOrphanedSymlinks(targetAgentsDir, expected, map[string]bool{"openai.yaml": true}); cleanErr != nil {
		return fmt.Errorf("linkAgentsSubdirEntries: %w", cleanErr)
	}
	return nil
}

func resolveSkillSource(canonicalPath string) (string, string, error) {
	info, err := os.Stat(canonicalPath)
	if err != nil {
		return "", "", fmt.Errorf("resolveSkillSource: %w", err)
	}
	if info.IsDir() {
		return filepath.Join(canonicalPath, "SKILL.md"), canonicalPath, nil
	}
	return canonicalPath, filepath.Dir(canonicalPath), nil
}

func linkSiblingEntries(sourceDir, targetDir string, includeSkillMD bool) error {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return fmt.Errorf("linkSiblingEntries: %w", err)
	}
	expected := make(map[string]bool, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if name == originFileName {
			continue
		}
		if !includeSkillMD && name == "SKILL.md" {
			continue
		}
		if includeSkillMD && name == "agents" {
			continue
		}
		expected[name] = true
		sourcePath := filepath.Join(sourceDir, name)
		targetPath := filepath.Join(targetDir, name)
		if err := ensureSymlink(sourcePath, targetPath); err != nil {
			return fmt.Errorf("linkSiblingEntries: %w", err)
		}
	}
	reserved := map[string]bool{originFileName: true}
	if !includeSkillMD {
		reserved["SKILL.md"] = true
	}
	if includeSkillMD {
		reserved["agents"] = true
	}
	if err := cleanOrphanedSymlinks(targetDir, expected, reserved); err != nil {
		return fmt.Errorf("linkSiblingEntries: %w", err)
	}
	return nil
}

func cleanOrphanedSymlinks(targetDir string, expected, reserved map[string]bool) error {
	existingEntries, err := os.ReadDir(targetDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cleanOrphanedSymlinks: %w", err)
	}
	for _, entry := range existingEntries {
		name := entry.Name()
		if expected[name] || reserved[name] {
			continue
		}
		entryPath := filepath.Join(targetDir, name)
		info, statErr := os.Lstat(entryPath)
		if statErr != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if removeErr := os.Remove(entryPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				return fmt.Errorf("cleanOrphanedSymlinks: %w", removeErr)
			}
		}
	}
	return nil
}

func ensureSymlink(sourcePath, targetPath string) error {
	info, err := os.Lstat(targetPath)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			existingTarget, readErr := os.Readlink(targetPath)
			if readErr == nil && existingTarget == sourcePath {
				return nil
			}
			if removeErr := os.Remove(targetPath); removeErr != nil {
				return fmt.Errorf("ensureSymlink: %w", removeErr)
			}
		} else {
			return nil
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ensureSymlink: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("ensureSymlink: %w", err)
	}
	if err := os.Symlink(sourcePath, targetPath); err != nil {
		return fmt.Errorf("ensureSymlink: %w", err)
	}
	return nil
}

func writeOriginFile(targetDir string, origin ProjectionOrigin) error {
	payload, err := json.MarshalIndent(origin, "", "  ")
	if err != nil {
		return fmt.Errorf("writeOriginFile: %w", err)
	}
	payload = append(payload, '\n')
	if err := writeFileAtomic(filepath.Join(targetDir, originFileName), payload, 0o644); err != nil {
		return fmt.Errorf("writeOriginFile: %w", err)
	}
	return nil
}

func patchFrontmatterBool(content []byte, key string, value bool) ([]byte, error) {
	split := splitFrontmatter(string(content))
	fields := make(map[string]any)
	if split.HasFrontmatter && strings.TrimSpace(split.Frontmatter) != "" {
		if err := yaml.Unmarshal([]byte(split.Frontmatter), &fields); err != nil {
			return nil, fmt.Errorf("patchFrontmatterBool: %w", err)
		}
	}
	fields[key] = value
	encoded, err := yaml.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("patchFrontmatterBool: %w", err)
	}
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.Write(encoded)
	builder.WriteString("---\n")
	builder.WriteString(strings.TrimPrefix(split.Body, "\n"))
	return []byte(builder.String()), nil
}

func splitFrontmatter(raw string) frontmatterSplit {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return frontmatterSplit{Body: raw}
	}
	rest := normalized[4:]
	index := strings.Index(rest, "\n---\n")
	if index >= 0 {
		return frontmatterSplit{
			Frontmatter:    rest[:index],
			Body:           rest[index+5:],
			HasFrontmatter: true,
		}
	}
	if strings.HasSuffix(rest, "\n---") {
		return frontmatterSplit{
			Frontmatter:    rest[:len(rest)-4],
			HasFrontmatter: true,
		}
	}
	return frontmatterSplit{Body: raw}
}

func writeFileAtomic(targetPath string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	tempFile, err := os.CreateTemp(dir, ".skilldeck-tmp-*")
	if err != nil {
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	tempPath := tempFile.Name()
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	if err := tempFile.Chmod(perm); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	if err := os.Rename(tempPath, targetPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("writeFileAtomic: %w", err)
	}
	return nil
}

func fileSHA256(filePath string) string {
	file, err := os.Open(filePath)
	if err != nil {
		return ""
	}
	defer func() {
		_ = file.Close()
	}()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return ""
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func resolveRealPath(targetPath string) resolvedPathInfo {
	info, err := os.Lstat(targetPath)
	if err != nil {
		return resolvedPathInfo{RealPath: targetPath, IsBroken: true}
	}
	isSymlink := info.Mode()&os.ModeSymlink != 0
	resolved, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return resolvedPathInfo{RealPath: targetPath, IsSymlink: isSymlink, IsBroken: true}
	}
	return resolvedPathInfo{RealPath: resolved, IsSymlink: isSymlink}
}

func pathExists(targetPath string) bool {
	_, err := os.Stat(targetPath)
	return err == nil
}

func uniqueSortedStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	sort.Strings(result)
	return result
}
