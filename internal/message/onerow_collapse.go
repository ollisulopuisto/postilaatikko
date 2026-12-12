package message

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// CollapseReport describes one run of CollapseGmailCopies.
type CollapseReport struct {
	RowsBefore int
	RowsAfter  int
	Refs       int
	Duration   time.Duration
	Skipped    bool // already collapsed
}

// CollapseGmailCopies keeps one row per Gmail message (GMAIL-ONEROW-004c).
// Gmail sync stored a full row per label; each Gmail id keeps one row (the
// one with a downloaded body, else the Drafts, Inbox or Sent copy), every
// label becomes a gmail_message_refs row pointing at it, dependents move to
// it and the other rows go. The row then sits in its Drafts, Inbox or Sent
// label when it has one. Setting gmail_onerow_collapsed switches readers and
// writers to memberships. Everything runs in one transaction: a failure
// leaves the database as it was. Callers take a backup first.
func CollapseGmailCopies(ctx context.Context, db *database.DB) (CollapseReport, error) {
	start := time.Now()
	var report CollapseReport
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit

	var done int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM summary_state WHERE key = 'gmail_onerow_collapsed'`).Scan(&done); err != nil {
		return report, err
	}
	if done > 0 {
		report.Skipped = true
		return report, nil
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages`).Scan(&report.RowsBefore); err != nil {
		return report, err
	}

	// Triggers would fire per deleted copy and some read gmail_message_refs,
	// which is rebuilt below; save them, drop them, restore them at the end.
	triggers, err := collapseSavedTriggers(ctx, tx)
	if err != nil {
		return report, err
	}
	for _, trigger := range triggers {
		if _, err = tx.ExecContext(ctx, `DROP TRIGGER "`+trigger.name+`"`); err != nil {
			return report, err
		}
	}

	exec := func(query string) error {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("%s: %w", strings.SplitN(strings.TrimSpace(query), "\n", 2)[0], err)
		}
		return nil
	}
	steps := []string{
		`CREATE TEMP TABLE onerow_map (copy_id TEXT PRIMARY KEY, canonical_id TEXT NOT NULL) WITHOUT ROWID`,
		`INSERT INTO onerow_map
		 SELECT r.message_id, FIRST_VALUE(r.message_id) OVER (
		   PARTITION BY r.account_id, r.provider_id
		   ORDER BY m.body_fetched DESC, ` + gmailFolderTypeOrder + `, m.id)
		 FROM gmail_message_refs r JOIN messages m ON m.id = r.message_id JOIN folders f ON f.id = r.folder_id`,
		// The attachment flag can differ between copies (#522): any copy counts.
		`UPDATE messages SET has_attachments = 1 WHERE has_attachments = 0 AND id IN (
		   SELECT mp.canonical_id FROM onerow_map mp JOIN messages c ON c.id = mp.copy_id WHERE c.has_attachments = 1)`,
	}
	for _, step := range steps {
		if err = exec(step); err != nil {
			return report, err
		}
	}
	dependents, err := collapseDependents(ctx, tx)
	if err != nil {
		return report, err
	}
	for _, d := range dependents {
		if err = exec(`UPDATE OR IGNORE "` + d.table + `" SET "` + d.column + `" = (SELECT canonical_id FROM onerow_map WHERE copy_id = "` + d.table + `"."` + d.column + `")
		 WHERE "` + d.column + `" IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id)`); err != nil {
			return report, err
		}
		if err = exec(`DELETE FROM "` + d.table + `" WHERE "` + d.column + `" IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id)`); err != nil {
			return report, err
		}
	}
	steps = []string{
		// Refs: one per (account, label, Gmail id), several per row.
		`CREATE TABLE gmail_message_refs_onerow (
		 account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
		 folder_id TEXT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
		 provider_id TEXT NOT NULL,
		 message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		 PRIMARY KEY(account_id,folder_id,provider_id))`,
		`INSERT INTO gmail_message_refs_onerow (account_id, folder_id, provider_id, message_id)
		 SELECT r.account_id, r.folder_id, r.provider_id, mp.canonical_id FROM gmail_message_refs r JOIN onerow_map mp ON mp.copy_id = r.message_id`,
		`DROP TABLE gmail_message_refs`,
		`ALTER TABLE gmail_message_refs_onerow RENAME TO gmail_message_refs`,
		`CREATE INDEX idx_gmail_provider_id ON gmail_message_refs(account_id, provider_id)`,
		`CREATE INDEX idx_gmail_message_refs_message ON gmail_message_refs(message_id)`,
		`DELETE FROM messages WHERE id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id)`,
		`INSERT INTO messages_fts(messages_fts) VALUES('rebuild')`,
		// The row sits in its Drafts, Inbox or Sent label when it has one:
		// actions that name no folder take the row's folder off.
		`UPDATE messages SET folder_id = (
		   SELECT r.folder_id FROM gmail_message_refs r JOIN folders f ON f.id = r.folder_id
		   WHERE r.message_id = messages.id
		   ORDER BY ` + gmailFolderTypeOrder + `, (r.folder_id = (SELECT x.folder_id FROM messages x WHERE x.id = r.message_id)) DESC, r.folder_id LIMIT 1)
		 WHERE id IN (SELECT canonical_id FROM onerow_map)`,
		// Summaries list row ids; rebuild every conversation of every folder.
		`INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key) SELECT folder_id, thread_key FROM conversation_summaries`,
		`INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key)
		 SELECT r.folder_id, COALESCE(m.thread_id, m.id) FROM gmail_message_refs r JOIN messages m ON m.id = r.message_id`,
		`DROP TABLE temp.onerow_map`,
		`INSERT OR REPLACE INTO summary_state (key, value) VALUES ('gmail_onerow_collapsed', strftime('%Y-%m-%dT%H:%M:%SZ','now'))`,
	}
	for _, step := range steps {
		if err = exec(step); err != nil {
			return report, err
		}
	}
	for _, trigger := range triggers {
		if _, err = tx.ExecContext(ctx, trigger.sql); err != nil {
			return report, fmt.Errorf("restore trigger %s: %w", trigger.name, err)
		}
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages`).Scan(&report.RowsAfter); err != nil {
		return report, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM gmail_message_refs`).Scan(&report.Refs); err != nil {
		return report, err
	}
	if err = tx.Commit(); err != nil {
		return report, err
	}
	report.Duration = time.Since(start)
	return report, nil
}

type collapseTrigger struct{ name, sql string }

func collapseSavedTriggers(ctx context.Context, tx *sql.Tx) ([]collapseTrigger, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type = 'trigger'
	 AND (tbl_name IN ('messages', 'gmail_message_refs') OR sql LIKE '%gmail_message_refs%') ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []collapseTrigger
	for rows.Next() {
		var t collapseTrigger
		if err := rows.Scan(&t.name, &t.sql); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type collapseDependent struct{ table, column string }

// collapseDependents lists every column that names a message row: foreign
// keys to messages(id) except the refs, plus automatic filter jobs.
func collapseDependents(ctx context.Context, tx *sql.Tx) ([]collapseDependent, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.name, p."from" FROM sqlite_master m, pragma_foreign_key_list(m.name) p
	 WHERE m.type = 'table' AND p."table" = 'messages' AND m.name <> 'gmail_message_refs'
	 UNION SELECT m.name, 'message_id' FROM sqlite_master m WHERE m.type = 'table' AND m.name = 'automatic_filter_jobs'
	 ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []collapseDependent
	for rows.Next() {
		var d collapseDependent
		if err := rows.Scan(&d.table, &d.column); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
