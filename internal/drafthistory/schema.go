package drafthistory

import (
	"database/sql"
	"fmt"
)

// CreateTables makes the store's tables in a database that has no mail in it.
// In the mail database, migrations 56 and 58 make the same ones.
func CreateTables(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS draft_history_states (
			hash TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			byte_size INTEGER NOT NULL,
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		);
		CREATE TABLE IF NOT EXISTS draft_history_nodes (
			node_id TEXT PRIMARY KEY,
			draft_key TEXT NOT NULL,
			parent_id TEXT REFERENCES draft_history_nodes(node_id),
			preferred_child_id TEXT,
			label TEXT NOT NULL DEFAULT '',
			state_hash TEXT NOT NULL REFERENCES draft_history_states(hash),
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		);
		CREATE INDEX IF NOT EXISTS idx_draft_history_nodes_draft ON draft_history_nodes(draft_key, created_at);
		CREATE TABLE IF NOT EXISTS draft_history_heads (
			draft_key TEXT PRIMARY KEY,
			current_node_id TEXT NOT NULL REFERENCES draft_history_nodes(node_id)
		);
		CREATE TABLE IF NOT EXISTS draft_attachment_blobs (
			hash TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			mime TEXT NOT NULL DEFAULT '',
			size INTEGER NOT NULL DEFAULT 0,
			content BLOB NOT NULL,
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		);
		CREATE TABLE IF NOT EXISTS draft_history_node_blobs (
			node_id TEXT NOT NULL REFERENCES draft_history_nodes(node_id) ON DELETE CASCADE,
			blob_hash TEXT NOT NULL REFERENCES draft_attachment_blobs(hash),
			PRIMARY KEY (node_id, blob_hash)
		);
	`); err != nil {
		return fmt.Errorf("create draft history tables: %w", err)
	}
	return nil
}
