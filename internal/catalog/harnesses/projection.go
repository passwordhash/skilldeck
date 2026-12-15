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
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

const originFileName = ".skilldeck-origin.json"

type ProjectionOrigin struct {
	CanonicalPath   string                `json:"canonicalPath"`
	SourceMtimeUnix int64                 `json:"sourceMtimeUnix"`
	Mode            models.VisibilityMode `json:"mode"`
	HarnessID       models.HarnessID      `json:"harnessId"`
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
		CanonicalPath:   entity.CanonicalPath,
		SourceMtimeUnix: info.ModTime().Unix(),
		Mode:            models.VisibilityModeManual,
		HarnessID:       models.HarnessPi,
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
	openAIYAML := []byte("policy:\n  allow_implicit_invocation: false\n")
	if err := writeFileAtomic(filepath.Join(agentsDir, "openai.yaml"), openAIYAML, 0o644); err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	info, err := os.Stat(sourceSkillFile)
	if err != nil {
		return "", fmt.Errorf("EnsureCodexManualSkill: %w", err)
	}
	origin := ProjectionOrigin{
		CanonicalPath:   entity.CanonicalPath,
		SourceMtimeUnix: info.ModTime().Unix(),
		Mode:            models.VisibilityModeManual,
		HarnessID:       models.HarnessCodex,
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
		if err := os.Remove(dirPath); err != nil {
			return fmt.Errorf("RemoveProjection: %w", err)
		}
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	originPath := filepath.Join(dirPath, originFileName)
	if _, err := os.Stat(originPath); err != nil {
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
		sourcePath := filepath.Join(sourceDir, name)
		targetPath := filepath.Join(targetDir, name)
		if err := ensureSymlink(sourcePath, targetPath); err != nil {
			return fmt.Errorf("linkSiblingEntries: %w", err)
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
	frontmatter, body, hasFrontmatter := splitFrontmatter(string(content))
	fields := make(map[string]any)
	if hasFrontmatter && strings.TrimSpace(frontmatter) != "" {
		if err := yaml.Unmarshal([]byte(frontmatter), &fields); err != nil {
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
	builder.WriteString(strings.TrimPrefix(body, "\n"))
	return []byte(builder.String()), nil
}

func splitFrontmatter(raw string) (string, string, bool) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", raw, false
	}
	rest := normalized[4:]
	index := strings.Index(rest, "\n---\n")
	if index >= 0 {
		return rest[:index], rest[index+5:], true
	}
	if strings.HasSuffix(rest, "\n---") {
		return rest[:len(rest)-4], "", true
	}
	return "", raw, false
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

func resolveRealPath(targetPath string) (string, bool, bool) {
	info, err := os.Lstat(targetPath)
	if err != nil {
		return targetPath, false, true
	}
	isSymlink := info.Mode()&os.ModeSymlink != 0
	resolved, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return targetPath, isSymlink, true
	}
	return resolved, isSymlink, false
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

func scanJSONLSessions(ctx context.Context, rootDir string, harnessID models.HarnessID, since time.Time) ([]models.SessionActivation, error) {
	if !pathExists(rootDir) {
		return nil, nil
	}
	activations := make([]models.SessionActivation, 0)
	err := filepath.WalkDir(rootDir, func(path string, entry os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if !since.IsZero() && info.ModTime().Before(since) {
			return nil
		}
		found := parseSessionJSONL(path, harnessID, info.ModTime())
		activations = append(activations, found...)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scanJSONLSessions: %w", err)
	}
	return activations, nil
}

func parseSessionJSONL(filePath string, harnessID models.HarnessID, fallbackTime time.Time) []models.SessionActivation {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(raw), "\n")
	results := make([]models.SessionActivation, 0)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(trimmed), &record); err != nil {
			continue
		}
		slug := firstStringField(record, "skill", "entitySlug", "slug", "prompt")
		if slug == "" {
			continue
		}
		kind := models.EntityKindSkill
		if rawKind := firstStringField(record, "entityKind", "kind"); rawKind != "" {
			if parsed, err := models.ParseEntityKind(rawKind); err == nil {
				kind = parsed
			}
		}
		activatedAt := fallbackTime
		if rawTimestamp := firstStringField(record, "timestamp", "activatedAt"); rawTimestamp != "" {
			if parsedTime, err := time.Parse(time.RFC3339, rawTimestamp); err == nil {
				activatedAt = parsedTime
			}
		}
		explicit, _ := record["explicit"].(bool)
		results = append(results, models.SessionActivation{
			EntitySlug:  slug,
			EntityPath:  firstStringField(record, "path", "entityPath"),
			EntityKind:  kind,
			HarnessID:   harnessID,
			ProjectHint: firstStringField(record, "cwd", "projectRoot", "projectHint"),
			SessionFile: filePath,
			ActivatedAt: activatedAt,
			Explicit:    explicit,
		})
	}
	return results
}

func firstStringField(record map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := record[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func resolvePolicySlugs(harnessID models.HarnessID, params ResolveContextParams) ([]string, []string, []string) {
	policyByEntity := make(map[string]models.VisibilityMode)
	for _, rule := range params.Policies {
		if rule.HarnessID != harnessID {
			continue
		}
		switch rule.Scope {
		case models.PolicyScopeGlobal:
			if _, exists := policyByEntity[rule.EntityID]; !exists {
				policyByEntity[rule.EntityID] = rule.DesiredMode
			}
		case models.PolicyScopeProject:
			if rule.ProjectRoot == params.ProjectRoot {
				policyByEntity[rule.EntityID] = rule.DesiredMode
			}
		}
	}
	autoSlugs := make([]string, 0)
	manualSlugs := make([]string, 0)
	offSlugs := make([]string, 0)
	for _, entity := range params.Entities {
		mode, exists := policyByEntity[entity.ID]
		if !exists {
			mode = models.VisibilityModeAuto
		}
		switch mode {
		case models.VisibilityModeAuto:
			autoSlugs = append(autoSlugs, entity.CanonicalName)
		case models.VisibilityModeManual:
			manualSlugs = append(manualSlugs, entity.CanonicalName)
		case models.VisibilityModeOff:
			offSlugs = append(offSlugs, entity.CanonicalName)
		}
	}
	return uniqueSortedStrings(autoSlugs), uniqueSortedStrings(manualSlugs), uniqueSortedStrings(offSlugs)
}

func ancestorInstructionFiles(projectRoot, stopDir, fileName string) []string {
	if projectRoot == "" {
		return nil
	}
	cleanProject := filepath.Clean(projectRoot)
	cleanStop := filepath.Clean(stopDir)
	collected := make([]string, 0)
	current := filepath.Dir(cleanProject)
	for {
		if current == "" || current == "." {
			break
		}
		candidate := filepath.Join(current, fileName)
		if pathExists(candidate) {
			collected = append(collected, candidate)
		}
		if current == cleanStop {
			break
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	for left, right := 0, len(collected)-1; left < right; left, right = left+1, right-1 {
		collected[left], collected[right] = collected[right], collected[left]
	}
	return collected
}
