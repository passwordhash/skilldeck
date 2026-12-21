package httpapi

import (
	"context"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type CatalogService interface {
	Scan(ctx context.Context) (models.CatalogSnapshot, error)
	GetSnapshot(ctx context.Context, projectRoot string) (models.CatalogSnapshot, error)
	GetEntityContent(ctx context.Context, entityID string) (models.EntityContentDetail, error)
	SetPolicy(ctx context.Context, input models.SetPolicyIn) (models.SetPolicyOut, error)
	SetPoliciesBulk(ctx context.Context, input models.BulkPolicyIn) (models.BulkPolicyOut, error)
	ListProfiles(ctx context.Context) ([]models.Profile, error)
	CreateProfile(ctx context.Context, input models.CreateProfileIn) (models.Profile, error)
	ApplyProfile(ctx context.Context, profileID string) (models.CatalogSnapshot, error)
	DeleteProfile(ctx context.Context, profileID string) error
	GetContextPreview(ctx context.Context, harnessID models.HarnessID, projectRoot string) (models.ContextPreview, error)
	AnalyzeJev(ctx context.Context) (models.JevAnalysisSummary, error)
	SaveEdgeOverride(ctx context.Context, input models.EdgeOverride) (models.EdgeOverride, error)
	GetJevSettings(ctx context.Context) (models.JevStatus, error)
	UpdateJevSettings(ctx context.Context, config models.JevConfig) (models.JevStatus, error)
	FixDoctorIssue(ctx context.Context, input models.DoctorFixIn) (models.DoctorSummary, error)
	ListBackups(ctx context.Context) ([]models.BackupRecord, error)
	RestoreBackup(ctx context.Context, backupID string) (models.RestoreBackupOut, error)
}
