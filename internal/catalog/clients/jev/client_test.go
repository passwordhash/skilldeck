package jev

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestMaskAPIKeyAndConfigPersistence(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "empty key", key: "", want: ""},
		{name: "short key masked completely", key: "abcd12", want: "******"},
		{name: "long key shows prefix and suffix", key: "sk-or-v1-1234567890abcdef", want: "sk-o...cdef"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MaskAPIKey(tt.key); got != tt.want {
				t.Fatalf("MaskAPIKey(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}

	t.Run("save and load config with defaults and 0600 mode", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "jev.json")
		saved := models.JevConfig{
			Provider: models.JevProviderOpenRouter,
			APIKey:   "sk-or-v1-secretkey9999",
		}
		if err := SaveConfig(ctx, configPath, saved); err != nil {
			t.Fatalf("SaveConfig error = %v", err)
		}
		info, statErr := os.Stat(configPath)
		if statErr != nil {
			t.Fatalf("Stat error = %v", statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("config file mode = %o, want 0600", info.Mode().Perm())
		}
		loaded, err := LoadConfig(ctx, configPath)
		if err != nil {
			t.Fatalf("LoadConfig error = %v", err)
		}
		if loaded.BaseURL != DefaultOpenRouterBaseURL {
			t.Fatalf("BaseURL = %q, want %q", loaded.BaseURL, DefaultOpenRouterBaseURL)
		}
		if loaded.Model != DefaultOpenRouterModel {
			t.Fatalf("Model = %q, want %q", loaded.Model, DefaultOpenRouterModel)
		}
		if loaded.MaskedKey != "sk-o...9999" {
			t.Fatalf("MaskedKey = %q, want sk-o...9999", loaded.MaskedKey)
		}
	})
}

func TestClientAnalyzeEntityPass1AndPass1bGrounding(t *testing.T) {
	var callCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-secret-key" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		payload := make(map[string]any)
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		questions, _ := payload["questions"].(map[string]any)
		for qKey, rawQ := range questions {
			qMap, _ := rawQ.(map[string]any)
			if qMap["type"] == "choice" {
				criteriaMap, isObject := qMap["criteria"].(map[string]any)
				if !isObject || len(criteriaMap) < 2 {
					t.Errorf("question %q choice criteria must be a dictionary with >=2 entries, got %T (%v)", qKey, qMap["criteria"], qMap["criteria"])
				}
			}
		}
		callCount.Add(1)

		writer.Header().Set("Content-Type", "application/json")
		if _, isPass1 := questions["domain_tag"]; isPass1 {
			_ = json.NewEncoder(writer).Encode(map[string]any{
				"answers": map[string]any{
					"domain_tag": map[string]any{
						"choice": "go_backend",
					},
					"recommend_manual": map[string]any{
						"noul": 0.82,
					},
					"rel__c0_sql_review": map[string]any{
						"choice": "mandatory_invoke",
						"probabilities": map[string]any{
							"none":             0.05,
							"mandatory_invoke": 0.95,
						},
					},
					"rel__c1_unrelated": map[string]any{
						"choice": "none",
						"probabilities": map[string]any{
							"none": 0.92,
						},
					},
				},
				"usage": map[string]any{
					"input_tokens": 500,
					"cost":         0.002,
				},
			})
			return
		}

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"answers": map[string]any{
				"anchor__c0_sql_review": map[string]any{
					"choice": "B2",
				},
			},
			"usage": map[string]any{
				"input_tokens": 200,
				"cost":         0.001,
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.Client())
	config := models.JevConfig{
		Provider: models.JevProviderOpenRouter,
		APIKey:   "test-secret-key",
		BaseURL:  server.URL,
		Model:    DefaultOpenRouterModel,
	}

	input := EntityAnalysisInput{
		Entity: models.Entity{
			ID:            "entity:skill:1",
			Kind:          models.EntityKindSkill,
			CanonicalName: "go-migrations",
			ContentSHA256: "abc123",
			Description:   "Run Go database migrations and invoke sql-review.",
			Blocks: []models.MarkdownBlock{
				{ID: "B1", LineStart: 1, LineEnd: 3, Heading: "Intro", Text: "Overview of migrations."},
				{ID: "B2", LineStart: 5, LineEnd: 8, Heading: "Review", Text: "Always invoke sql-review before applying schema changes."},
			},
		},
		Candidates: []models.Entity{
			{ID: "entity:skill:2", Kind: models.EntityKindSkill, CanonicalName: "sql-review", Description: "Review SQL"},
			{ID: "entity:skill:3", Kind: models.EntityKindSkill, CanonicalName: "unrelated", Description: "CSS styling"},
		},
	}

	result, err := client.AnalyzeEntity(context.Background(), config, input)
	if err != nil {
		t.Fatalf("AnalyzeEntity error = %v", err)
	}
	if callCount.Load() != 2 {
		t.Fatalf("expected 2 HTTP calls (Pass 1 + Pass 1b), got %d", callCount.Load())
	}
	if result.DomainTag != "go_backend" {
		t.Fatalf("DomainTag = %q, want go_backend", result.DomainTag)
	}
	if result.ManualRecommendProb != 0.82 {
		t.Fatalf("ManualRecommendProb = %v, want 0.82", result.ManualRecommendProb)
	}
	if result.InputTokens != 700 {
		t.Fatalf("InputTokens = %d, want 700", result.InputTokens)
	}
	if len(result.Edges) != 1 {
		t.Fatalf("len(Edges) = %d, want 1 (%+v)", len(result.Edges), result.Edges)
	}
	edge := result.Edges[0]
	if edge.BlockID != "B2" || edge.LineStart != 5 || edge.LineEnd != 8 || !strings.Contains(edge.QuoteText, "sql-review") {
		t.Fatalf("unexpected grounded edge: %+v", edge)
	}
}

func TestClientAnalyzeEntityUniqueQuestionKeysNoCollision(t *testing.T) {
	var seenRelationKeys []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		payload := make(map[string]any)
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		questions, _ := payload["questions"].(map[string]any)
		answers := make(map[string]any)
		for key := range questions {
			if strings.HasPrefix(key, "rel__") {
				seenRelationKeys = append(seenRelationKeys, key)
				answers[key] = map[string]any{
					"choice": "conditional_invoke",
					"probabilities": map[string]any{
						"none":               0.1,
						"conditional_invoke": 0.9,
					},
				}
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"answers": answers,
		})
	}))
	defer server.Close()

	client := NewClient(server.Client())
	config := models.JevConfig{
		Provider: models.JevProviderOpenRouter,
		APIKey:   "test-secret-key",
		BaseURL:  server.URL,
		Model:    DefaultOpenRouterModel,
	}

	input := EntityAnalysisInput{
		Entity: models.Entity{
			ID:            "entity:skill:src",
			Kind:          models.EntityKindSkill,
			CanonicalName: "go-ci",
			Description:   "Run go tests",
		},
		Candidates: []models.Entity{
			{ID: "entity:skill:1", Kind: models.EntityKindSkill, CanonicalName: "go-test", Description: "Run go-test"},
			{ID: "entity:skill:2", Kind: models.EntityKindSkill, CanonicalName: "go_test", Description: "Run go_test"},
		},
	}

	result, err := client.AnalyzeEntity(context.Background(), config, input)
	if err != nil {
		t.Fatalf("AnalyzeEntity error = %v", err)
	}
	if len(seenRelationKeys) != 2 {
		t.Fatalf("expected 2 distinct relation question keys, got %d (%v)", len(seenRelationKeys), seenRelationKeys)
	}
	if len(result.Edges) != 2 {
		t.Fatalf("expected 2 edges for go-test and go_test, got %d (%+v)", len(result.Edges), result.Edges)
	}
}

func TestClientAnalyzeCollisionsPass2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"decisions": map[string]any{
				"overlap__p0_go_test__go_testing": map[string]any{
					"noul": 0.88,
				},
			},
			"usage": map[string]any{
				"input_tokens": 350,
				"cost":         0.0015,
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.Client())
	config := models.JevConfig{
		Provider: models.JevProviderTypeSafe,
		APIKey:   "ts-secret-key",
		BaseURL:  server.URL,
		Model:    DefaultTypeSafeModel,
	}

	autoSkills := []models.Entity{
		{ID: "e1", Kind: models.EntityKindSkill, CanonicalName: "go-test", DomainTag: "go_backend", Description: "Run go unit tests"},
		{ID: "e2", Kind: models.EntityKindSkill, CanonicalName: "go-testing", DomainTag: "go_backend", Description: "Write go unit tests"},
	}

	result, err := client.AnalyzeCollisions(context.Background(), config, autoSkills)
	if err != nil {
		t.Fatalf("AnalyzeCollisions error = %v", err)
	}
	if result.InputTokens != 350 || result.CostUSD != 0.0015 {
		t.Fatalf("usage = (%d, %v), want (350, 0.0015)", result.InputTokens, result.CostUSD)
	}
	if len(result.Records) != 1 {
		t.Fatalf("len(Records) = %d, want 1", len(result.Records))
	}
	if result.Records[0].Probability != 0.88 {
		t.Fatalf("Probability = %v, want 0.88", result.Records[0].Probability)
	}
}

func TestConfigProviderDefaultSwitchingAndTypeSafePrefix(t *testing.T) {
	ctx := context.Background()
	configPath := filepath.Join(t.TempDir(), "config.json")

	err := SaveConfig(ctx, configPath, models.JevConfig{
		Provider: models.JevProviderTypeSafe,
		APIKey:   "apikey_1234567890abcdef",
		BaseURL:  DefaultOpenRouterBaseURL,
		Model:    DefaultOpenRouterModel,
	})
	if err != nil {
		t.Fatalf("SaveConfig error = %v", err)
	}

	loaded, err := LoadConfig(ctx, configPath)
	if err != nil {
		t.Fatalf("LoadConfig error = %v", err)
	}
	if loaded.Provider != models.JevProviderTypeSafe {
		t.Fatalf("Provider = %q, want %q", loaded.Provider, models.JevProviderTypeSafe)
	}
	if loaded.BaseURL != DefaultTypeSafeBaseURL {
		t.Fatalf("BaseURL = %q, want %q", loaded.BaseURL, DefaultTypeSafeBaseURL)
	}
	if loaded.Model != DefaultTypeSafeModel {
		t.Fatalf("Model = %q, want %q", loaded.Model, DefaultTypeSafeModel)
	}
}
