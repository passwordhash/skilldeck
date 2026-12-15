package harnesses

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"gopkg.in/yaml.v3"
)

type DefaultConverter struct{}

func NewDefaultConverter() *DefaultConverter {
	return &DefaultConverter{}
}

func (c *DefaultConverter) CanConvert(kind models.EntityKind, target models.HarnessID) bool {
	switch kind {
	case models.EntityKindAgent:
		return target == models.HarnessCodex
	case models.EntityKindPrompt:
		return target == models.HarnessCodex || target == models.HarnessPi || target == models.HarnessAntigravity
	default:
		return false
	}
}

func (c *DefaultConverter) Convert(entity models.Entity, target models.HarnessID) ([]byte, string, error) {
	if !c.CanConvert(entity.Kind, target) {
		return nil, "", fmt.Errorf("Convert: %w: %s -> %s", models.ErrUnsupportedMode, entity.Kind, target)
	}
	rawBytes, err := os.ReadFile(entity.CanonicalPath)
	if err != nil {
		return nil, "", fmt.Errorf("Convert: %w", err)
	}
	switch {
	case entity.Kind == models.EntityKindAgent && target == models.HarnessCodex:
		return convertMarkdownAgentToCodexTOML(entity, string(rawBytes))
	default:
		return rawBytes, entity.CanonicalName + ".md", nil
	}
}

type agentFrontmatter struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Skills      []string `yaml:"skills"`
}

func convertMarkdownAgentToCodexTOML(entity models.Entity, raw string) ([]byte, string, error) {
	frontmatterRaw, body, hasFrontmatter := splitFrontmatter(raw)
	meta := agentFrontmatter{
		Name:        entity.CanonicalName,
		Description: entity.Description,
		Skills:      entity.Frontmatter.Skills,
	}
	if hasFrontmatter && strings.TrimSpace(frontmatterRaw) != "" {
		var parsed agentFrontmatter
		if err := yaml.Unmarshal([]byte(frontmatterRaw), &parsed); err != nil {
			return nil, "", fmt.Errorf("convertMarkdownAgentToCodexTOML: %w", err)
		}
		if parsed.Name != "" {
			meta.Name = parsed.Name
		}
		if parsed.Description != "" {
			meta.Description = parsed.Description
		}
		if len(parsed.Skills) > 0 {
			meta.Skills = parsed.Skills
		}
	}
	var instructions strings.Builder
	if len(meta.Skills) > 0 {
		instructions.WriteString("Bound skills: ")
		instructions.WriteString(strings.Join(meta.Skills, ", "))
		instructions.WriteString("\n\n")
	}
	instructions.WriteString(strings.TrimSpace(body))
	escapedInstructions := strings.ReplaceAll(instructions.String(), `"""`, `\"\"\"`)
	var out strings.Builder
	out.WriteString("name = ")
	out.WriteString(strconv.Quote(meta.Name))
	out.WriteString("\n")
	out.WriteString("description = ")
	out.WriteString(strconv.Quote(meta.Description))
	out.WriteString("\n")
	out.WriteString("developer_instructions = \"\"\"\n")
	out.WriteString(escapedInstructions)
	out.WriteString("\n\"\"\"\n")
	return []byte(out.String()), entity.CanonicalName + ".toml", nil
}
