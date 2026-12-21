package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func (u *CatalogUseCase) FixDoctorIssue(ctx context.Context, input models.DoctorFixIn) (models.DoctorSummary, error) {
	if err := ctx.Err(); err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	action, err := models.ParseFixAction(string(input.Action))
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	if err := u.applyDoctorFixLocked(ctx, input, action); err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}

	// The fix is already applied. The rescan runs without the policy mutex: Scan can start
	// a Jev analysis, and holding the lock across it would stall every policy mutation. A
	// failing rescan must not turn that into an error: fall back to the stored catalog.
	if u.dependencies.Scanner != nil {
		if updated, scanErr := u.Scan(ctx); scanErr == nil {
			return updated.DoctorSummary, nil
		}
	}
	updated, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return models.DoctorSummary{}, fmt.Errorf("FixDoctorIssue: %w", err)
	}
	return updated.DoctorSummary, nil
}

// applyDoctorFixLocked finds the issue in the current snapshot and applies the fix under
// the policy mutex: fix actions mutate policies and harness configs.
func (u *CatalogUseCase) applyDoctorFixLocked(ctx context.Context, input models.DoctorFixIn, action models.FixAction) error {
	u.policyMutex.Lock()
	defer u.policyMutex.Unlock()

	snapshot, err := u.buildSnapshot(ctx, "")
	if err != nil {
		return err
	}
	issue, err := findDoctorIssueByID(snapshot.DoctorSummary.Issues, input.IssueID)
	if err != nil {
		return err
	}
	return u.applyDoctorFix(ctx, snapshot, issue, action)
}

func (u *CatalogUseCase) ListBackups(ctx context.Context) ([]models.BackupRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ListBackups: %w", err)
	}
	backups, err := u.dependencies.Store.GetBackups(ctx)
	if err != nil {
		return nil, fmt.Errorf("ListBackups: %w", err)
	}
	return nonNilSlice(backups), nil
}

// RestoreBackup restores a backup. When the original path exists, its current state is
// saved as a pre_restore_backup first and returned next to the restored record.
func (u *CatalogUseCase) RestoreBackup(ctx context.Context, backupID string) (models.RestoreBackupOut, error) {
	if err := ctx.Err(); err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	if u.dependencies.BackupManager == nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", models.ErrInvalidInput)
	}
	backups, err := u.dependencies.Store.GetBackups(ctx)
	if err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	record, err := findBackupByID(backups, backupID)
	if err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}

	preRestore, err := u.createPreRestoreBackup(ctx, record)
	if err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}

	if err := u.dependencies.BackupManager.RestoreBackup(ctx, record); err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	now := time.Now().UTC()
	if err := u.dependencies.Store.MarkBackupRestored(ctx, record.ID, now); err != nil {
		return models.RestoreBackupOut{}, fmt.Errorf("RestoreBackup: %w", err)
	}
	record.RestoredAt = &now

	if u.dependencies.Scanner != nil {
		_, _ = u.Scan(ctx)
	}
	return models.RestoreBackupOut{
		Record:           record,
		PreRestoreBackup: preRestore,
	}, nil
}

// createPreRestoreBackup snapshots the current state of record.OriginalPath. It returns nil
// when the path does not exist, so there is nothing to save.
func (u *CatalogUseCase) createPreRestoreBackup(
	ctx context.Context,
	record models.BackupRecord,
) (*models.BackupRecord, error) {
	if _, err := os.Lstat(record.OriginalPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat %s: %w", record.OriginalPath, err)
	}
	created, err := u.dependencies.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
		IssueKind:  models.IssuePreRestoreBackup,
		Summary:    fmt.Sprintf("State of %s before restore of %s", record.OriginalPath, record.ID),
		TargetPath: record.OriginalPath,
		Meta:       map[string]string{"restoredBackupId": record.ID},
	})
	if err != nil {
		return nil, err
	}
	if err := u.dependencies.Store.SaveBackup(ctx, created); err != nil {
		return nil, err
	}
	return &created, nil
}

func (u *CatalogUseCase) applyDoctorFix(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
	action models.FixAction,
) error {
	switch action {
	case models.FixActionSetManual:
		return u.fixSetManual(ctx, snapshot, issue)
	case models.FixActionEnableDependency:
		return u.fixEnableDependency(ctx, snapshot, issue)
	case models.FixActionRemoveBrokenLink:
		return u.fixRemovePathWithBackup(ctx, issue, "Remove broken symlink")
	case models.FixActionRelinkToCanonical:
		return u.fixRelinkToCanonical(ctx, issue)
	case models.FixActionDedupMount:
		return u.fixRemovePathWithBackup(ctx, issue, "Remove duplicate mount")
	default:
		return fmt.Errorf("applyDoctorFix: %w", models.ErrInvalidInput)
	}
}

func (u *CatalogUseCase) fixSetManual(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
) error {
	entity, err := findEntityByID(snapshot.Entities, issue.EntityID)
	if err != nil {
		return fmt.Errorf("fixSetManual: %w", err)
	}
	items := make([]models.SetPolicyIn, 0)
	for _, descriptor := range snapshot.Harnesses {
		if !harnessSupportsMode(descriptor, entity.Kind, models.VisibilityModeManual) {
			continue
		}
		items = append(items, models.SetPolicyIn{
			EntityID:  entity.ID,
			HarnessID: descriptor.ID,
			Scope:     models.PolicyScopeGlobal,
			Mode:      models.VisibilityModeManual,
		})
	}
	if len(items) == 0 {
		return nil
	}
	_, err = u.setPoliciesBulkLocked(ctx, models.BulkPolicyIn{Items: items})
	if err != nil {
		return fmt.Errorf("fixSetManual: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixEnableDependency(
	ctx context.Context,
	snapshot models.CatalogSnapshot,
	issue models.DoctorIssue,
) error {
	target, err := findEntityBySlug(snapshot.Entities, issue.DependencyName)
	if err != nil {
		return fmt.Errorf("fixEnableDependency: %w", err)
	}
	harnessID := issue.HarnessID
	if harnessID == "" && len(snapshot.Harnesses) > 0 {
		harnessID = snapshot.Harnesses[0].ID
	}
	_, err = u.setPolicyLocked(ctx, models.SetPolicyIn{
		EntityID:  target.ID,
		HarnessID: harnessID,
		Scope:     models.PolicyScopeGlobal,
		Mode:      models.VisibilityModeAuto,
	})
	if err != nil {
		return fmt.Errorf("fixEnableDependency: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixRemovePathWithBackup(
	ctx context.Context,
	issue models.DoctorIssue,
	summary string,
) error {
	if issue.TargetPath == "" {
		return fmt.Errorf("fixRemovePathWithBackup: %w", models.ErrInvalidInput)
	}
	if u.dependencies.BackupManager != nil {
		record, err := u.dependencies.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
			IssueKind:  issue.Kind,
			Summary:    summary,
			TargetPath: issue.TargetPath,
			Meta:       map[string]string{"issueID": issue.ID},
		})
		if err != nil {
			return fmt.Errorf("fixRemovePathWithBackup: %w", err)
		}
		if err := u.dependencies.Store.SaveBackup(ctx, record); err != nil {
			return fmt.Errorf("fixRemovePathWithBackup: %w", err)
		}
	}
	if err := os.Remove(issue.TargetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("fixRemovePathWithBackup: %w", err)
	}
	return nil
}

func (u *CatalogUseCase) fixRelinkToCanonical(ctx context.Context, issue models.DoctorIssue) error {
	if issue.TargetPath == "" || issue.CanonicalPath == "" {
		return fmt.Errorf("fixRelinkToCanonical: %w", models.ErrInvalidInput)
	}
	targetPath := filepath.Clean(issue.TargetPath)
	canonicalPath := filepath.Clean(issue.CanonicalPath)
	if filepath.Base(targetPath) == "SKILL.md" && filepath.Base(canonicalPath) == "SKILL.md" {
		targetPath = filepath.Dir(targetPath)
		canonicalPath = filepath.Dir(canonicalPath)
	}
	if targetPath == canonicalPath {
		return fmt.Errorf("fixRelinkToCanonical: %w", models.ErrInvalidInput)
	}
	if u.dependencies.BackupManager != nil {
		record, err := u.dependencies.BackupManager.CreateBackup(ctx, harnesses.CreateBackupParams{
			IssueKind:  issue.Kind,
			Summary:    "Relink split-brain copy to canonical",
			TargetPath: targetPath,
			Meta:       map[string]string{"canonicalPath": canonicalPath},
		})
		if err != nil {
			return fmt.Errorf("fixRelinkToCanonical: %w", err)
		}
		if err := u.dependencies.Store.SaveBackup(ctx, record); err != nil {
			return fmt.Errorf("fixRelinkToCanonical: %w", err)
		}
	}
	if err := os.RemoveAll(targetPath); err != nil {
		return fmt.Errorf("fixRelinkToCanonical: %w", err)
	}
	if err := os.Symlink(canonicalPath, targetPath); err != nil {
		return fmt.Errorf("fixRelinkToCanonical: %w", err)
	}
	return nil
}

func findDoctorIssueByID(issues []models.DoctorIssue, issueID string) (models.DoctorIssue, error) {
	for _, issue := range issues {
		if issue.ID == issueID {
			return issue, nil
		}
	}
	return models.DoctorIssue{}, fmt.Errorf("findDoctorIssueByID: %w: %s", models.ErrNotFound, issueID)
}

func findBackupByID(backups []models.BackupRecord, backupID string) (models.BackupRecord, error) {
	for _, record := range backups {
		if record.ID == backupID {
			return record, nil
		}
	}
	return models.BackupRecord{}, fmt.Errorf("findBackupByID: %w: %s", models.ErrNotFound, backupID)
}

func enrichSplitBrainDiffs(summary *models.DoctorSummary) {
	for index := range summary.Issues {
		issue := &summary.Issues[index]
		if issue.Kind != models.IssueSplitBrainDrift || issue.UnifiedDiff != "" {
			continue
		}
		canonicalBytes, canonicalErr := os.ReadFile(issue.CanonicalPath)
		targetPath := issue.TargetPath
		if info, statErr := os.Stat(targetPath); statErr == nil && info.IsDir() {
			targetPath = filepath.Join(targetPath, "SKILL.md")
		}
		targetBytes, targetErr := os.ReadFile(targetPath)
		if canonicalErr == nil && targetErr == nil {
			issue.UnifiedDiff = domain.UnifiedLineDiff(
				issue.CanonicalPath,
				string(canonicalBytes),
				targetPath,
				string(targetBytes),
			)
		}
	}
}
