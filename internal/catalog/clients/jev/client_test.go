package jev

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestMaskAPIKeyAndConfigPersistence(t *testing.T) {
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

	t.Run("save and load config with defaults", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "jev.json")
		saved := models.JevConfig{
			Provider: models.JevProviderOpenRouter,
			APIKey:   "sk-or-v1-secretkey9999",
		}
		if err := SaveConfig(configPath, saved); err != nil {
			t.Fatalf("SaveConfig error = %v", err)
		}
		loaded, err := LoadConfig(configPath)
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
					"rel__sql_review": map[string]any{
						"choice": "mandatory_invoke",
						"probabilities": map[string]any{
							"none":             0.05,
							"mandatory_invoke": 0.95,
						},
					},
					"rel__unrelated": map[string]any{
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
				"anchor__sql_review": map[string]any{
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

func TestClientAnalyzeCollisionsPass2(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"decisions": map[string]any{
				"overlap__go_test__go_testing": map[string]any{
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

	collisions, tokens, cost, err := client.AnalyzeCollisions(context.Background(), config, autoSkills)
	if err != nil {
		t.Fatalf("AnalyzeCollisions error = %v", err)
	}
	if tokens != 350 || cost != 0.0015 {
		t.Fatalf("usage = (%d, %v), want (350, 0.0015)", tokens, cost)
	}
	if len(collisions) != 1 {
		t.Fatalf("len(collisions) = %d, want 1", len(collisions))
	}
	if collisions[0].Probability != 0.88 {
		t.Fatalf("Probability = %v, want 0.88", collisions[0].Probability)
	}
}
