package jev

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

const (
	DefaultOpenRouterBaseURL = "https://openrouter.ai/api/alpha/decisions"
	DefaultOpenRouterModel   = "typesafe/jev-latest"
	DefaultTypeSafeBaseURL   = "https://api.typesafe.ai/v1/systemone"
	DefaultTypeSafeModel     = "jev-latest"
)

type EntityAnalysisInput struct {
	Entity     models.Entity
	Candidates []models.Entity
}

type EntityAnalysisResult struct {
	EntityID            string
	ContentSHA256       string
	CatalogHash         string
	DomainTag           string
	ManualRecommendProb float64
	Edges               []models.GraphEdge
	InputTokens         int
	CostUSD             float64
	RawResponseJSON     string
}

func ComputeCatalogHash(entities []models.Entity) string {
	keys := make([]string, 0, len(entities))
	for _, entity := range entities {
		keys = append(keys, fmt.Sprintf("%s:%s", entity.Kind, entity.CanonicalName))
	}
	sort.Strings(keys)
	joined := strings.Join(keys, "\n")
	sum := sha256.Sum256([]byte(joined))
	return hex.EncodeToString(sum[:])
}

func MaskAPIKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return strings.Repeat("*", len(trimmed))
	}
	return trimmed[:4] + "..." + trimmed[len(trimmed)-4:]
}

func LoadConfig(configPath string) (models.JevConfig, error) {
	var config models.JevConfig
	if strings.TrimSpace(configPath) != "" {
		raw, err := os.ReadFile(configPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return models.JevConfig{}, fmt.Errorf("LoadConfig: %w", err)
		}
		if err == nil && len(strings.TrimSpace(string(raw))) > 0 {
			if unmarshalErr := json.Unmarshal(raw, &config); unmarshalErr != nil {
				return models.JevConfig{}, fmt.Errorf("LoadConfig: %w", unmarshalErr)
			}
		}
	}

	if config.APIKey == "" {
		openRouterKey := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
		typeSafeKey := strings.TrimSpace(os.Getenv("TYPESAFE_API_KEY"))
		switch {
		case config.Provider == models.JevProviderTypeSafe && typeSafeKey != "":
			config.APIKey = typeSafeKey
		case config.Provider == models.JevProviderOpenRouter && openRouterKey != "":
			config.APIKey = openRouterKey
		case openRouterKey != "":
			config.Provider = models.JevProviderOpenRouter
			config.APIKey = openRouterKey
		case typeSafeKey != "":
			config.Provider = models.JevProviderTypeSafe
			config.APIKey = typeSafeKey
		}
	}

	config = applyConfigDefaults(config)
	return config, nil
}

func SaveConfig(configPath string, config models.JevConfig) error {
	if strings.TrimSpace(configPath) == "" {
		return fmt.Errorf("SaveConfig: %w", models.ErrInvalidInput)
	}
	config = applyConfigDefaults(config)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return fmt.Errorf("SaveConfig: %w", err)
	}
	encoded, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("SaveConfig: %w", err)
	}
	if err := os.WriteFile(configPath, encoded, 0o600); err != nil {
		return fmt.Errorf("SaveConfig: %w", err)
	}
	return nil
}

func applyConfigDefaults(config models.JevConfig) models.JevConfig {
	if config.Provider == "" {
		config.Provider = models.JevProviderOpenRouter
	}
	switch config.Provider {
	case models.JevProviderTypeSafe:
		if config.BaseURL == "" {
			config.BaseURL = DefaultTypeSafeBaseURL
		}
		if config.Model == "" {
			config.Model = DefaultTypeSafeModel
		}
	default:
		config.Provider = models.JevProviderOpenRouter
		if config.BaseURL == "" {
			config.BaseURL = DefaultOpenRouterBaseURL
		}
		if config.Model == "" {
			config.Model = DefaultOpenRouterModel
		}
	}
	config.MaskedKey = MaskAPIKey(config.APIKey)
	return config
}
