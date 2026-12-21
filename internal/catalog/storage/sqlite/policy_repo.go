package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func (store *Store) GetPolicies(ctx context.Context) ([]models.PolicyRule, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT entity_id, harness_id, scope, project_root, desired_mode, updated_at
		 FROM policies ORDER BY entity_id, harness_id, scope, project_root`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetPolicies: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var rules []models.PolicyRule
	for rows.Next() {
		var rule models.PolicyRule
		var harnessID, scope, desiredMode, updatedAtRaw string
		if err := rows.Scan(&rule.EntityID, &harnessID, &scope, &rule.ProjectRoot, &desiredMode, &updatedAtRaw); err != nil {
			return nil, fmt.Errorf("GetPolicies: scan: %w", err)
		}
		rule.HarnessID = models.HarnessID(harnessID)
		rule.Scope = models.PolicyScope(scope)
		rule.DesiredMode = models.VisibilityMode(desiredMode)
		if updatedAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, updatedAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetPolicies: parse updated_at: %w", err)
			}
			rule.UpdatedAt = parsed
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetPolicies: rows: %w", err)
	}
	return rules, nil
}

func (store *Store) SavePolicy(ctx context.Context, rule models.PolicyRule) error {
	updatedAt := rule.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	_, err := store.db.ExecContext(
		ctx,
		`INSERT INTO policies (entity_id, harness_id, scope, project_root, desired_mode, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(entity_id, harness_id, scope, project_root) DO UPDATE SET
		   desired_mode = excluded.desired_mode,
		   updated_at = excluded.updated_at`,
		rule.EntityID,
		string(rule.HarnessID),
		string(rule.Scope),
		rule.ProjectRoot,
		string(rule.DesiredMode),
		updatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("SavePolicy: %w", err)
	}
	return nil
}

func (store *Store) SavePoliciesBulk(ctx context.Context, rules []models.PolicyRule) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("SavePoliciesBulk: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, rule := range rules {
		updatedAt := rule.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = time.Now().UTC()
		}
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO policies (entity_id, harness_id, scope, project_root, desired_mode, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)
			 ON CONFLICT(entity_id, harness_id, scope, project_root) DO UPDATE SET
			   desired_mode = excluded.desired_mode,
			   updated_at = excluded.updated_at`,
			rule.EntityID,
			string(rule.HarnessID),
			string(rule.Scope),
			rule.ProjectRoot,
			string(rule.DesiredMode),
			updatedAt.UTC().Format(time.RFC3339Nano),
		)
		if err != nil {
			return fmt.Errorf("SavePoliciesBulk: upsert: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("SavePoliciesBulk: commit: %w", err)
	}
	return nil
}

// PolicySelection selects policy rules to delete. All deletes every rule. Otherwise Scope is
// required; ProjectRoot further narrows a project-scope selection.
type PolicySelection struct {
	All         bool
	Scope       models.PolicyScope
	ProjectRoot string
}

// ReplacePolicies atomically replaces the rules matched by selection with rules: the
// selected rules are deleted and the replacements upserted in one transaction, so the store
// never misses the rules a profile replaced. It returns the rules that were removed so a
// failed caller can put them back.
func (store *Store) ReplacePolicies(ctx context.Context, selection PolicySelection, rules []models.PolicyRule) ([]models.PolicyRule, error) {
	query := "SELECT entity_id, harness_id, scope, project_root, desired_mode FROM policies"
	deleteQuery := "DELETE FROM policies"
	args := make([]any, 0, 2)
	if !selection.All {
		if _, err := models.ParsePolicyScope(string(selection.Scope)); err != nil {
			return nil, fmt.Errorf("ReplacePolicies: %w", err)
		}
		where := " WHERE scope = ?"
		args = append(args, string(selection.Scope))
		if selection.Scope == models.PolicyScopeProject && selection.ProjectRoot != "" {
			where += " AND project_root = ?"
			args = append(args, selection.ProjectRoot)
		}
		query += where
		deleteQuery += where
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("ReplacePolicies: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	removed := make([]models.PolicyRule, 0)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("ReplacePolicies: select: %w", err)
	}
	for rows.Next() {
		var rule models.PolicyRule
		var harnessID, scope, desiredMode string
		if err := rows.Scan(&rule.EntityID, &harnessID, &scope, &rule.ProjectRoot, &desiredMode); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("ReplacePolicies: scan: %w", err)
		}
		rule.HarnessID = models.HarnessID(harnessID)
		rule.Scope = models.PolicyScope(scope)
		rule.DesiredMode = models.VisibilityMode(desiredMode)
		removed = append(removed, rule)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("ReplacePolicies: rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("ReplacePolicies: close rows: %w", err)
	}

	if _, err := tx.ExecContext(ctx, deleteQuery, args...); err != nil {
		return nil, fmt.Errorf("ReplacePolicies: delete: %w", err)
	}
	for _, rule := range rules {
		updatedAt := rule.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = time.Now().UTC()
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO policies (entity_id, harness_id, scope, project_root, desired_mode, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)
			 ON CONFLICT(entity_id, harness_id, scope, project_root) DO UPDATE SET
			   desired_mode = excluded.desired_mode,
			   updated_at = excluded.updated_at`,
			rule.EntityID,
			string(rule.HarnessID),
			string(rule.Scope),
			rule.ProjectRoot,
			string(rule.DesiredMode),
			updatedAt.UTC().Format(time.RFC3339Nano),
		); err != nil {
			return nil, fmt.Errorf("ReplacePolicies: upsert: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("ReplacePolicies: commit: %w", err)
	}
	return removed, nil
}

func (store *Store) GetEdgeOverrides(ctx context.Context) ([]models.EdgeOverride, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT from_entity_id, target_slug, edge_kind, verdict, updated_at
		 FROM edge_overrides ORDER BY from_entity_id, target_slug, edge_kind`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetEdgeOverrides: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var overrides []models.EdgeOverride
	for rows.Next() {
		var override models.EdgeOverride
		var edgeKind, verdict, updatedAtRaw string
		if err := rows.Scan(&override.FromEntityID, &override.TargetSlug, &edgeKind, &verdict, &updatedAtRaw); err != nil {
			return nil, fmt.Errorf("GetEdgeOverrides: scan: %w", err)
		}
		override.EdgeKind = models.EdgeKind(edgeKind)
		override.Verdict = models.EdgeVerdict(verdict)
		if updatedAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, updatedAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetEdgeOverrides: parse updated_at: %w", err)
			}
			override.UpdatedAt = parsed
		}
		overrides = append(overrides, override)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetEdgeOverrides: rows: %w", err)
	}
	return overrides, nil
}

func (store *Store) SaveEdgeOverride(ctx context.Context, override models.EdgeOverride) error {
	updatedAt := override.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	_, err := store.db.ExecContext(
		ctx,
		`INSERT INTO edge_overrides (from_entity_id, target_slug, edge_kind, verdict, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(from_entity_id, target_slug, edge_kind) DO UPDATE SET
		   verdict = excluded.verdict,
		   updated_at = excluded.updated_at`,
		override.FromEntityID,
		override.TargetSlug,
		string(override.EdgeKind),
		string(override.Verdict),
		updatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("SaveEdgeOverride: %w", err)
	}
	return nil
}

func (store *Store) GetProfiles(ctx context.Context) ([]models.Profile, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, name, description, entries_json, created_at, updated_at FROM profiles ORDER BY name, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetProfiles: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var profiles []models.Profile
	for rows.Next() {
		var profile models.Profile
		var entriesJSON, createdAtRaw, updatedAtRaw string
		if err := rows.Scan(&profile.ID, &profile.Name, &profile.Description, &entriesJSON, &createdAtRaw, &updatedAtRaw); err != nil {
			return nil, fmt.Errorf("GetProfiles: scan: %w", err)
		}
		if entriesJSON != "" {
			if err := json.Unmarshal([]byte(entriesJSON), &profile.Entries); err != nil {
				return nil, fmt.Errorf("GetProfiles: unmarshal entries: %w", err)
			}
		}
		if createdAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, createdAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetProfiles: parse created_at: %w", err)
			}
			profile.CreatedAt = parsed
		}
		if updatedAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, updatedAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetProfiles: parse updated_at: %w", err)
			}
			profile.UpdatedAt = parsed
		}
		profiles = append(profiles, profile)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetProfiles: rows: %w", err)
	}
	return profiles, nil
}

func (store *Store) SaveProfile(ctx context.Context, profile models.Profile) error {
	entriesBytes, err := json.Marshal(profile.Entries)
	if err != nil {
		return fmt.Errorf("SaveProfile: marshal entries: %w", err)
	}
	now := time.Now().UTC()
	createdAt := profile.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := profile.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}

	_, err = store.db.ExecContext(
		ctx,
		`INSERT INTO profiles (id, name, description, entries_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   name = excluded.name,
		   description = excluded.description,
		   entries_json = excluded.entries_json,
		   updated_at = excluded.updated_at`,
		profile.ID,
		profile.Name,
		profile.Description,
		string(entriesBytes),
		createdAt.UTC().Format(time.RFC3339Nano),
		updatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("SaveProfile: %w", err)
	}
	return nil
}

func (store *Store) DeleteProfile(ctx context.Context, profileID string) error {
	_, err := store.db.ExecContext(ctx, `DELETE FROM profiles WHERE id = ?`, profileID)
	if err != nil {
		return fmt.Errorf("DeleteProfile: %w", err)
	}
	return nil
}

func (store *Store) GetBackups(ctx context.Context) ([]models.BackupRecord, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, issue_kind, summary, original_path, backup_dir, restore_meta_json, created_at, restored_at
		 FROM backups ORDER BY created_at DESC, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetBackups: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var records []models.BackupRecord
	for rows.Next() {
		var record models.BackupRecord
		var issueKind, restoreMetaJSON, createdAtRaw string
		var restoredAtRaw sql.NullString
		err := rows.Scan(
			&record.ID, &issueKind, &record.Summary, &record.OriginalPath,
			&record.BackupDir, &restoreMetaJSON, &createdAtRaw, &restoredAtRaw,
		)
		if err != nil {
			return nil, fmt.Errorf("GetBackups: scan: %w", err)
		}
		record.IssueKind = models.IssueKind(issueKind)
		if restoreMetaJSON != "" {
			if err := json.Unmarshal([]byte(restoreMetaJSON), &record.RestoreMeta); err != nil {
				return nil, fmt.Errorf("GetBackups: unmarshal restore_meta: %w", err)
			}
		}
		if createdAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, createdAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetBackups: parse created_at: %w", err)
			}
			record.CreatedAt = parsed
		}
		if restoredAtRaw.Valid && restoredAtRaw.String != "" {
			parsed, err := time.Parse(time.RFC3339Nano, restoredAtRaw.String)
			if err != nil {
				return nil, fmt.Errorf("GetBackups: parse restored_at: %w", err)
			}
			record.RestoredAt = &parsed
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetBackups: rows: %w", err)
	}
	return records, nil
}

func (store *Store) SaveBackup(ctx context.Context, record models.BackupRecord) error {
	metaBytes, err := json.Marshal(record.RestoreMeta)
	if err != nil {
		return fmt.Errorf("SaveBackup: marshal restore_meta: %w", err)
	}
	createdAt := record.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	var restoredAt sql.NullString
	if record.RestoredAt != nil {
		restoredAt = sql.NullString{String: record.RestoredAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}

	_, err = store.db.ExecContext(
		ctx,
		`INSERT INTO backups (id, issue_kind, summary, original_path, backup_dir, restore_meta_json, created_at, restored_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   issue_kind = excluded.issue_kind,
		   summary = excluded.summary,
		   original_path = excluded.original_path,
		   backup_dir = excluded.backup_dir,
		   restore_meta_json = excluded.restore_meta_json,
		   restored_at = excluded.restored_at`,
		record.ID,
		string(record.IssueKind),
		record.Summary,
		record.OriginalPath,
		record.BackupDir,
		string(metaBytes),
		createdAt.UTC().Format(time.RFC3339Nano),
		restoredAt,
	)
	if err != nil {
		return fmt.Errorf("SaveBackup: %w", err)
	}
	return nil
}

func (store *Store) MarkBackupRestored(ctx context.Context, backupID string, restoredAt time.Time) error {
	_, err := store.db.ExecContext(
		ctx,
		`UPDATE backups SET restored_at = ? WHERE id = ?`,
		restoredAt.UTC().Format(time.RFC3339Nano),
		backupID,
	)
	if err != nil {
		return fmt.Errorf("MarkBackupRestored: %w", err)
	}
	return nil
}
