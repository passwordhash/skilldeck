package harnesses

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func scanJSONLSessions(ctx context.Context, rootDir string, harnessID models.HarnessID, since time.Time) ([]models.SessionActivation, error) {
	if !pathExists(rootDir) {
		return nil, nil
	}
	activations := make([]models.SessionActivation, 0)
	err := filepath.WalkDir(rootDir, func(path string, entry os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("scanJSONLSessions: %w", err)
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
		activation, ok := parseSessionRecord(record, filePath, harnessID, fallbackTime)
		if !ok {
			continue
		}
		results = append(results, activation)
	}
	return results
}

func parseSessionRecord(record map[string]any, filePath string, harnessID models.HarnessID, fallbackTime time.Time) (models.SessionActivation, bool) {
	isCustomPrompt := firstStringField(record, "type") == "custom" && firstStringField(record, "customType") == "skilldeck:prompt"
	dataMap, _ := record["data"].(map[string]any)
	slug := firstStringField(record, "skill", "entitySlug", "slug", "prompt")
	if slug == "" && isCustomPrompt && dataMap != nil {
		slug = firstStringField(dataMap, "slug", "name", "prompt", "skill", "entitySlug")
		if slug == "" {
			slug = parseSlashCommandSlug(firstStringField(dataMap, "raw"))
		}
	}
	if slug == "" {
		return models.SessionActivation{}, false
	}
	kind := models.EntityKindSkill
	if isCustomPrompt {
		kind = models.EntityKindPrompt
	}
	rawKind := firstStringField(record, "entityKind", "kind")
	if rawKind == "" && dataMap != nil {
		rawKind = firstStringField(dataMap, "entityKind", "kind")
	}
	if rawKind != "" {
		if parsed, err := models.ParseEntityKind(rawKind); err == nil {
			kind = parsed
		}
	}
	activatedAt := fallbackTime
	rawTimestamp := firstStringField(record, "timestamp", "activatedAt")
	if rawTimestamp == "" && dataMap != nil {
		rawTimestamp = firstStringField(dataMap, "timestamp", "activatedAt")
	}
	if rawTimestamp != "" {
		if parsedTime, err := time.Parse(time.RFC3339, rawTimestamp); err == nil {
			activatedAt = parsedTime
		}
	}
	explicit, hasExplicit := record["explicit"].(bool)
	if !hasExplicit && dataMap != nil {
		explicit, hasExplicit = dataMap["explicit"].(bool)
	}
	if !hasExplicit && isCustomPrompt {
		explicit = true
	}
	entityPath := firstStringField(record, "path", "entityPath")
	if entityPath == "" && dataMap != nil {
		entityPath = firstStringField(dataMap, "path", "entityPath")
	}
	projectHint := firstStringField(record, "cwd", "projectRoot", "projectHint")
	if projectHint == "" && dataMap != nil {
		projectHint = firstStringField(dataMap, "cwd", "projectRoot", "projectHint")
	}
	return models.SessionActivation{
		EntitySlug:  slug,
		EntityPath:  entityPath,
		EntityKind:  kind,
		HarnessID:   harnessID,
		ProjectHint: projectHint,
		SessionFile: filePath,
		ActivatedAt: activatedAt,
		Explicit:    explicit,
	}, true
}

func parseSlashCommandSlug(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "/") {
		return ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return ""
	}
	token := strings.TrimPrefix(fields[0], "/")
	token = strings.TrimPrefix(token, "skill:")
	return strings.TrimSpace(token)
}

func firstStringField(record map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := record[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
