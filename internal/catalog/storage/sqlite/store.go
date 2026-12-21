package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS sources (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	root_path TEXT NOT NULL,
	label TEXT NOT NULL,
	git_common_dir TEXT NOT NULL DEFAULT '',
	is_read_only INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS entities (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	canonical_name TEXT NOT NULL,
	display_name TEXT NOT NULL,
	canonical_path TEXT NOT NULL,
	source_id TEXT NOT NULL,
	source_label TEXT NOT NULL DEFAULT '',
	project_root TEXT NOT NULL DEFAULT '',
	content_sha256 TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	frontmatter_json TEXT NOT NULL DEFAULT '{}',
	blocks_json TEXT NOT NULL DEFAULT '[]',
	worktree_deltas_json TEXT NOT NULL DEFAULT '[]',
	compatibility_json TEXT NOT NULL DEFAULT '{}',
	body_tokens INTEGER NOT NULL DEFAULT 0,
	desc_tokens INTEGER NOT NULL DEFAULT 0,
	domain_tag TEXT NOT NULL DEFAULT '',
	manual_recommend_prob REAL NOT NULL DEFAULT 0,
	activations_30d INTEGER NOT NULL DEFAULT 0,
	last_activated_at TEXT,
	is_builtin INTEGER NOT NULL DEFAULT 0,
	has_drift INTEGER NOT NULL DEFAULT 0,
	has_broken_deps INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS entity_mounts (
	id TEXT PRIMARY KEY,
	entity_id TEXT NOT NULL,
	canonical_name TEXT NOT NULL,
	entity_kind TEXT NOT NULL,
	harness_id TEXT NOT NULL,
	scope TEXT NOT NULL,
	project_root TEXT NOT NULL DEFAULT '',
	mount_path TEXT NOT NULL,
	real_path TEXT NOT NULL DEFAULT '',
	is_symlink INTEGER NOT NULL DEFAULT 0,
	is_broken INTEGER NOT NULL DEFAULT 0,
	is_builtin INTEGER NOT NULL DEFAULT 0,
	is_plugin INTEGER NOT NULL DEFAULT 0,
	detected_mode TEXT NOT NULL,
	mount_sha256 TEXT NOT NULL DEFAULT '',
	FOREIGN KEY(entity_id) REFERENCES entities(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS policies (
	entity_id TEXT NOT NULL,
	harness_id TEXT NOT NULL,
	scope TEXT NOT NULL,
	project_root TEXT NOT NULL DEFAULT '',
	desired_mode TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(entity_id, harness_id, scope, project_root)
);

CREATE TABLE IF NOT EXISTS edges (
	id TEXT PRIMARY KEY,
	from_entity_id TEXT NOT NULL,
	to_entity_id TEXT NOT NULL DEFAULT '',
	target_slug TEXT NOT NULL,
	edge_kind TEXT NOT NULL,
	origin TEXT NOT NULL,
	probability REAL NOT NULL DEFAULT 1.0,
	block_id TEXT NOT NULL DEFAULT '',
	line_start INTEGER NOT NULL DEFAULT 0,
	line_end INTEGER NOT NULL DEFAULT 0,
	quote_text TEXT NOT NULL DEFAULT '',
	source_sha256 TEXT NOT NULL DEFAULT '',
	verdict TEXT NOT NULL DEFAULT '',
	broken_in_harnesses_json TEXT NOT NULL DEFAULT '[]',
	FOREIGN KEY(from_entity_id) REFERENCES entities(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS edge_overrides (
	from_entity_id TEXT NOT NULL,
	target_slug TEXT NOT NULL,
	edge_kind TEXT NOT NULL,
	verdict TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(from_entity_id, target_slug, edge_kind)
);

CREATE TABLE IF NOT EXISTS jev_cache (
	content_sha256 TEXT NOT NULL,
	catalog_hash TEXT NOT NULL,
	model TEXT NOT NULL,
	response_json TEXT NOT NULL,
	analyzed_at TEXT NOT NULL,
	PRIMARY KEY(content_sha256, catalog_hash)
);

CREATE TABLE IF NOT EXISTS jev_collisions (
	pair_key TEXT PRIMARY KEY,
	entity_a_id TEXT NOT NULL,
	entity_b_id TEXT NOT NULL,
	probability REAL NOT NULL,
	analyzed_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	entries_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS backups (
	id TEXT PRIMARY KEY,
	issue_kind TEXT NOT NULL,
	summary TEXT NOT NULL,
	original_path TEXT NOT NULL,
	backup_dir TEXT NOT NULL,
	restore_meta_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL,
	restored_at TEXT
);

CREATE TABLE IF NOT EXISTS session_file_index (
	file_path TEXT PRIMARY KEY,
	harness_id TEXT NOT NULL,
	mtime_unix INTEGER NOT NULL,
	size_bytes INTEGER NOT NULL,
	project_hint TEXT NOT NULL DEFAULT '',
	activations_json TEXT NOT NULL DEFAULT '[]'
);
`

func Open(ctx context.Context, dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		parentDir := filepath.Dir(dbPath)
		if parentDir != "" && parentDir != "." {
			if err := os.MkdirAll(parentDir, 0o755); err != nil {
				return nil, fmt.Errorf("Open: mkdir %s: %w", parentDir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", dataSourceName(dbPath))
	if err != nil {
		return nil, fmt.Errorf("Open: sql.Open: %w", err)
	}
	// Every writer and reader of this single-user, single-process tool shares one
	// connection: writes are serialized inside the process and SQLITE_BUSY cannot come from
	// the pool. Cross-process access is still guarded by busy_timeout. A second connection
	// would only add lock contention between the watcher rescan and UI requests.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, pragma := range pragmas {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("Open: %s: %w", pragma, err)
		}
	}

	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("Open: init schema: %w", err)
	}

	return &Store{db: db}, nil
}

// dataSourceName builds the modernc.org/sqlite DSN. PRAGMAs in the DSN apply to every
// connection the driver opens; PRAGMAs run through Exec reach only the one connection that
// ran them. foreign_keys and busy_timeout are per-connection settings, journal_mode=WAL is
// stored in the database file.
func dataSourceName(dbPath string) string {
	if dbPath == ":memory:" {
		return "file::memory:?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	}
	return "file:" + dbPath + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
}

func (store *Store) Close() error {
	if store == nil || store.db == nil {
		return nil
	}
	if err := store.db.Close(); err != nil {
		return fmt.Errorf("Close: %w", err)
	}
	return nil
}

func boolToInt(val bool) int {
	if val {
		return 1
	}
	return 0
}

func intToBool(val int) bool {
	return val != 0
}
