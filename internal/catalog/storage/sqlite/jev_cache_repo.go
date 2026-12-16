package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type JevCacheStats struct {
	Count          int
	LastAnalyzedAt *time.Time
}

func (store *Store) GetJevCache(ctx context.Context, contentSHA256, catalogHash string) (*models.JevCacheEntry, error) {
	row := store.db.QueryRowContext(
		ctx,
		`SELECT content_sha256, catalog_hash, model, response_json, analyzed_at
		 FROM jev_cache WHERE content_sha256 = ? AND catalog_hash = ?`,
		contentSHA256,
		catalogHash,
	)

	var entry models.JevCacheEntry
	var analyzedAtRaw string
	err := row.Scan(&entry.ContentSHA256, &entry.CatalogHash, &entry.Model, &entry.ResponseJSON, &analyzedAtRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetJevCache: %w", err)
	}
	if analyzedAtRaw != "" {
		parsed, parseErr := time.Parse(time.RFC3339Nano, analyzedAtRaw)
		if parseErr != nil {
			return nil, fmt.Errorf("GetJevCache: parse analyzed_at: %w", parseErr)
		}
		entry.AnalyzedAt = parsed
	}
	return &entry, nil
}

func (store *Store) SaveJevCache(ctx context.Context, entry models.JevCacheEntry) error {
	analyzedAt := entry.AnalyzedAt
	if analyzedAt.IsZero() {
		analyzedAt = time.Now().UTC()
	}
	_, err := store.db.ExecContext(
		ctx,
		`INSERT INTO jev_cache (content_sha256, catalog_hash, model, response_json, analyzed_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(content_sha256, catalog_hash) DO UPDATE SET
		   model = excluded.model,
		   response_json = excluded.response_json,
		   analyzed_at = excluded.analyzed_at`,
		entry.ContentSHA256,
		entry.CatalogHash,
		entry.Model,
		entry.ResponseJSON,
		analyzedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("SaveJevCache: %w", err)
	}
	return nil
}

func (store *Store) CountJevCache(ctx context.Context) (JevCacheStats, error) {
	var total int
	var maxAnalyzed sql.NullString
	err := store.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*), MAX(analyzed_at) FROM jev_cache`,
	).Scan(&total, &maxAnalyzed)
	if err != nil {
		return JevCacheStats{}, fmt.Errorf("CountJevCache: %w", err)
	}
	if !maxAnalyzed.Valid || maxAnalyzed.String == "" {
		return JevCacheStats{Count: total}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, maxAnalyzed.String)
	if err != nil {
		return JevCacheStats{}, fmt.Errorf("CountJevCache: parse analyzed_at: %w", err)
	}
	return JevCacheStats{
		Count:          total,
		LastAnalyzedAt: &parsed,
	}, nil
}

func (store *Store) ReplaceJevCollisions(ctx context.Context, records []models.JevCollisionRecord) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ReplaceJevCollisions: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `DELETE FROM jev_collisions`); err != nil {
		return fmt.Errorf("ReplaceJevCollisions: delete: %w", err)
	}

	for _, record := range records {
		analyzedAt := record.AnalyzedAt
		if analyzedAt.IsZero() {
			analyzedAt = time.Now().UTC()
		}
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO jev_collisions (pair_key, entity_a_id, entity_b_id, probability, analyzed_at)
			 VALUES (?, ?, ?, ?, ?)`,
			record.PairKey,
			record.EntityAID,
			record.EntityBID,
			record.Probability,
			analyzedAt.UTC().Format(time.RFC3339Nano),
		)
		if err != nil {
			return fmt.Errorf("ReplaceJevCollisions: insert %s: %w", record.PairKey, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ReplaceJevCollisions: commit: %w", err)
	}
	return nil
}

func (store *Store) GetJevCollisions(ctx context.Context) ([]models.JevCollisionRecord, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT pair_key, entity_a_id, entity_b_id, probability, analyzed_at
		 FROM jev_collisions ORDER BY probability DESC, pair_key`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetJevCollisions: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var records []models.JevCollisionRecord
	for rows.Next() {
		var record models.JevCollisionRecord
		var analyzedAtRaw string
		if err := rows.Scan(&record.PairKey, &record.EntityAID, &record.EntityBID, &record.Probability, &analyzedAtRaw); err != nil {
			return nil, fmt.Errorf("GetJevCollisions: scan: %w", err)
		}
		if analyzedAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, analyzedAtRaw)
			if err != nil {
				return nil, fmt.Errorf("GetJevCollisions: parse analyzed_at: %w", err)
			}
			record.AnalyzedAt = parsed
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetJevCollisions: rows: %w", err)
	}
	return records, nil
}
