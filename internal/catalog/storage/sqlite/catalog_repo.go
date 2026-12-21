package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type ReplaceCatalogParams struct {
	Sources  []models.SourceRoot
	Entities []models.Entity
	Mounts   []models.MountInstance
	ASTEdges []models.GraphEdge
}

type CatalogData struct {
	Sources  []models.SourceRoot
	Entities []models.Entity
	Mounts   []models.MountInstance
	Edges    []models.GraphEdge
}

type UpsertJevEntityResultParams struct {
	EntityID     string
	SourceSHA256 string
	DomainTag    string
	ManualProb   float64
	JevEdges     []models.GraphEdge
}

type existingEntityJevMeta struct {
	contentSHA256       string
	domainTag           string
	manualRecommendProb float64
}

func (store *Store) ReplaceCatalogSnapshot(ctx context.Context, params ReplaceCatalogParams) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ReplaceCatalogSnapshot: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	existingMeta, err := loadExistingEntityJevMeta(ctx, tx)
	if err != nil {
		return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
	}

	existingJevEdges, err := loadExistingJevEdges(ctx, tx)
	if err != nil {
		return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
	}

	clearStatements := []string{
		"DELETE FROM edges",
		"DELETE FROM entity_mounts",
		"DELETE FROM entities",
		"DELETE FROM sources",
	}
	for _, statement := range clearStatements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: %s: %w", statement, err)
		}
	}

	for _, source := range params.Sources {
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO sources (id, kind, root_path, label, git_common_dir, is_read_only, enabled)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			source.ID,
			string(source.Kind),
			source.RootPath,
			source.Label,
			source.GitCommonDir,
			boolToInt(source.IsReadOnly),
			boolToInt(source.Enabled),
		)
		if err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: insert source %s: %w", source.ID, err)
		}
	}

	entitySHA := make(map[string]string, len(params.Entities))
	for _, entity := range params.Entities {
		if previous, ok := existingMeta[entity.ID]; ok && previous.contentSHA256 == entity.ContentSHA256 {
			if entity.DomainTag == "" {
				entity.DomainTag = previous.domainTag
			}
			if entity.ManualRecommendProb == 0 {
				entity.ManualRecommendProb = previous.manualRecommendProb
			}
		}
		entitySHA[entity.ID] = entity.ContentSHA256

		if err := insertEntityRow(ctx, tx, entity); err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
		}
	}

	for _, mount := range params.Mounts {
		if strings.TrimSpace(mount.EntityID) == "" {
			continue
		}
		if err := insertMountRow(ctx, tx, mount); err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
		}
	}

	for _, edge := range params.ASTEdges {
		edge.Origin = models.EdgeOriginAST
		if err := insertEdgeRow(ctx, tx, edge); err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
		}
	}

	for _, jevEdge := range existingJevEdges {
		currentSHA, exists := entitySHA[jevEdge.FromEntityID]
		if !exists || currentSHA != jevEdge.SourceSHA256 {
			continue
		}
		if err := insertEdgeRow(ctx, tx, jevEdge); err != nil {
			return fmt.Errorf("ReplaceCatalogSnapshot: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ReplaceCatalogSnapshot: commit: %w", err)
	}
	return nil
}

func (store *Store) LoadCatalog(ctx context.Context) (CatalogData, error) {
	var data CatalogData

	sources, err := store.loadSources(ctx)
	if err != nil {
		return CatalogData{}, fmt.Errorf("LoadCatalog: %w", err)
	}
	data.Sources = sources

	entities, err := store.loadEntities(ctx)
	if err != nil {
		return CatalogData{}, fmt.Errorf("LoadCatalog: %w", err)
	}

	mounts, err := store.loadMounts(ctx)
	if err != nil {
		return CatalogData{}, fmt.Errorf("LoadCatalog: %w", err)
	}
	data.Mounts = mounts

	mountsByEntity := make(map[string][]models.MountInstance, len(entities))
	for _, mount := range mounts {
		mountsByEntity[mount.EntityID] = append(mountsByEntity[mount.EntityID], mount)
	}
	for index := range entities {
		entities[index].Mounts = mountsByEntity[entities[index].ID]
	}
	data.Entities = entities

	edges, err := store.loadEdges(ctx)
	if err != nil {
		return CatalogData{}, fmt.Errorf("LoadCatalog: %w", err)
	}
	data.Edges = edges

	return data, nil
}

func (store *Store) UpsertJevEntityResult(ctx context.Context, params UpsertJevEntityResultParams) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("UpsertJevEntityResult: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	_, err = tx.ExecContext(
		ctx,
		`UPDATE entities SET domain_tag = ?, manual_recommend_prob = ? WHERE id = ?`,
		params.DomainTag,
		params.ManualProb,
		params.EntityID,
	)
	if err != nil {
		return fmt.Errorf("UpsertJevEntityResult: update entity %s: %w", params.EntityID, err)
	}

	_, err = tx.ExecContext(
		ctx,
		`DELETE FROM edges WHERE from_entity_id = ? AND origin = ?`,
		params.EntityID,
		string(models.EdgeOriginJev),
	)
	if err != nil {
		return fmt.Errorf("UpsertJevEntityResult: delete jev edges: %w", err)
	}

	for _, edge := range params.JevEdges {
		edge.FromEntityID = params.EntityID
		edge.Origin = models.EdgeOriginJev
		if edge.SourceSHA256 == "" {
			edge.SourceSHA256 = params.SourceSHA256
		}
		if err := insertEdgeRow(ctx, tx, edge); err != nil {
			return fmt.Errorf("UpsertJevEntityResult: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("UpsertJevEntityResult: commit: %w", err)
	}
	return nil
}

func (store *Store) GetSessionFiles(ctx context.Context) (map[string]models.SessionFileRecord, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT file_path, harness_id, mtime_unix, size_bytes, project_hint, activations_json FROM session_file_index`,
	)
	if err != nil {
		return nil, fmt.Errorf("GetSessionFiles: query: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	records := make(map[string]models.SessionFileRecord)
	for rows.Next() {
		var record models.SessionFileRecord
		var harnessID string
		var activationsJSON string
		if err := rows.Scan(&record.FilePath, &harnessID, &record.MtimeUnix, &record.SizeBytes, &record.ProjectHint, &activationsJSON); err != nil {
			return nil, fmt.Errorf("GetSessionFiles: scan: %w", err)
		}
		record.HarnessID = models.HarnessID(harnessID)
		if activationsJSON != "" {
			if err := json.Unmarshal([]byte(activationsJSON), &record.Activations); err != nil {
				return nil, fmt.Errorf("GetSessionFiles: unmarshal activations: %w", err)
			}
		}
		records[record.FilePath] = record
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetSessionFiles: rows: %w", err)
	}
	return records, nil
}

func (store *Store) SaveSessionFiles(ctx context.Context, records []models.SessionFileRecord) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("SaveSessionFiles: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, record := range records {
		activationsBytes, err := json.Marshal(record.Activations)
		if err != nil {
			return fmt.Errorf("SaveSessionFiles: marshal activations: %w", err)
		}
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO session_file_index (file_path, harness_id, mtime_unix, size_bytes, project_hint, activations_json)
			 VALUES (?, ?, ?, ?, ?, ?)
			 ON CONFLICT(file_path) DO UPDATE SET
			   harness_id = excluded.harness_id,
			   mtime_unix = excluded.mtime_unix,
			   size_bytes = excluded.size_bytes,
			   project_hint = excluded.project_hint,
			   activations_json = excluded.activations_json`,
			record.FilePath,
			string(record.HarnessID),
			record.MtimeUnix,
			record.SizeBytes,
			record.ProjectHint,
			string(activationsBytes),
		)
		if err != nil {
			return fmt.Errorf("SaveSessionFiles: upsert %s: %w", record.FilePath, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("SaveSessionFiles: commit: %w", err)
	}
	return nil
}

func loadExistingEntityJevMeta(ctx context.Context, tx *sql.Tx) (map[string]existingEntityJevMeta, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, content_sha256, domain_tag, manual_recommend_prob FROM entities`)
	if err != nil {
		return nil, fmt.Errorf("loadExistingEntityJevMeta: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	out := make(map[string]existingEntityJevMeta)
	for rows.Next() {
		var id string
		var meta existingEntityJevMeta
		if err := rows.Scan(&id, &meta.contentSHA256, &meta.domainTag, &meta.manualRecommendProb); err != nil {
			return nil, fmt.Errorf("loadExistingEntityJevMeta: scan: %w", err)
		}
		out[id] = meta
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadExistingEntityJevMeta: rows: %w", err)
	}
	return out, nil
}

func loadExistingJevEdges(ctx context.Context, tx *sql.Tx) ([]models.GraphEdge, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, from_entity_id, to_entity_id, target_slug, edge_kind, origin, probability,
		        block_id, line_start, line_end, quote_text, source_sha256, verdict, broken_in_harnesses_json
		 FROM edges WHERE origin = ?`,
		string(models.EdgeOriginJev),
	)
	if err != nil {
		return nil, fmt.Errorf("loadExistingJevEdges: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	return scanEdgeRows(rows)
}

func insertEntityRow(ctx context.Context, tx *sql.Tx, entity models.Entity) error {
	frontmatterBytes, err := json.Marshal(entity.Frontmatter)
	if err != nil {
		return fmt.Errorf("insertEntityRow: marshal frontmatter: %w", err)
	}
	blocksBytes, err := json.Marshal(entity.Blocks)
	if err != nil {
		return fmt.Errorf("insertEntityRow: marshal blocks: %w", err)
	}
	deltasBytes, err := json.Marshal(entity.WorktreeDeltas)
	if err != nil {
		return fmt.Errorf("insertEntityRow: marshal deltas: %w", err)
	}
	compatibilityBytes, err := json.Marshal(entity.Compatibility)
	if err != nil {
		return fmt.Errorf("insertEntityRow: marshal compatibility: %w", err)
	}

	var lastActivated sql.NullString
	if entity.LastActivatedAt != nil {
		lastActivated = sql.NullString{String: entity.LastActivatedAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}

	updatedAt := entity.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO entities (
			id, kind, canonical_name, display_name, canonical_path, source_id, source_label,
			project_root, content_sha256, description, frontmatter_json, blocks_json,
			worktree_deltas_json, compatibility_json, body_tokens, desc_tokens, domain_tag,
			manual_recommend_prob, activations_30d, last_activated_at, is_builtin, has_drift,
			has_broken_deps, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entity.ID,
		string(entity.Kind),
		entity.CanonicalName,
		entity.DisplayName,
		entity.CanonicalPath,
		entity.SourceID,
		entity.SourceLabel,
		entity.ProjectRoot,
		entity.ContentSHA256,
		entity.Description,
		string(frontmatterBytes),
		string(blocksBytes),
		string(deltasBytes),
		string(compatibilityBytes),
		entity.BodyTokens,
		entity.DescTokens,
		entity.DomainTag,
		entity.ManualRecommendProb,
		entity.Activations30d,
		lastActivated,
		boolToInt(entity.IsBuiltin),
		boolToInt(entity.HasDrift),
		boolToInt(entity.HasBrokenDeps),
		updatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("insertEntityRow: %s: %w", entity.ID, err)
	}
	return nil
}

func insertMountRow(ctx context.Context, tx *sql.Tx, mount models.MountInstance) error {
	_, err := tx.ExecContext(
		ctx,
		`INSERT INTO entity_mounts (
			id, entity_id, canonical_name, entity_kind, harness_id, scope, project_root,
			mount_path, real_path, is_symlink, is_broken, is_builtin, is_plugin, detected_mode, mount_sha256
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		mount.ID,
		mount.EntityID,
		mount.CanonicalName,
		string(mount.EntityKind),
		string(mount.HarnessID),
		string(mount.Scope),
		mount.ProjectRoot,
		mount.MountPath,
		mount.RealPath,
		boolToInt(mount.IsSymlink),
		boolToInt(mount.IsBroken),
		boolToInt(mount.IsBuiltin),
		boolToInt(mount.IsPlugin),
		string(mount.DetectedMode),
		mount.MountSHA256,
	)
	if err != nil {
		return fmt.Errorf("insertMountRow: %s: entity_id=%q mount_path=%q: %w", mount.ID, mount.EntityID, mount.MountPath, err)
	}
	return nil
}

func insertEdgeRow(ctx context.Context, tx *sql.Tx, edge models.GraphEdge) error {
	brokenBytes, err := json.Marshal(edge.BrokenInHarnesses)
	if err != nil {
		return fmt.Errorf("insertEdgeRow: marshal broken harnesses: %w", err)
	}
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO edges (
			id, from_entity_id, to_entity_id, target_slug, edge_kind, origin, probability,
			block_id, line_start, line_end, quote_text, source_sha256, verdict, broken_in_harnesses_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		edge.ID,
		edge.FromEntityID,
		edge.ToEntityID,
		edge.TargetSlug,
		string(edge.EdgeKind),
		string(edge.Origin),
		edge.Probability,
		edge.BlockID,
		edge.LineStart,
		edge.LineEnd,
		edge.QuoteText,
		edge.SourceSHA256,
		string(edge.Verdict),
		string(brokenBytes),
	)
	if err != nil {
		return fmt.Errorf("insertEdgeRow: %s: %w", edge.ID, err)
	}
	return nil
}

func (store *Store) loadSources(ctx context.Context) ([]models.SourceRoot, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, kind, root_path, label, git_common_dir, is_read_only, enabled FROM sources ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("loadSources: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var sources []models.SourceRoot
	for rows.Next() {
		var source models.SourceRoot
		var kind string
		var isReadOnly, enabled int
		if err := rows.Scan(&source.ID, &kind, &source.RootPath, &source.Label, &source.GitCommonDir, &isReadOnly, &enabled); err != nil {
			return nil, fmt.Errorf("loadSources: scan: %w", err)
		}
		source.Kind = models.SourceKind(kind)
		source.IsReadOnly = intToBool(isReadOnly)
		source.Enabled = intToBool(enabled)
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadSources: rows: %w", err)
	}
	return sources, nil
}

func (store *Store) loadEntities(ctx context.Context) ([]models.Entity, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, kind, canonical_name, display_name, canonical_path, source_id, source_label,
		        project_root, content_sha256, description, frontmatter_json, blocks_json,
		        worktree_deltas_json, compatibility_json, body_tokens, desc_tokens, domain_tag,
		        manual_recommend_prob, activations_30d, last_activated_at, is_builtin, has_drift,
		        has_broken_deps, updated_at
		 FROM entities ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("loadEntities: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var entities []models.Entity
	for rows.Next() {
		var entity models.Entity
		var kind, frontmatterJSON, blocksJSON, deltasJSON, compatibilityJSON, updatedAtRaw string
		var lastActivated sql.NullString
		var isBuiltin, hasDrift, hasBrokenDeps int

		err := rows.Scan(
			&entity.ID, &kind, &entity.CanonicalName, &entity.DisplayName, &entity.CanonicalPath,
			&entity.SourceID, &entity.SourceLabel, &entity.ProjectRoot, &entity.ContentSHA256,
			&entity.Description, &frontmatterJSON, &blocksJSON, &deltasJSON, &compatibilityJSON,
			&entity.BodyTokens, &entity.DescTokens, &entity.DomainTag, &entity.ManualRecommendProb,
			&entity.Activations30d, &lastActivated, &isBuiltin, &hasDrift, &hasBrokenDeps, &updatedAtRaw,
		)
		if err != nil {
			return nil, fmt.Errorf("loadEntities: scan: %w", err)
		}

		entity.Kind = models.EntityKind(kind)
		entity.IsBuiltin = intToBool(isBuiltin)
		entity.HasDrift = intToBool(hasDrift)
		entity.HasBrokenDeps = intToBool(hasBrokenDeps)

		if frontmatterJSON != "" {
			if err := json.Unmarshal([]byte(frontmatterJSON), &entity.Frontmatter); err != nil {
				return nil, fmt.Errorf("loadEntities: unmarshal frontmatter: %w", err)
			}
		}
		if blocksJSON != "" {
			if err := json.Unmarshal([]byte(blocksJSON), &entity.Blocks); err != nil {
				return nil, fmt.Errorf("loadEntities: unmarshal blocks: %w", err)
			}
		}
		if deltasJSON != "" {
			if err := json.Unmarshal([]byte(deltasJSON), &entity.WorktreeDeltas); err != nil {
				return nil, fmt.Errorf("loadEntities: unmarshal deltas: %w", err)
			}
		}
		if compatibilityJSON != "" {
			if err := json.Unmarshal([]byte(compatibilityJSON), &entity.Compatibility); err != nil {
				return nil, fmt.Errorf("loadEntities: unmarshal compatibility: %w", err)
			}
		}
		if lastActivated.Valid && lastActivated.String != "" {
			parsed, err := time.Parse(time.RFC3339Nano, lastActivated.String)
			if err != nil {
				return nil, fmt.Errorf("loadEntities: parse last_activated_at: %w", err)
			}
			entity.LastActivatedAt = &parsed
		}
		if updatedAtRaw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, updatedAtRaw)
			if err != nil {
				return nil, fmt.Errorf("loadEntities: parse updated_at: %w", err)
			}
			entity.UpdatedAt = parsed
		}

		entities = append(entities, entity)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadEntities: rows: %w", err)
	}
	return entities, nil
}

func (store *Store) loadMounts(ctx context.Context) ([]models.MountInstance, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, entity_id, canonical_name, entity_kind, harness_id, scope, project_root,
		        mount_path, real_path, is_symlink, is_broken, is_builtin, is_plugin, detected_mode, mount_sha256
		 FROM entity_mounts ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("loadMounts: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var mounts []models.MountInstance
	for rows.Next() {
		var mount models.MountInstance
		var entityKind, harnessID, scope, detectedMode string
		var isSymlink, isBroken, isBuiltin, isPlugin int
		err := rows.Scan(
			&mount.ID, &mount.EntityID, &mount.CanonicalName, &entityKind, &harnessID, &scope,
			&mount.ProjectRoot, &mount.MountPath, &mount.RealPath, &isSymlink, &isBroken,
			&isBuiltin, &isPlugin, &detectedMode, &mount.MountSHA256,
		)
		if err != nil {
			return nil, fmt.Errorf("loadMounts: scan: %w", err)
		}
		mount.EntityKind = models.EntityKind(entityKind)
		mount.HarnessID = models.HarnessID(harnessID)
		mount.Scope = models.PolicyScope(scope)
		mount.DetectedMode = models.VisibilityMode(detectedMode)
		mount.IsSymlink = intToBool(isSymlink)
		mount.IsBroken = intToBool(isBroken)
		mount.IsBuiltin = intToBool(isBuiltin)
		mount.IsPlugin = intToBool(isPlugin)
		mounts = append(mounts, mount)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadMounts: rows: %w", err)
	}
	return mounts, nil
}

func (store *Store) loadEdges(ctx context.Context) ([]models.GraphEdge, error) {
	rows, err := store.db.QueryContext(
		ctx,
		`SELECT id, from_entity_id, to_entity_id, target_slug, edge_kind, origin, probability,
		        block_id, line_start, line_end, quote_text, source_sha256, verdict, broken_in_harnesses_json
		 FROM edges ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("loadEdges: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	return scanEdgeRows(rows)
}

func scanEdgeRows(rows *sql.Rows) ([]models.GraphEdge, error) {
	var edges []models.GraphEdge
	for rows.Next() {
		var edge models.GraphEdge
		var edgeKind, origin, verdict, brokenJSON string
		err := rows.Scan(
			&edge.ID, &edge.FromEntityID, &edge.ToEntityID, &edge.TargetSlug,
			&edgeKind, &origin, &edge.Probability, &edge.BlockID, &edge.LineStart,
			&edge.LineEnd, &edge.QuoteText, &edge.SourceSHA256, &verdict, &brokenJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("scanEdgeRows: scan: %w", err)
		}
		edge.EdgeKind = models.EdgeKind(edgeKind)
		edge.Origin = models.EdgeOrigin(origin)
		edge.Verdict = models.EdgeVerdict(verdict)
		if brokenJSON != "" {
			if err := json.Unmarshal([]byte(brokenJSON), &edge.BrokenInHarnesses); err != nil {
				return nil, fmt.Errorf("scanEdgeRows: unmarshal broken harnesses: %w", err)
			}
		}
		edges = append(edges, edge)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("scanEdgeRows: rows: %w", err)
	}
	return edges, nil
}
