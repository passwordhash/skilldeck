package jev

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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

type CollisionAnalysisResult struct {
	Records     []models.JevCollisionRecord
	InputTokens int
	CostUSD     float64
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
