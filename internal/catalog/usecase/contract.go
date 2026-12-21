package usecase

import (
	"context"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
)

type CatalogStore interface {
	ReplaceCatalogSnapshot(ctx context.Context, params sqlite.ReplaceCatalogParams) error
	LoadCatalog(ctx context.Context) (sqlite.CatalogData, error)
	UpsertJevEntityResult(ctx context.Context, params sqlite.UpsertJevEntityResultParams) error
	GetSessionFiles(ctx context.Context) (map[string]models.SessionFileRecord, error)
	SaveSessionFiles(ctx context.Context, records []models.SessionFileRecord) error
	GetPolicies(ctx context.Context) ([]models.PolicyRule, error)
	SavePolicy(ctx context.Context, rule models.PolicyRule) error
	SavePoliciesBulk(ctx context.Context, rules []models.PolicyRule) error
	ReplacePolicies(ctx context.Context, selection sqlite.PolicySelection, rules []models.PolicyRule) ([]models.PolicyRule, error)
	GetEdgeOverrides(ctx context.Context) ([]models.EdgeOverride, error)
	SaveEdgeOverride(ctx context.Context, override models.EdgeOverride) error
	GetProfiles(ctx context.Context) ([]models.Profile, error)
	SaveProfile(ctx context.Context, profile models.Profile) error
	DeleteProfile(ctx context.Context, profileID string) error
	GetBackups(ctx context.Context) ([]models.BackupRecord, error)
	SaveBackup(ctx context.Context, record models.BackupRecord) error
	MarkBackupRestored(ctx context.Context, backupID string, restoredAt time.Time) error
	GetJevCache(ctx context.Context, contentSHA256, catalogHash string) (*models.JevCacheEntry, error)
	SaveJevCache(ctx context.Context, entry models.JevCacheEntry) error
	CountJevCache(ctx context.Context) (sqlite.JevCacheStats, error)
	ReplaceJevCollisions(ctx context.Context, records []models.JevCollisionRecord) error
	GetJevCollisions(ctx context.Context) ([]models.JevCollisionRecord, error)
}

type CatalogScanner interface {
	Scan(ctx context.Context) (scanner.ScanResult, error)
}

type SessionScanner interface {
	IndexSessions(
		ctx context.Context,
		cached map[string]models.SessionFileRecord,
		since time.Time,
	) (scanner.IndexSessionsResult, error)
}

type JevAnalyzer interface {
	AnalyzeEntitiesBatch(
		ctx context.Context,
		config models.JevConfig,
		inputs []jev.EntityAnalysisInput,
	) ([]jev.EntityAnalysisResult, error)
	AnalyzeCollisions(
		ctx context.Context,
		config models.JevConfig,
		autoSkills []models.Entity,
	) (jev.CollisionAnalysisResult, error)
}

type JevConfigStore interface {
	LoadConfig(ctx context.Context, configPath string) (models.JevConfig, error)
	SaveConfig(ctx context.Context, configPath string, config models.JevConfig) error
}

type BackupService interface {
	CreateBackup(ctx context.Context, params harnesses.CreateBackupParams) (models.BackupRecord, error)
	RestoreBackup(ctx context.Context, record models.BackupRecord) error
}

type Dependencies struct {
	Store          CatalogStore
	Scanner        CatalogScanner
	SessionIndexer SessionScanner
	Registry       *harnesses.Registry
	JevClient      JevAnalyzer
	ConfigStore    JevConfigStore
	BackupManager  BackupService
	ConfigPath     string
	ProjectionRoot string
	HomeDir        string
}
