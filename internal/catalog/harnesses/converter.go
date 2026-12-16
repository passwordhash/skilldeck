package harnesses

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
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

func (c *DefaultConverter) Convert(ctx context.Context, entity models.Entity, target models.HarnessID) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", fmt.Errorf("Convert: %w", err)
	}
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

type codexAgentTOML struct {
	Name                  string `toml:"name"`
	Description           string `toml:"description"`
	DeveloperInstructions string `toml:"developer_instructions"`
}

func convertMarkdownAgentToCodexTOML(entity models.Entity, raw string) ([]byte, string, error) {
	split := splitFrontmatter(raw)
	meta := agentFrontmatter{
		Name:        entity.CanonicalName,
		Description: entity.Description,
		Skills:      entity.Frontmatter.Skills,
	}
	if split.HasFrontmatter && strings.TrimSpace(split.Frontmatter) != "" {
		var parsed agentFrontmatter
		if err := yaml.Unmarshal([]byte(split.Frontmatter), &parsed); err != nil {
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
	instructions.WriteString(strings.TrimSpace(split.Body))
	payload := codexAgentTOML{
		Name:                  meta.Name,
		Description:           meta.Description,
		DeveloperInstructions: instructions.String(),
	}
	var buffer bytes.Buffer
	if err := toml.NewEncoder(&buffer).Encode(payload); err != nil {
		return nil, "", fmt.Errorf("convertMarkdownAgentToCodexTOML: %w", err)
	}
	return buffer.Bytes(), entity.CanonicalName + ".toml", nil
}
