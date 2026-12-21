package models

import (
	"fmt"
	"time"
)

type JevProvider string

const (
	JevProviderOpenRouter JevProvider = "openrouter"
	JevProviderTypeSafe   JevProvider = "typesafe"
)

func ParseJevProvider(raw string) (JevProvider, error) {
	switch JevProvider(raw) {
	case JevProviderOpenRouter, JevProviderTypeSafe:
		return JevProvider(raw), nil
	default:
		return "", fmt.Errorf("ParseJevProvider: %w: %q", ErrInvalidInput, raw)
	}
}

type JevConfig struct {
	Provider          JevProvider `json:"provider"`
	APIKey            string      `json:"apiKey"`
	MaskedKey         string      `json:"maskedKey"`
	Model             string      `json:"model"`
	BaseURL           string      `json:"baseUrl"`
	AutoAnalyzeOnScan bool        `json:"autoAnalyzeOnScan"`
}

type JevStatus struct {
	Configured        bool        `json:"configured"`
	Provider          JevProvider `json:"provider"`
	MaskedKey         string      `json:"maskedKey"`
	Model             string      `json:"model"`
	BaseURL           string      `json:"baseUrl"`
	AutoAnalyzeOnScan bool        `json:"autoAnalyzeOnScan"`
	CachedCount       int         `json:"cachedCount"`
	UnindexedCount    int         `json:"unindexedCount"`
	CollisionCount    int         `json:"collisionCount"`
	LastAnalyzedAt    *time.Time  `json:"lastAnalyzedAt"`
}

type JevCacheEntry struct {
	ContentSHA256 string    `json:"contentSha256"`
	CatalogHash   string    `json:"catalogHash"`
	Model         string    `json:"model"`
	ResponseJSON  string    `json:"responseJson"`
	AnalyzedAt    time.Time `json:"analyzedAt"`
}

type JevCollisionRecord struct {
	PairKey     string    `json:"pairKey"`
	EntityAID   string    `json:"entityAId"`
	EntityBID   string    `json:"entityBId"`
	Probability float64   `json:"probability"`
	AnalyzedAt  time.Time `json:"analyzedAt"`
}

type JevAnalysisSummary struct {
	AnalyzedEntities int     `json:"analyzedEntities"`
	CachedEntities   int     `json:"cachedEntities"`
	DiscoveredEdges  int     `json:"discoveredEdges"`
	CollisionsFound  int     `json:"collisionsFound"`
	InputTokens      int     `json:"inputTokens"`
	EstimatedCostUSD float64 `json:"estimatedCostUsd"`
}
