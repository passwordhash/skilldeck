package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

const maxRequestBodyBytes = 2 << 20

type Server struct {
	service  CatalogService
	staticFS fs.FS
	mux      *http.ServeMux
}

func NewServer(service CatalogService, staticFS fs.FS) *Server {
	server := &Server{
		service:  service,
		staticFS: staticFS,
		mux:      http.NewServeMux(),
	}
	server.registerRoutes()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/v1/snapshot", s.handleGetSnapshot)
	s.mux.HandleFunc("POST /api/v1/scan", s.handleScan)
	s.mux.HandleFunc("GET /api/v1/entities/{id}/content", s.handleGetEntityContent)
	s.mux.HandleFunc("POST /api/v1/policies", s.handleSetPolicy)
	s.mux.HandleFunc("POST /api/v1/policies/bulk", s.handleSetPoliciesBulk)
	s.mux.HandleFunc("GET /api/v1/profiles", s.handleListProfiles)
	s.mux.HandleFunc("POST /api/v1/profiles", s.handleCreateProfile)
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/apply", s.handleApplyProfile)
	s.mux.HandleFunc("DELETE /api/v1/profiles/{id}", s.handleDeleteProfile)
	s.mux.HandleFunc("GET /api/v1/context-preview", s.handleGetContextPreview)
	s.mux.HandleFunc("POST /api/v1/jev/analyze", s.handleAnalyzeJev)
	s.mux.HandleFunc("POST /api/v1/edges/override", s.handleSaveEdgeOverride)
	s.mux.HandleFunc("GET /api/v1/jev/settings", s.handleGetJevSettings)
	s.mux.HandleFunc("PUT /api/v1/jev/settings", s.handleUpdateJevSettings)
	s.mux.HandleFunc("POST /api/v1/doctor/fix", s.handleFixDoctorIssue)
	s.mux.HandleFunc("GET /api/v1/backups", s.handleListBackups)
	s.mux.HandleFunc("POST /api/v1/backups/{id}/restore", s.handleRestoreBackup)
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	projectRoot := r.URL.Query().Get("project")
	snapshot, err := s.service.GetSnapshot(r.Context(), projectRoot)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.service.Scan(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleGetEntityContent(w http.ResponseWriter, r *http.Request) {
	entityID := strings.TrimSpace(r.PathValue("id"))
	if entityID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid entity id")
		return
	}
	detail, err := s.service.GetEntityContent(r.Context(), entityID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleSetPolicy(w http.ResponseWriter, r *http.Request) {
	var input models.SetPolicyIn
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	out, err := s.service.SetPolicy(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSetPoliciesBulk(w http.ResponseWriter, r *http.Request) {
	var input models.BulkPolicyIn
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	result, err := s.service.SetPoliciesBulk(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	brokenIssues := result.BrokenIssues
	if brokenIssues == nil {
		brokenIssues = []models.DoctorIssue{}
	}
	writeJSON(w, http.StatusOK, bulkPolicyResponse{
		UpdatedCount: result.UpdatedCount,
		BrokenIssues: brokenIssues,
	})
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.ListProfiles(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if items == nil {
		items = []models.Profile{}
	}
	writeJSON(w, http.StatusOK, profilesResponse{Items: items})
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var input models.CreateProfileIn
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	profile, err := s.service.CreateProfile(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, profile)
}

func (s *Server) handleApplyProfile(w http.ResponseWriter, r *http.Request) {
	profileID := r.PathValue("id")
	snapshot, err := s.service.ApplyProfile(r.Context(), profileID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	profileID := r.PathValue("id")
	if err := s.service.DeleteProfile(r.Context(), profileID); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deleteProfileResponse{DeletedID: profileID})
}

func (s *Server) handleGetContextPreview(w http.ResponseWriter, r *http.Request) {
	harnessID := models.HarnessID(strings.TrimSpace(r.URL.Query().Get("harness")))
	if harnessID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "harness query parameter is required")
		return
	}
	projectRoot := r.URL.Query().Get("project")
	preview, err := s.service.GetContextPreview(r.Context(), harnessID, projectRoot)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleAnalyzeJev(w http.ResponseWriter, r *http.Request) {
	summary, err := s.service.AnalyzeJev(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleSaveEdgeOverride(w http.ResponseWriter, r *http.Request) {
	var input models.EdgeOverride
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	saved, err := s.service.SaveEdgeOverride(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetJevSettings(w http.ResponseWriter, r *http.Request) {
	status, err := s.service.GetJevSettings(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleUpdateJevSettings(w http.ResponseWriter, r *http.Request) {
	var input models.JevConfig
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	status, err := s.service.UpdateJevSettings(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleFixDoctorIssue(w http.ResponseWriter, r *http.Request) {
	var input models.DoctorFixIn
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	summary, err := s.service.FixDoctorIssue(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doctorFixResponse{DoctorSummary: summary})
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.ListBackups(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if items == nil {
		items = []models.BackupRecord{}
	}
	writeJSON(w, http.StatusOK, backupsResponse{Items: items})
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	backupID := r.PathValue("id")
	result, err := s.service.RestoreBackup(r.Context(), backupID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if result.PreRestoreBackup == nil {
		writeJSON(w, http.StatusOK, struct {
			Record           models.BackupRecord  `json:"record"`
			PreRestoreBackup *models.BackupRecord `json:"preRestoreBackup"`
		}{Record: result.Record})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "not_found", "api endpoint not found")
		return
	}
	if s.staticFS == nil {
		writeError(w, http.StatusNotFound, "not_found", "static assets unavailable")
		return
	}

	cleaned := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleaned != "" && cleaned != "index.html" {
		if info, err := fs.Stat(s.staticFS, cleaned); err == nil && !info.IsDir() {
			http.FileServer(http.FS(s.staticFS)).ServeHTTP(w, r)
			return
		}
		if cleaned == "assets" || strings.HasPrefix(cleaned, "assets/") || path.Ext(cleaned) != "" {
			http.NotFound(w, r)
			return
		}
	}

	indexBytes, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "index.html not found")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	limitedBody := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(limitedBody)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, statusCode int, code, message string) {
	writeJSON(w, statusCode, errorEnvelope{
		Error: errorDetail{
			Code:    code,
			Message: message,
		},
	})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, models.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, models.ErrInvalidInput), errors.Is(err, models.ErrUnsupportedMode):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, models.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, models.ErrJevNotConfigured):
		writeError(w, http.StatusUnprocessableEntity, "jev_not_configured", err.Error())
	case errors.Is(err, models.ErrJevUpstream):
		log.Printf("httpapi: %v", err)
		writeError(w, http.StatusBadGateway, "jev_upstream", err.Error())
	default:
		log.Printf("httpapi: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
