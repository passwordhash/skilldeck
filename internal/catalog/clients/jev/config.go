package jev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func LoadConfig(ctx context.Context, configPath string) (models.JevConfig, error) {
	if err := ctx.Err(); err != nil {
		return models.JevConfig{}, fmt.Errorf("LoadConfig: %w", err)
	}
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

func SaveConfig(ctx context.Context, configPath string, config models.JevConfig) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SaveConfig: %w", err)
	}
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
	trimmedKey := strings.TrimSpace(config.APIKey)
	if config.Provider == "" {
		if strings.HasPrefix(trimmedKey, "apikey_") {
			config.Provider = models.JevProviderTypeSafe
		} else {
			config.Provider = models.JevProviderOpenRouter
		}
	}
	switch config.Provider {
	case models.JevProviderTypeSafe:
		if config.BaseURL == "" || config.BaseURL == DefaultOpenRouterBaseURL {
			config.BaseURL = DefaultTypeSafeBaseURL
		}
		if config.Model == "" || config.Model == DefaultOpenRouterModel {
			config.Model = DefaultTypeSafeModel
		}
	default:
		config.Provider = models.JevProviderOpenRouter
		if config.BaseURL == "" || config.BaseURL == DefaultTypeSafeBaseURL {
			config.BaseURL = DefaultOpenRouterBaseURL
		}
		if config.Model == "" || config.Model == DefaultTypeSafeModel {
			config.Model = DefaultOpenRouterModel
		}
	}
	config.MaskedKey = MaskAPIKey(config.APIKey)
	return config
}
