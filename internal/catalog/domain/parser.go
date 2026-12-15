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
	var buf []string
	segStart := 0

	flush := func(endLine int) {
		if len(buf) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(buf, "\n"))
		if text != "" {
			segments = append(segments, rawSegment{
				lineStart: segStart,
				lineEnd:   endLine,
				heading:   currentHeading,
				text:      text,
			})
		}
		buf = nil
		segStart = 0
	}

	for index, line := range lines {
		lineNum := bodyStartLine + index
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			flush(lineNum - 1)
			continue
		}

		if headingText, ok := parseHeadingLine(trimmed); ok {
			flush(lineNum - 1)
			currentHeading = headingText
			segments = append(segments, rawSegment{
				lineStart: lineNum,
				lineEnd:   lineNum,
				heading:   currentHeading,
				text:      trimmed,
				isHeading: true,
			})
			continue
		}

		if len(buf) == 0 {
			segStart = lineNum
		}
		buf = append(buf, line)
	}
	flush(bodyStartLine + len(lines) - 1)

	if len(segments) == 0 {
		return nil
	}

	var blocks []models.MarkdownBlock
	var acc rawSegment
	hasAcc := false

	emit := func() {
		if !hasAcc {
			return
		}
		blocks = append(blocks, models.MarkdownBlock{
			ID:        fmt.Sprintf("B%d", len(blocks)+1),
			LineStart: acc.lineStart,
			LineEnd:   acc.lineEnd,
			Heading:   acc.heading,
			Text:      acc.text,
		})
		hasAcc = false
	}

	for _, seg := range segments {
		if !hasAcc {
			acc = seg
			hasAcc = true
			continue
		}

		sameHeading := acc.heading == seg.heading
		combinedLen := len(acc.text) + 2 + len(seg.text)
		shouldMerge := sameHeading && !seg.isHeading && (acc.isHeading || combinedLen <= 400)

		if shouldMerge {
			acc.text = acc.text + "\n\n" + seg.text
			acc.lineEnd = seg.lineEnd
			acc.isHeading = false
			continue
		}

		emit()
		acc = seg
		hasAcc = true
	}
	emit()

	return blocks
}

func ParseDocument(kind models.EntityKind, raw string) (models.FrontmatterMeta, string, []models.MarkdownBlock, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	rawFields := map[string]any{}
	body := normalized
	bodyStartLine := 1

	switch {
	case strings.HasPrefix(normalized, "---\n") || normalized == "---":
		fmText, rest, restStartLine, ok := splitDelimitedFrontmatter(normalized, "---")
		if ok {
			if err := yaml.Unmarshal([]byte(fmText), &rawFields); err != nil {
				return models.FrontmatterMeta{}, "", nil, fmt.Errorf("ParseDocument: yaml frontmatter: %w", err)
			}
			body = rest
			bodyStartLine = restStartLine
		}
	case strings.HasPrefix(normalized, "+++\n") || normalized == "+++":
		fmText, rest, restStartLine, ok := splitDelimitedFrontmatter(normalized, "+++")
		if ok {
			if err := toml.Unmarshal([]byte(fmText), &rawFields); err != nil {
				return models.FrontmatterMeta{}, "", nil, fmt.Errorf("ParseDocument: toml frontmatter: %w", err)
			}
			body = rest
			bodyStartLine = restStartLine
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
	return meta, body, blocks, nil
}

func ParseOpenAIYAML(raw string) (*bool, string, string) {
	type openAIYAMLDoc struct {
		Policy struct {
			AllowImplicitInvocation *bool `yaml:"allow_implicit_invocation"`
		} `yaml:"policy"`
		Interface struct {
			DisplayName      string `yaml:"display_name"`
			ShortDescription string `yaml:"short_description"`
		} `yaml:"interface"`
	}

	var doc openAIYAMLDoc
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, "", ""
	}
	return doc.Policy.AllowImplicitInvocation, strings.TrimSpace(doc.Interface.DisplayName), strings.TrimSpace(doc.Interface.ShortDescription)
}

func parseHeadingLine(trimmed string) (string, bool) {
	if !strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == '#' {
		count++
	}
	if count == 0 || count > 6 || count >= len(trimmed) || trimmed[count] != ' ' {
		return "", false
	}
	return strings.TrimSpace(trimmed[count+1:]), true
}

func splitDelimitedFrontmatter(text, delimiter string) (string, string, int, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != delimiter {
		return "", text, 1, false
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == delimiter {
			fmText := strings.Join(lines[1:index], "\n")
			rest := strings.Join(lines[index+1:], "\n")
			return fmText, rest, index + 2, true
		}
	}
	return "", text, 1, false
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
	if compatRaw, ok := rawFields["compatibility"]; ok {
		if compatMap, ok := compatRaw.(map[string]any); ok {
			meta.Compatibility = compatMap
		}
	}
	return meta
}

func stringFromMap(fields map[string]any, key string) string {
	val, ok := fields[key]
	if !ok || val == nil {
		return ""
	}
	if str, ok := val.(string); ok {
		return strings.TrimSpace(str)
	}
	return strings.TrimSpace(fmt.Sprintf("%v", val))
}

func firstStringFromMap(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if val := stringFromMap(fields, key); val != "" {
			return val
		}
	}
	return ""
}

func firstBoolFromMap(fields map[string]any, keys ...string) bool {
	for _, key := range keys {
		val, ok := fields[key]
		if !ok || val == nil {
			continue
		}
		if b, ok := val.(bool); ok {
			return b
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
	val, ok := fields[key]
	if !ok || val == nil {
		return nil
	}
	switch typed := val.(type) {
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
