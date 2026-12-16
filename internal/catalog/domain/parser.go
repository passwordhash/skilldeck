package domain

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

func EstimateTokens(text string) int {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	return (len(trimmed) + 3) / 4
}

func SplitMarkdownBlocks(body string, bodyStartLine int) []models.MarkdownBlock {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil
	}
	if bodyStartLine <= 0 {
		bodyStartLine = 1
	}

	lines := strings.Split(normalized, "\n")
	type rawSegment struct {
		lineStart int
		lineEnd   int
		heading   string
		text      string
		isHeading bool
	}

	var segments []rawSegment
	currentHeading := ""
	var buffer []string
	segmentStart := 0

	flush := func(endLine int) {
		if len(buffer) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(buffer, "\n"))
		if text != "" {
			segments = append(segments, rawSegment{
				lineStart: segmentStart,
				lineEnd:   endLine,
				heading:   currentHeading,
				text:      text,
			})
		}
		buffer = nil
		segmentStart = 0
	}

	for index, line := range lines {
		lineNumber := bodyStartLine + index
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			flush(lineNumber - 1)
			continue
		}

		heading := parseHeadingLine(trimmed)
		if heading.found {
			flush(lineNumber - 1)
			currentHeading = heading.text
			segments = append(segments, rawSegment{
				lineStart: lineNumber,
				lineEnd:   lineNumber,
				heading:   currentHeading,
				text:      trimmed,
				isHeading: true,
			})
			continue
		}

		if len(buffer) == 0 {
			segmentStart = lineNumber
		}
		buffer = append(buffer, line)
	}
	flush(bodyStartLine + len(lines) - 1)

	if len(segments) == 0 {
		return nil
	}

	var blocks []models.MarkdownBlock
	var accumulator rawSegment
	hasAccumulator := false

	emit := func() {
		if !hasAccumulator {
			return
		}
		blocks = append(blocks, models.MarkdownBlock{
			ID:        fmt.Sprintf("B%d", len(blocks)+1),
			LineStart: accumulator.lineStart,
			LineEnd:   accumulator.lineEnd,
			Heading:   accumulator.heading,
			Text:      accumulator.text,
		})
		hasAccumulator = false
	}

	for _, segment := range segments {
		if !hasAccumulator {
			accumulator = segment
			hasAccumulator = true
			continue
		}

		sameHeading := accumulator.heading == segment.heading
		combinedLength := len(accumulator.text) + 2 + len(segment.text)
		shouldMerge := sameHeading && !segment.isHeading && (accumulator.isHeading || combinedLength <= 400)

		if shouldMerge {
			accumulator.text = accumulator.text + "\n\n" + segment.text
			accumulator.lineEnd = segment.lineEnd
			accumulator.isHeading = false
			continue
		}

		emit()
		accumulator = segment
		hasAccumulator = true
	}
	emit()

	return blocks
}

type ParsedDocument struct {
	Frontmatter models.FrontmatterMeta
	Body        string
	Blocks      []models.MarkdownBlock
}

type OpenAIYAMLMeta struct {
	AllowImplicitInvocation *bool
	DisplayName             string
	ShortDescription        string
}

type headingParseResult struct {
	text  string
	found bool
}

type delimitedFrontmatterResult struct {
	frontmatterText string
	body            string
	bodyStartLine   int
	found           bool
}

func ParseDocument(kind models.EntityKind, raw string) (ParsedDocument, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	rawFields := map[string]any{}
	body := normalized
	bodyStartLine := 1

	switch {
	case strings.HasPrefix(normalized, "---\n") || normalized == "---":
		split := splitDelimitedFrontmatter(normalized, "---")
		if split.found {
			if err := yaml.Unmarshal([]byte(split.frontmatterText), &rawFields); err != nil {
				return ParsedDocument{}, fmt.Errorf("ParseDocument: yaml frontmatter: %w", err)
			}
			body = split.body
			bodyStartLine = split.bodyStartLine
		}
	case strings.HasPrefix(normalized, "+++\n") || normalized == "+++":
		split := splitDelimitedFrontmatter(normalized, "+++")
		if split.found {
			if err := toml.Unmarshal([]byte(split.frontmatterText), &rawFields); err != nil {
				return ParsedDocument{}, fmt.Errorf("ParseDocument: toml frontmatter: %w", err)
			}
			body = split.body
			bodyStartLine = split.bodyStartLine
		}
	case kind == models.EntityKindAgent:
		var parsed map[string]any
		if err := toml.Unmarshal([]byte(normalized), &parsed); err == nil && len(parsed) > 0 {
			rawFields = parsed
			body = stringFromMap(parsed, "developer_instructions")
			bodyStartLine = 1
		}
	}

	meta := extractFrontmatterMeta(rawFields)
	blocks := SplitMarkdownBlocks(body, bodyStartLine)
	return ParsedDocument{
		Frontmatter: meta,
		Body:        body,
		Blocks:      blocks,
	}, nil
}

func ParseOpenAIYAML(raw string) (OpenAIYAMLMeta, error) {
	type openAIYAMLDoc struct {
		Policy struct {
			AllowImplicitInvocation *bool `yaml:"allow_implicit_invocation"`
		} `yaml:"policy"`
		Interface struct {
			DisplayName      string `yaml:"display_name"`
			ShortDescription string `yaml:"short_description"`
		} `yaml:"interface"`
	}

	var document openAIYAMLDoc
	if err := yaml.Unmarshal([]byte(raw), &document); err != nil {
		return OpenAIYAMLMeta{}, fmt.Errorf("ParseOpenAIYAML: %w", err)
	}
	return OpenAIYAMLMeta{
		AllowImplicitInvocation: document.Policy.AllowImplicitInvocation,
		DisplayName:             strings.TrimSpace(document.Interface.DisplayName),
		ShortDescription:        strings.TrimSpace(document.Interface.ShortDescription),
	}, nil
}

func parseHeadingLine(trimmed string) headingParseResult {
	if !strings.HasPrefix(trimmed, "#") {
		return headingParseResult{}
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == '#' {
		count++
	}
	if count == 0 || count > 6 || count >= len(trimmed) || trimmed[count] != ' ' {
		return headingParseResult{}
	}
	return headingParseResult{
		text:  strings.TrimSpace(trimmed[count+1:]),
		found: true,
	}
}

func splitDelimitedFrontmatter(text, delimiter string) delimitedFrontmatterResult {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != delimiter {
		return delimitedFrontmatterResult{
			body:          text,
			bodyStartLine: 1,
		}
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == delimiter {
			frontmatterText := strings.Join(lines[1:index], "\n")
			rest := strings.Join(lines[index+1:], "\n")
			return delimitedFrontmatterResult{
				frontmatterText: frontmatterText,
				body:            rest,
				bodyStartLine:   index + 2,
				found:           true,
			}
		}
	}
	return delimitedFrontmatterResult{
		body:          text,
		bodyStartLine: 1,
	}
}

func extractFrontmatterMeta(rawFields map[string]any) models.FrontmatterMeta {
	if rawFields == nil {
		rawFields = map[string]any{}
	}
	meta := models.FrontmatterMeta{
		Name:                   stringFromMap(rawFields, "name"),
		Description:            stringFromMap(rawFields, "description"),
		ArgumentHint:           firstStringFromMap(rawFields, "argument-hint", "argumentHint"),
		DisableModelInvocation: firstBoolFromMap(rawFields, "disable-model-invocation", "disableModelInvocation"),
		Skills:                 stringSliceFromMap(rawFields, "skills"),
		ExcludeTools:           firstStringSliceFromMap(rawFields, "excludeTools", "exclude-tools", "exclude_tools"),
		RawFields:              rawFields,
	}
	if compatibilityRaw, ok := rawFields["compatibility"]; ok {
		if compatibilityMap, ok := compatibilityRaw.(map[string]any); ok {
			meta.Compatibility = compatibilityMap
		}
	}
	return meta
}

func stringFromMap(fields map[string]any, key string) string {
	value, ok := fields[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(fmt.Sprintf("%v", value))
}

func firstStringFromMap(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := stringFromMap(fields, key); value != "" {
			return value
		}
	}
	return ""
}

func firstBoolFromMap(fields map[string]any, keys ...string) bool {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || value == nil {
			continue
		}
		if flag, ok := value.(bool); ok {
			return flag
		}
	}
	return false
}

func firstStringSliceFromMap(fields map[string]any, keys ...string) []string {
	for _, key := range keys {
		if list := stringSliceFromMap(fields, key); len(list) > 0 {
			return list
		}
	}
	return nil
}

func stringSliceFromMap(fields map[string]any, key string) []string {
	value, ok := fields[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		parts := strings.Split(typed, ",")
		var out []string
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []string:
		var out []string
		for _, item := range typed {
			trimmed := strings.TrimSpace(item)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []any:
		var out []string
		for _, item := range typed {
			trimmed := strings.TrimSpace(fmt.Sprintf("%v", item))
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		return nil
	}
}
