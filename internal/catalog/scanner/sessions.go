package scanner

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

const (
	scannerInitialBufferBytes = 64 * 1024
	scannerMaxBufferBytes     = 4 * 1024 * 1024
)

var (
	piSkillOpenTagPattern   = regexp.MustCompile(`<skill\s+([^>]+)>`)
	piAttrNamePattern       = regexp.MustCompile(`\bname="([^"]+)"`)
	piAttrLocationPattern   = regexp.MustCompile(`\blocation="([^"]*)"`)
	codexSkillBlockPattern  = regexp.MustCompile(`(?s)<skill>\s*<name>([^<]+)</name>(?:\s*<path>([^<]+)</path>)?`)
	antigravitySkillPattern = regexp.MustCompile(`<SKILL>The user has explicitly invoked the \(([^)]+)\) skill\.`)
	skillPathInTextPattern  = regexp.MustCompile(`([A-Za-z0-9_./~:-]+/SKILL\.md)`)
)

type ParsedSession struct {
	ProjectHint string
	Activations []models.SessionActivation
}

type ParseAntigravityParams struct {
	Reader        io.Reader
	FullReader    io.Reader
	FilePath      string
	WorkspaceHint string
}

type IndexSessionsResult struct {
	Records []models.SessionFileRecord
	Stats   map[string]models.SessionUsageStat
}

type SessionIndexer struct {
	registry *harnesses.Registry
	homeDir  string
}

type discoveredSessionFile struct {
	filePath  string
	harnessID models.HarnessID
}

func NewSessionIndexer(registry *harnesses.Registry, homeDir string) *SessionIndexer {
	return &SessionIndexer{
		registry: registry,
		homeDir:  homeDir,
	}
}

func (s *SessionIndexer) IndexSessions(
	ctx context.Context,
	cached map[string]models.SessionFileRecord,
	since time.Time,
) (IndexSessionsResult, error) {
	if err := ctx.Err(); err != nil {
		return IndexSessionsResult{}, fmt.Errorf("IndexSessions: %w", err)
	}

	homeDir := s.homeDir
	if homeDir == "" {
		resolved, err := os.UserHomeDir()
		if err != nil {
			return IndexSessionsResult{}, fmt.Errorf("IndexSessions: %w", err)
		}
		homeDir = resolved
	}

	discovered := discoverSessionFiles(homeDir)
	records := make([]models.SessionFileRecord, 0, len(discovered))

	for _, item := range discovered {
		if err := ctx.Err(); err != nil {
			return IndexSessionsResult{}, fmt.Errorf("IndexSessions: %w", err)
		}
		statInfo, statErr := os.Stat(item.filePath)
		if statErr != nil || statInfo.IsDir() {
			continue
		}
		mtimeUnix := statInfo.ModTime().Unix()
		sizeBytes := statInfo.Size()

		if cached != nil {
			if prev, exists := cached[item.filePath]; exists && prev.MtimeUnix == mtimeUnix && prev.SizeBytes == sizeBytes {
				records = append(records, prev)
				continue
			}
		}

		parsed, parseErr := parseSessionFileByHarness(ctx, item.harnessID, item.filePath)
		if parseErr != nil {
			if ctx.Err() != nil {
				return IndexSessionsResult{}, fmt.Errorf("IndexSessions: %w", parseErr)
			}
			continue
		}
		records = append(records, models.SessionFileRecord{
			FilePath:    item.filePath,
			HarnessID:   item.harnessID,
			MtimeUnix:   mtimeUnix,
			SizeBytes:   sizeBytes,
			ProjectHint: parsed.ProjectHint,
			Activations: parsed.Activations,
		})
	}

	extraActivations := make([]models.SessionActivation, 0)
	if s.registry != nil {
		for _, adapter := range s.registry.List() {
			id := adapter.Descriptor().ID
			if id == models.HarnessPi || id == models.HarnessCodex || id == models.HarnessAntigravity {
				continue
			}
			items, err := adapter.ScanSessionActivations(ctx, since)
			if err != nil {
				continue
			}
			extraActivations = append(extraActivations, items...)
		}
	}

	stats := aggregateUsageStats(records, extraActivations, since)

	sort.SliceStable(records, func(i int, j int) bool {
		return records[i].FilePath < records[j].FilePath
	})
	return IndexSessionsResult{
		Records: records,
		Stats:   stats,
	}, nil
}

func ParsePiSessionJSONL(ctx context.Context, reader io.Reader, filePath string) (ParsedSession, error) {
	if err := ctx.Err(); err != nil {
		return ParsedSession{}, fmt.Errorf("ParsePiSessionJSONL: %w", err)
	}
	lineScanner := newLargeLineScanner(reader)
	projectHint := ""
	activations := make([]models.SessionActivation, 0)

	for lineScanner.Scan() {
		if err := ctx.Err(); err != nil {
			return ParsedSession{}, fmt.Errorf("ParsePiSessionJSONL: %w", err)
		}
		line := strings.TrimSpace(lineScanner.Text())
		if line == "" {
			continue
		}
		record := make(map[string]any)
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		timestamp := extractTimestamp(record)
		recordType := stringFromMap(record, "type")

		switch recordType {
		case "session":
			if cwd := stringFromMap(record, "cwd"); cwd != "" {
				projectHint = cwd
			}
		case "custom":
			if stringFromMap(record, "customType") == "skilldeck:prompt" {
				slug := extractPiCustomPromptSlug(record)
				if slug != "" {
					activations = append(activations, models.SessionActivation{
						EntitySlug:  slug,
						EntityKind:  models.EntityKindPrompt,
						HarnessID:   models.HarnessPi,
						ProjectHint: projectHint,
						SessionFile: filePath,
						ActivatedAt: timestamp,
						Explicit:    true,
					})
				}
			}
		default:
			messageMap := extractMessageMap(record)
			if messageMap == nil {
				continue
			}
			role := stringFromMap(messageMap, "role")
			switch role {
			case "user":
				text := extractTextContent(messageMap["content"])
				found := extractPiSkillTagActivations(text, filePath, projectHint, timestamp)
				activations = append(activations, found...)
			case "assistant":
				found := parsePiAssistantToolCalls(messageMap["content"], filePath, projectHint, timestamp)
				activations = append(activations, found...)
			}
		}
	}
	if err := lineScanner.Err(); err != nil {
		return ParsedSession{
			ProjectHint: projectHint,
			Activations: activations,
		}, fmt.Errorf("ParsePiSessionJSONL: %w", err)
	}
	return ParsedSession{
		ProjectHint: projectHint,
		Activations: activations,
	}, nil
}

func ParseCodexSessionJSONL(ctx context.Context, reader io.Reader, filePath string) (ParsedSession, error) {
	if err := ctx.Err(); err != nil {
		return ParsedSession{}, fmt.Errorf("ParseCodexSessionJSONL: %w", err)
	}
	lineScanner := newLargeLineScanner(reader)
	projectHint := ""
	activations := make([]models.SessionActivation, 0)

	for lineScanner.Scan() {
		if err := ctx.Err(); err != nil {
			return ParsedSession{}, fmt.Errorf("ParseCodexSessionJSONL: %w", err)
		}
		line := strings.TrimSpace(lineScanner.Text())
		if line == "" {
			continue
		}
		record := make(map[string]any)
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		timestamp := extractTimestamp(record)
		recordType := stringFromMap(record, "type")
		payload := mapFromAny(record["payload"])

		switch recordType {
		case "session_meta":
			if cwd := stringFromMap(payload, "cwd"); cwd != "" {
				projectHint = cwd
			}
		case "response_item":
			found := parseCodexResponseItem(payload, filePath, projectHint, timestamp)
			activations = append(activations, found...)
		}
	}
	if err := lineScanner.Err(); err != nil {
		return ParsedSession{
			ProjectHint: projectHint,
			Activations: activations,
		}, fmt.Errorf("ParseCodexSessionJSONL: %w", err)
	}
	return ParsedSession{
		ProjectHint: projectHint,
		Activations: activations,
	}, nil
}

func ParseAntigravityTranscriptJSONL(ctx context.Context, params ParseAntigravityParams) (ParsedSession, error) {
	if err := ctx.Err(); err != nil {
		return ParsedSession{}, fmt.Errorf("ParseAntigravityTranscriptJSONL: %w", err)
	}
	lineScanner := newLargeLineScanner(params.Reader)
	var fullScanner *bufio.Scanner
	if params.FullReader != nil {
		fullScanner = newLargeLineScanner(params.FullReader)
	}

	activations := make([]models.SessionActivation, 0)
	for lineScanner.Scan() {
		if err := ctx.Err(); err != nil {
			return ParsedSession{}, fmt.Errorf("ParseAntigravityTranscriptJSONL: %w", err)
		}
		line := strings.TrimSpace(lineScanner.Text())
		if line == "" {
			continue
		}
		fullLine := scanNextNonEmptyLine(fullScanner)

		record := make(map[string]any)
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		timestamp := extractTimestamp(record)
		recordType := stringFromMap(record, "type")

		switch recordType {
		case "USER_INPUT":
			text := extractTextContent(record["content"])
			if hasTruncatedField(record, "content") && fullLine != "" {
				fullRecord := parseAlignedFullRecord(record, fullLine)
				if fullRecord != nil {
					text = extractTextContent(fullRecord["content"])
				}
			}
			for _, match := range antigravitySkillPattern.FindAllStringSubmatch(text, -1) {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  strings.TrimSpace(match[1]),
					EntityKind:  models.EntityKindSkill,
					HarnessID:   models.HarnessAntigravity,
					ProjectHint: params.WorkspaceHint,
					SessionFile: params.FilePath,
					ActivatedAt: timestamp,
					Explicit:    true,
				})
			}
		case "PLANNER_RESPONSE":
			toolCallsRaw := record["tool_calls"]
			if hasTruncatedField(record, "tool_calls") && fullLine != "" {
				fullRecord := parseAlignedFullRecord(record, fullLine)
				if fullRecord != nil {
					toolCallsRaw = fullRecord["tool_calls"]
				}
			}
			found := parseAntigravityToolCalls(toolCallsRaw, params.FilePath, params.WorkspaceHint, timestamp)
			activations = append(activations, found...)
		}
	}
	if err := lineScanner.Err(); err != nil {
		return ParsedSession{
			ProjectHint: params.WorkspaceHint,
			Activations: activations,
		}, fmt.Errorf("ParseAntigravityTranscriptJSONL: %w", err)
	}
	return ParsedSession{
		ProjectHint: params.WorkspaceHint,
		Activations: activations,
	}, nil
}

func extractPiSkillTagActivations(text string, filePath string, projectHint string, timestamp time.Time) []models.SessionActivation {
	matches := piSkillOpenTagPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	activations := make([]models.SessionActivation, 0, len(matches))
	for _, match := range matches {
		attrs := match[1]
		nameMatch := piAttrNamePattern.FindStringSubmatch(attrs)
		if len(nameMatch) < 2 {
			continue
		}
		slug := strings.TrimSpace(nameMatch[1])
		if slug == "" {
			continue
		}
		location := ""
		if locationMatch := piAttrLocationPattern.FindStringSubmatch(attrs); len(locationMatch) >= 2 {
			location = strings.TrimSpace(locationMatch[1])
		}
		activations = append(activations, models.SessionActivation{
			EntitySlug:  slug,
			EntityPath:  location,
			EntityKind:  models.EntityKindSkill,
			HarnessID:   models.HarnessPi,
			ProjectHint: projectHint,
			SessionFile: filePath,
			ActivatedAt: timestamp,
			Explicit:    true,
		})
	}
	return activations
}

func extractPiCustomPromptSlug(record map[string]any) string {
	if dataMap, ok := record["data"].(map[string]any); ok {
		if slug := stringFromMap(dataMap, "slug"); slug != "" {
			return slug
		}
		if name := stringFromMap(dataMap, "name"); name != "" {
			return name
		}
		if prompt := stringFromMap(dataMap, "prompt"); prompt != "" {
			return prompt
		}
		if raw := stringFromMap(dataMap, "raw"); raw != "" {
			trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "/")
			fields := strings.Fields(trimmed)
			if len(fields) > 0 {
				return fields[0]
			}
		}
	}
	return stringFromMap(record, "name")
}

func parsePiAssistantToolCalls(content any, filePath string, projectHint string, timestamp time.Time) []models.SessionActivation {
	items, ok := content.([]any)
	if !ok {
		return nil
	}
	activations := make([]models.SessionActivation, 0)
	for _, rawItem := range items {
		item, isMap := rawItem.(map[string]any)
		if !isMap || stringFromMap(item, "type") != "toolCall" {
			continue
		}
		toolName := stringFromMap(item, "name")
		argsMap := mapFromAny(item["arguments"])
		switch toolName {
		case "read":
			readPath := stringFromMap(argsMap, "path")
			if strings.HasSuffix(readPath, "/SKILL.md") {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  slugFromSkillMDPath(readPath),
					EntityPath:  readPath,
					EntityKind:  models.EntityKindSkill,
					HarnessID:   models.HarnessPi,
					ProjectHint: projectHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		case "bash":
			commandText := stringFromMap(argsMap, "command")
			for _, skillPath := range extractSkillPathsFromText(commandText) {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  slugFromSkillMDPath(skillPath),
					EntityPath:  skillPath,
					EntityKind:  models.EntityKindSkill,
					HarnessID:   models.HarnessPi,
					ProjectHint: projectHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		case "subagent":
			agentName := stringFromMap(argsMap, "agent")
			if agentName != "" {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  agentName,
					EntityKind:  models.EntityKindAgent,
					HarnessID:   models.HarnessPi,
					ProjectHint: projectHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		}
	}
	return activations
}

func parseCodexResponseItem(payload map[string]any, filePath string, projectHint string, timestamp time.Time) []models.SessionActivation {
	if payload == nil {
		return nil
	}
	activations := make([]models.SessionActivation, 0)
	role := stringFromMap(payload, "role")
	payloadType := stringFromMap(payload, "type")

	switch {
	case role == "developer":
		return nil
	case role == "user":
		text := extractTextContent(payload["content"])
		if strings.Contains(text, "# AGENTS.md instructions") && !strings.Contains(text, "<skill>") {
			return nil
		}
		for _, match := range codexSkillBlockPattern.FindAllStringSubmatch(text, -1) {
			activations = append(activations, models.SessionActivation{
				EntitySlug:  strings.TrimSpace(match[1]),
				EntityPath:  strings.TrimSpace(match[2]),
				EntityKind:  models.EntityKindSkill,
				HarnessID:   models.HarnessCodex,
				ProjectHint: projectHint,
				SessionFile: filePath,
				ActivatedAt: timestamp,
				Explicit:    true,
			})
		}
	case payloadType == "custom_tool_call":
		inputText := stringFromMap(payload, "input")
		for _, skillPath := range extractSkillPathsFromText(inputText) {
			activations = append(activations, models.SessionActivation{
				EntitySlug:  slugFromSkillMDPath(skillPath),
				EntityPath:  skillPath,
				EntityKind:  models.EntityKindSkill,
				HarnessID:   models.HarnessCodex,
				ProjectHint: projectHint,
				SessionFile: filePath,
				ActivatedAt: timestamp,
				Explicit:    false,
			})
		}
	case payloadType == "function_call":
		name := stringFromMap(payload, "name")
		rawArgs := stringFromMap(payload, "arguments")
		if name == "spawn_agent" {
			argsMap := parseJSONObjectString(rawArgs)
			agentType := stringFromMap(argsMap, "agent_type")
			if agentType != "" {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  agentType,
					EntityKind:  models.EntityKindAgent,
					HarnessID:   models.HarnessCodex,
					ProjectHint: projectHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		}
		for _, skillPath := range extractSkillPathsFromText(rawArgs) {
			activations = append(activations, models.SessionActivation{
				EntitySlug:  slugFromSkillMDPath(skillPath),
				EntityPath:  skillPath,
				EntityKind:  models.EntityKindSkill,
				HarnessID:   models.HarnessCodex,
				ProjectHint: projectHint,
				SessionFile: filePath,
				ActivatedAt: timestamp,
				Explicit:    false,
			})
		}
	}
	return activations
}

func scanNextNonEmptyLine(lineScanner *bufio.Scanner) string {
	if lineScanner == nil {
		return ""
	}
	for lineScanner.Scan() {
		trimmed := strings.TrimSpace(lineScanner.Text())
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseAlignedFullRecord(compactRecord map[string]any, fullLine string) map[string]any {
	fullRecord := make(map[string]any)
	if err := json.Unmarshal([]byte(fullLine), &fullRecord); err != nil {
		return nil
	}
	compactStep, hasCompactStep := compactRecord["step_index"]
	fullStep, hasFullStep := fullRecord["step_index"]
	if hasCompactStep && hasFullStep && compactStep != fullStep {
		return nil
	}
	return fullRecord
}

func parseAntigravityToolCalls(rawCalls any, filePath string, workspaceHint string, timestamp time.Time) []models.SessionActivation {
	calls, ok := rawCalls.([]any)
	if !ok {
		return nil
	}
	activations := make([]models.SessionActivation, 0)
	for _, rawCall := range calls {
		callMap, isMap := rawCall.(map[string]any)
		if !isMap {
			continue
		}
		toolName := stringFromMap(callMap, "name")
		argsMap := mapFromAny(callMap["args"])
		switch toolName {
		case "read_file", "view_file":
			rawPath := unquoteJSONArg(stringFromMap(argsMap, "Path"))
			if rawPath == "" {
				rawPath = unquoteJSONArg(stringFromMap(argsMap, "AbsolutePath"))
			}
			if strings.HasSuffix(rawPath, "/SKILL.md") {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  slugFromSkillMDPath(rawPath),
					EntityPath:  rawPath,
					EntityKind:  models.EntityKindSkill,
					HarnessID:   models.HarnessAntigravity,
					ProjectHint: workspaceHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		case "run_command":
			commandText := unquoteJSONArg(stringFromMap(argsMap, "CommandLine"))
			for _, skillPath := range extractSkillPathsFromText(commandText) {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  slugFromSkillMDPath(skillPath),
					EntityPath:  skillPath,
					EntityKind:  models.EntityKindSkill,
					HarnessID:   models.HarnessAntigravity,
					ProjectHint: workspaceHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		case "invoke_subagent":
			typeName := unquoteJSONArg(stringFromMap(argsMap, "TypeName"))
			if typeName != "" {
				activations = append(activations, models.SessionActivation{
					EntitySlug:  typeName,
					EntityKind:  models.EntityKindAgent,
					HarnessID:   models.HarnessAntigravity,
					ProjectHint: workspaceHint,
					SessionFile: filePath,
					ActivatedAt: timestamp,
					Explicit:    false,
				})
			}
		}
	}
	return activations
}

func discoverSessionFiles(homeDir string) []discoveredSessionFile {
	files := make([]discoveredSessionFile, 0)

	piRoot := filepath.Join(homeDir, ".pi", "agent", "sessions")
	for _, path := range walkJSONLFiles(piRoot) {
		files = append(files, discoveredSessionFile{filePath: path, harnessID: models.HarnessPi})
	}

	codexRoots := []string{
		filepath.Join(homeDir, ".codex", "sessions"),
		filepath.Join(homeDir, ".codex", "archived_sessions"),
	}
	for _, root := range codexRoots {
		for _, path := range walkJSONLFiles(root) {
			files = append(files, discoveredSessionFile{filePath: path, harnessID: models.HarnessCodex})
		}
	}

	antigravityPatterns := []string{
		filepath.Join(homeDir, ".gemini", "antigravity", "brain", "*", ".system_generated", "logs", "transcript.jsonl"),
		filepath.Join(homeDir, ".gemini", "antigravity-cli", "brain", "*", ".system_generated", "logs", "transcript.jsonl"),
		filepath.Join(homeDir, ".t3", "userdata", "providers", "antigravity", "*", "antigravity-acp", "brain", "*", ".system_generated", "logs", "transcript.jsonl"),
	}
	for _, pattern := range antigravityPatterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, match := range matches {
			files = append(files, discoveredSessionFile{filePath: match, harnessID: models.HarnessAntigravity})
		}
	}

	return files
}

func walkJSONLFiles(root string) []string {
	if !dirExists(root) {
		return nil
	}
	results := make([]string, 0)
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".jsonl") {
			results = append(results, path)
		}
		return nil
	})
	return results
}

func parseSessionFileByHarness(ctx context.Context, harnessID models.HarnessID, filePath string) (ParsedSession, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return ParsedSession{}, fmt.Errorf("parseSessionFileByHarness: %w", err)
	}
	defer func() { _ = file.Close() }()

	switch harnessID {
	case models.HarnessPi:
		return ParsePiSessionJSONL(ctx, file, filePath)
	case models.HarnessCodex:
		return ParseCodexSessionJSONL(ctx, file, filePath)
	case models.HarnessAntigravity:
		var fullReader io.Reader
		fullPath := filepath.Join(filepath.Dir(filePath), "transcript_full.jsonl")
		if fullFile, openErr := os.Open(fullPath); openErr == nil {
			defer func() { _ = fullFile.Close() }()
			fullReader = fullFile
		}
		return ParseAntigravityTranscriptJSONL(ctx, ParseAntigravityParams{
			Reader:     file,
			FullReader: fullReader,
			FilePath:   filePath,
		})
	default:
		return ParsedSession{}, nil
	}
}

func aggregateUsageStats(
	records []models.SessionFileRecord,
	extra []models.SessionActivation,
	since time.Time,
) map[string]models.SessionUsageStat {
	stats := make(map[string]models.SessionUsageStat)

	recordActivation := func(activation models.SessionActivation) {
		if activation.EntitySlug == "" {
			return
		}
		if !since.IsZero() && !activation.ActivatedAt.IsZero() && activation.ActivatedAt.Before(since) {
			return
		}
		stat, exists := stats[activation.EntitySlug]
		if !exists {
			stat = models.SessionUsageStat{
				CanonicalName: activation.EntitySlug,
				RunsByHarness: make(map[models.HarnessID]int),
			}
		}
		stat.TotalRuns30d++
		if activation.HarnessID != "" {
			stat.RunsByHarness[activation.HarnessID]++
		}
		if !activation.ActivatedAt.IsZero() {
			if stat.LastActivatedAt == nil || activation.ActivatedAt.After(*stat.LastActivatedAt) {
				stat.LastActivatedAt = new(activation.ActivatedAt)
			}
		}
		stats[activation.EntitySlug] = stat
	}

	for _, record := range records {
		for _, activation := range record.Activations {
			recordActivation(activation)
		}
	}
	for _, activation := range extra {
		recordActivation(activation)
	}
	return stats
}

func newLargeLineScanner(reader io.Reader) *bufio.Scanner {
	lineScanner := bufio.NewScanner(reader)
	lineScanner.Buffer(make([]byte, scannerInitialBufferBytes), scannerMaxBufferBytes)
	return lineScanner
}

func extractMessageMap(record map[string]any) map[string]any {
	if nested, ok := record["message"].(map[string]any); ok {
		return nested
	}
	if _, hasRole := record["role"]; hasRole {
		return record
	}
	return nil
}

func extractTextContent(content any) string {
	switch typed := content.(type) {
	case string:
		return typed
	case []any:
		var builder strings.Builder
		for _, item := range typed {
			if itemMap, ok := item.(map[string]any); ok {
				if text := stringFromMap(itemMap, "text"); text != "" {
					builder.WriteString(text)
					builder.WriteString("\n")
				}
			}
		}
		return builder.String()
	default:
		return ""
	}
}

func extractTimestamp(record map[string]any) time.Time {
	keys := []string{"timestamp", "createdAt", "time", "ts"}
	for _, key := range keys {
		raw, exists := record[key]
		if !exists || raw == nil {
			continue
		}
		switch typed := raw.(type) {
		case string:
			if parsed, err := time.Parse(time.RFC3339Nano, typed); err == nil {
				return parsed.UTC()
			}
			if parsed, err := time.Parse(time.RFC3339, typed); err == nil {
				return parsed.UTC()
			}
		case float64:
			if typed > 1e12 {
				return time.UnixMilli(int64(typed)).UTC()
			}
			if typed > 0 {
				return time.Unix(int64(typed), 0).UTC()
			}
		}
	}
	return time.Time{}
}

func hasTruncatedField(record map[string]any, fieldName string) bool {
	items, ok := record["truncated_fields"].([]any)
	if !ok {
		return false
	}
	for _, item := range items {
		if text, isString := item.(string); isString && text == fieldName {
			return true
		}
	}
	return false
}

func mapFromAny(raw any) map[string]any {
	if mapped, ok := raw.(map[string]any); ok {
		return mapped
	}
	return nil
}

func parseJSONObjectString(raw string) map[string]any {
	result := make(map[string]any)
	if strings.TrimSpace(raw) == "" {
		return result
	}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func unquoteJSONArg(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var unquoted string
	if err := json.Unmarshal([]byte(trimmed), &unquoted); err == nil {
		return unquoted
	}
	return trimmed
}

func extractSkillPathsFromText(text string) []string {
	matches := skillPathInTextPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	paths := make([]string, 0, len(matches))
	for _, match := range matches {
		candidate := strings.Trim(match[1], `"'`+"`")
		if _, exists := seen[candidate]; exists {
			continue
		}
		seen[candidate] = struct{}{}
		paths = append(paths, candidate)
	}
	return paths
}

func slugFromSkillMDPath(skillMDPath string) string {
	cleaned := filepath.Clean(skillMDPath)
	return filepath.Base(filepath.Dir(cleaned))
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
