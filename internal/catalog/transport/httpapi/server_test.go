package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestServerEndpoints(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		target     string
		body       string
		serviceErr error
		wantStatus int
		wantSubstr string
	}{
		{
			name:       "get snapshot",
			method:     http.MethodGet,
			target:     "/api/v1/snapshot?project=/tmp/repo",
			wantStatus: http.StatusOK,
			wantSubstr: `"entities"`,
		},
		{
			name:       "post scan",
			method:     http.MethodPost,
			target:     "/api/v1/scan",
			wantStatus: http.StatusOK,
			wantSubstr: `"entities"`,
		},
		{
			name:       "get entity content",
			method:     http.MethodGet,
			target:     "/api/v1/entities/skill%3Ademo/content",
			wantStatus: http.StatusOK,
			wantSubstr: `"skill:demo"`,
		},
		{
			name:       "post policy",
			method:     http.MethodPost,
			target:     "/api/v1/policies",
			body:       `{"entityId":"e1","harnessId":"pi","mode":"manual"}`,
			wantStatus: http.StatusOK,
			wantSubstr: `"manual"`,
		},
		{
			name:       "post policies bulk",
			method:     http.MethodPost,
			target:     "/api/v1/policies/bulk",
			body:       `{"items":[{"entityId":"e1","harnessId":"pi","mode":"off"}]}`,
			wantStatus: http.StatusOK,
			wantSubstr: `"updatedCount":1`,
		},
		{
			name:       "get profiles",
			method:     http.MethodGet,
			target:     "/api/v1/profiles",
			wantStatus: http.StatusOK,
			wantSubstr: `"items"`,
		},
		{
			name:       "post profile",
			method:     http.MethodPost,
			target:     "/api/v1/profiles",
			body:       `{"name":"work"}`,
			wantStatus: http.StatusCreated,
			wantSubstr: `"work"`,
		},
		{
			name:       "apply profile",
			method:     http.MethodPost,
			target:     "/api/v1/profiles/p1/apply",
			wantStatus: http.StatusOK,
			wantSubstr: `"doctorSummary"`,
		},
		{
			name:       "delete profile",
			method:     http.MethodDelete,
			target:     "/api/v1/profiles/p1",
			wantStatus: http.StatusOK,
			wantSubstr: `"deletedId":"p1"`,
		},
		{
			name:       "get context preview",
			method:     http.MethodGet,
			target:     "/api/v1/context-preview?harness=pi&project=/tmp",
			wantStatus: http.StatusOK,
			wantSubstr: `"harnessId":"pi"`,
		},
		{
			name:       "post jev analyze",
			method:     http.MethodPost,
			target:     "/api/v1/jev/analyze",
			wantStatus: http.StatusOK,
			wantSubstr: `"analyzedEntities":2`,
		},
		{
			name:       "post edge override",
			method:     http.MethodPost,
			target:     "/api/v1/edges/override",
			body:       `{"fromEntityId":"e1","targetSlug":"s2","edgeKind":"mandatory_invoke","verdict":"confirmed"}`,
			wantStatus: http.StatusOK,
			wantSubstr: `"confirmed"`,
		},
		{
			name:       "get jev settings",
			method:     http.MethodGet,
			target:     "/api/v1/jev/settings",
			wantStatus: http.StatusOK,
			wantSubstr: `"configured":true`,
		},
		{
			name:       "put jev settings",
			method:     http.MethodPut,
			target:     "/api/v1/jev/settings",
			body:       `{"provider":"openrouter","apiKey":"sk-1234"}`,
			wantStatus: http.StatusOK,
			wantSubstr: `"configured":true`,
		},
		{
			name:       "post doctor fix",
			method:     http.MethodPost,
			target:     "/api/v1/doctor/fix",
			body:       `{"issueId":"i1","action":"set_manual"}`,
			wantStatus: http.StatusOK,
			wantSubstr: `"doctorSummary"`,
		},
		{
			name:       "get backups",
			method:     http.MethodGet,
			target:     "/api/v1/backups",
			wantStatus: http.StatusOK,
			wantSubstr: `"b1"`,
		},
		{
			name:       "post restore backup",
			method:     http.MethodPost,
			target:     "/api/v1/backups/b1/restore",
			wantStatus: http.StatusOK,
			wantSubstr: `"b1"`,
		},
		{
			name:       "error mapping not found",
			method:     http.MethodGet,
			target:     "/api/v1/snapshot",
			serviceErr: models.ErrNotFound,
			wantStatus: http.StatusNotFound,
			wantSubstr: `"not_found"`,
		},
		{
			name:       "error mapping jev not configured",
			method:     http.MethodPost,
			target:     "/api/v1/jev/analyze",
			serviceErr: models.ErrJevNotConfigured,
			wantStatus: http.StatusUnprocessableEntity,
			wantSubstr: `"jev_not_configured"`,
		},
		{
			name:       "error mapping internal error hides raw detail",
			method:     http.MethodGet,
			target:     "/api/v1/snapshot",
			serviceErr: errors.New("secret database path"),
			wantStatus: http.StatusInternalServerError,
			wantSubstr: `"internal server error"`,
		},
		{
			name:       "spa static asset",
			method:     http.MethodGet,
			target:     "/app.js",
			wantStatus: http.StatusOK,
			wantSubstr: "console.log",
		},
		{
			name:       "spa missing hashed asset returns 404 instead of index html",
			method:     http.MethodGet,
			target:     "/assets/DoctorScreen-stalehash.js",
			wantStatus: http.StatusNotFound,
			wantSubstr: "404 page not found",
		},
		{
			name:       "spa fallback route",
			method:     http.MethodGet,
			target:     "/doctor/issues",
			wantStatus: http.StatusOK,
			wantSubstr: "<html>skilldeck</html>",
		},
	}

	staticFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>skilldeck</html>")},
		"app.js":     {Data: []byte("console.log('ok')")},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			server := NewServer(&stubCatalogService{err: testCase.serviceErr}, staticFS)
			httpRequest := httptest.NewRequest(testCase.method, testCase.target, bytes.NewBufferString(testCase.body))
			recorder := httptest.NewRecorder()
			server.ServeHTTP(recorder, httpRequest)

			if recorder.Code != testCase.wantStatus {
				t.Fatalf("expected status %d, got %d (body: %s)", testCase.wantStatus, recorder.Code, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), testCase.wantSubstr) {
				t.Fatalf("expected body to contain %q, got %s", testCase.wantSubstr, recorder.Body.String())
			}
			if strings.HasPrefix(testCase.target, "/api/") {
				var decoded map[string]any
				if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
					t.Fatalf("expected valid JSON response, got error: %v", err)
				}
			}
		})
	}
}

type stubCatalogService struct {
	err error
}

func (s *stubCatalogService) Scan(_ context.Context) (models.CatalogSnapshot, error) {
	if s.err != nil {
		return models.CatalogSnapshot{}, s.err
	}
	return models.CatalogSnapshot{Entities: []models.Entity{}}, nil
}

func (s *stubCatalogService) GetSnapshot(_ context.Context, _ string) (models.CatalogSnapshot, error) {
	if s.err != nil {
		return models.CatalogSnapshot{}, s.err
	}
	return models.CatalogSnapshot{Entities: []models.Entity{}}, nil
}

func (s *stubCatalogService) GetEntityContent(_ context.Context, entityID string) (models.EntityContentDetail, error) {
	if s.err != nil {
		return models.EntityContentDetail{}, s.err
	}
	return models.EntityContentDetail{EntityID: entityID, RawContent: "# Skill"}, nil
}

func (s *stubCatalogService) SetPolicy(_ context.Context, input models.SetPolicyIn) (models.SetPolicyOut, error) {
	if s.err != nil {
		return models.SetPolicyOut{}, s.err
	}
	return models.SetPolicyOut{
		Rule: models.PolicyRule{
			EntityID:    input.EntityID,
			HarnessID:   input.HarnessID,
			DesiredMode: input.Mode,
		},
		BrokenIssues: []models.DoctorIssue{},
	}, nil
}

func (s *stubCatalogService) SetPoliciesBulk(_ context.Context, input models.BulkPolicyIn) (models.BulkPolicyOut, error) {
	if s.err != nil {
		return models.BulkPolicyOut{}, s.err
	}
	return models.BulkPolicyOut{
		UpdatedCount: len(input.Items),
		BrokenIssues: []models.DoctorIssue{},
	}, nil
}

func (s *stubCatalogService) ListProfiles(_ context.Context) ([]models.Profile, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []models.Profile{{ID: "p1", Name: "default"}}, nil
}

func (s *stubCatalogService) CreateProfile(_ context.Context, input models.CreateProfileIn) (models.Profile, error) {
	if s.err != nil {
		return models.Profile{}, s.err
	}
	return models.Profile{ID: "p2", Name: input.Name}, nil
}

func (s *stubCatalogService) ApplyProfile(_ context.Context, _ string) (models.CatalogSnapshot, error) {
	if s.err != nil {
		return models.CatalogSnapshot{}, s.err
	}
	return models.CatalogSnapshot{}, nil
}

func (s *stubCatalogService) DeleteProfile(_ context.Context, _ string) error {
	return s.err
}

func (s *stubCatalogService) GetContextPreview(
	_ context.Context,
	harnessID models.HarnessID,
	projectRoot string,
) (models.ContextPreview, error) {
	if s.err != nil {
		return models.ContextPreview{}, s.err
	}
	return models.ContextPreview{HarnessID: harnessID, ProjectRoot: projectRoot}, nil
}

func (s *stubCatalogService) AnalyzeJev(_ context.Context) (models.JevAnalysisSummary, error) {
	if s.err != nil {
		return models.JevAnalysisSummary{}, s.err
	}
	return models.JevAnalysisSummary{AnalyzedEntities: 2}, nil
}

func (s *stubCatalogService) SaveEdgeOverride(_ context.Context, input models.EdgeOverride) (models.EdgeOverride, error) {
	if s.err != nil {
		return models.EdgeOverride{}, s.err
	}
	return input, nil
}

func (s *stubCatalogService) GetJevSettings(_ context.Context) (models.JevStatus, error) {
	if s.err != nil {
		return models.JevStatus{}, s.err
	}
	return models.JevStatus{Configured: true}, nil
}

func (s *stubCatalogService) UpdateJevSettings(_ context.Context, _ models.JevConfig) (models.JevStatus, error) {
	if s.err != nil {
		return models.JevStatus{}, s.err
	}
	return models.JevStatus{Configured: true}, nil
}

func (s *stubCatalogService) FixDoctorIssue(_ context.Context, _ models.DoctorFixIn) (models.DoctorSummary, error) {
	if s.err != nil {
		return models.DoctorSummary{}, s.err
	}
	return models.DoctorSummary{}, nil
}

func (s *stubCatalogService) ListBackups(_ context.Context) ([]models.BackupRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []models.BackupRecord{{ID: "b1"}}, nil
}

func (s *stubCatalogService) RestoreBackup(_ context.Context, backupID string) (models.RestoreBackupOut, error) {
	if s.err != nil {
		return models.RestoreBackupOut{}, s.err
	}
	return models.RestoreBackupOut{Record: models.BackupRecord{ID: backupID}}, nil
}
