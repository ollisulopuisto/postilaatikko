package message

import (
	"database/sql"
	"fmt"
	"strings"
)

// MoveMessages updates the folder_id for multiple messages.
//
// Design note — temp UIDs:
// When a message is moved locally, it lives in the destination folder before
// the IMAP server has assigned a real UID for it there. To bridge that gap
// without using NULL or colliding with real UIDs, this function writes
// `uid = -rowid` — a guaranteed-unique negative value derived from SQLite's
// auto-increment row id. Real IMAP UIDs are positive uint32, so the sign
// distinguishes "temp" from "synced" cleanly:
//
//   - WHERE uid > 0   → only real, server-assigned UIDs
//   - WHERE uid < 0   → only locally-moved rows awaiting reconciliation
//   - DeleteTempUIDs cleans up uid < 0 rows
//   - app/actions.go skips rows where int32(m.UID) < 0 before sending to IMAP
//
// The Go layer reads uid into uint32 (the IMAP type), so a stored int64(-37727)
// becomes uint32(0xFFFF6CE1) = 4_294_929_569 in memory. The int32() recast in
// the skip check correctly identifies these. Scan sites that read the uid
// column must use an int64 intermediary first — scanning a negative int64
// directly into uint32 fails on modernc.org/sqlite's converter (the lower 32
// bits of the int64 are preserved by the explicit uint32 cast).
//
// Potential future refactor: split this into a dedicated `pending_move BOOLEAN`
// (or `sync_state TEXT`) column. The current design works fine; the
// motivation for refactoring would be onboarding clarity — making the
// temp-marker concept explicit in the schema rather than implicit in the sign
// of the uid column.
func (s *Store) MoveMessages(ids []string, newFolderID string) error {
	if len(ids) == 0 {
		return nil
	}

	// Deduplicate message IDs to prevent constraint violations
	seen := make(map[string]bool)
	uniqueIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}

	placeholders := make([]string, len(uniqueIDs))
	args := []interface{}{newFolderID}
	for i, id := range uniqueIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	query := fmt.Sprintf(
		"UPDATE messages SET folder_id = ?, uid = -rowid WHERE id IN (%s)",
		strings.Join(placeholders, ", "),
	)

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Exec("DELETE FROM move_uid_evidence WHERE message_id IN ("+strings.Join(placeholders, ",")+")", args[1:]...); err != nil {
		return err
	}
	if _, err = tx.Exec(query, args...); err != nil {
		return fmt.Errorf("failed to move messages: %w", err)
	}
	return tx.Commit()
}

// MoveSourceState is the stable server identity captured immediately before a
// local-first move. It is used only to compensate a move whose remote COPY was
// never attempted.
type MoveSourceState struct {
	ID       string
	FolderID string
	UID      uint32
}

// RestoreUnstartedMove atomically restores rows still carrying MoveMessages'
// temporary UID in the expected destination. A row changed by reconciliation
// or another actor is rejected rather than overwritten as stale state.
func (s *Store) RestoreUnstartedMove(destinationFolderID string, states []MoveSourceState) error {
	if len(states) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin unstarted move compensation: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit

	for _, state := range states {
		result, err := tx.Exec(`
			UPDATE messages
			SET folder_id = ?, uid = ?
			WHERE id = ? AND folder_id = ? AND uid < 0`,
			state.FolderID,
			int64(state.UID),
			state.ID,
			destinationFolderID,
		)
		if err != nil {
			return fmt.Errorf("failed to restore unstarted move for %s: %w", state.ID, err)
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("failed to verify unstarted move compensation for %s: %w", state.ID, err)
		}
		if updated != 1 {
			return fmt.Errorf("message %s changed before unstarted move compensation", state.ID)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit unstarted move compensation: %w", err)
	}
	return nil
}

// MovedUIDReconcileResult describes how one locally-moved row acquired its
// final server UID. The IDs are safe diagnostic identifiers; no message
// content is included.
type MovedUIDReconcileResult struct {
	MovingLocalID   string
	ExistingLocalID string
	DestinationUID  uint32
	MessageIDMatch  bool
	Resolution      string
}

// MovedUIDConflictError reports that the UID returned for a move is already
// owned by a different logical message. Callers must not overwrite or delete
// either row in this state.
type MovedUIDConflictError struct {
	RepairProtected bool
	MovingLocalID   string
	ExistingLocalID string
	DestinationUID  uint32
	MessageIDMatch  bool
}

func (e *MovedUIDConflictError) Error() string {
	if e.RepairProtected {
		return "attachment repair history prevents automatic move reconciliation; both local rows retained"
	}
	return fmt.Sprintf("destination UID %d is owned by a different local message", e.DestinationUID)
}

// ReconcileMovedMessageUIDs replaces temporary negative UIDs with destination
// UIDs returned by IMAP. A destination sync may have inserted the same remote
// message while the COPY was in flight; in that case this method consolidates
// the sync-created row into the stable locally-moved row transactionally.
func (s *Store) ReconcileMovedMessageUIDs(destinationFolderID string, uidsByLocalID map[string]uint32) ([]MovedUIDReconcileResult, error) {
	return s.reconcileMovedMessageUIDs(destinationFolderID, uidsByLocalID, nil)
}

// ReconcileVerifiedMoveUID rechecks the journal in the same transaction that
// changes the pending row, so a newer move cannot inherit stale recovery proof.
func (s *Store) ReconcileVerifiedMoveUID(folderID, id string, uid, validity uint32) error {
	_, err := s.reconcileMovedMessageUIDs(folderID, map[string]uint32{id: uid}, &validity)
	return err
}

func (s *Store) reconcileMovedMessageUIDs(destinationFolderID string, uidsByLocalID map[string]uint32, validity *uint32) ([]MovedUIDReconcileResult, error) {
	if len(uidsByLocalID) == 0 {
		return nil, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin moved UID reconcile: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit
	results := make([]MovedUIDReconcileResult, 0, len(uidsByLocalID))
	for movingLocalID, uid := range uidsByLocalID {
		if uid == 0 {
			return nil, fmt.Errorf("invalid destination UID for message %s", movingLocalID)
		}

		if validity != nil {
			var matches int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM move_uid_evidence WHERE message_id=? AND folder_id=? AND uid=? AND uid_validity=? AND cleanup_complete=1`, movingLocalID, destinationFolderID, uid, *validity).Scan(&matches); err != nil {
				return nil, err
			}
			if matches != 1 {
				return nil, fmt.Errorf("move recovery proof changed for %s", movingLocalID)
			}
		}
		// A COPYUID from a newer generation cannot be promoted into an old
		// cache. Keep it pending until ordinary sync resets that cache.
		var proofValidity, cachedValidity int64
		var cleanupDone bool
		proofErr := tx.QueryRow(`SELECT e.uid_validity,COALESCE(f.uid_validity,0),e.cleanup_complete FROM move_uid_evidence e JOIN folders f ON f.id=e.folder_id WHERE e.message_id=? AND e.folder_id=? AND e.uid=?`, movingLocalID, destinationFolderID, uid).Scan(&proofValidity, &cachedValidity, &cleanupDone)
		if proofErr != nil && proofErr != sql.ErrNoRows {
			return nil, proofErr
		}
		if proofErr == nil && (!cleanupDone || (cachedValidity != 0 && cachedValidity != proofValidity)) {
			return nil, fmt.Errorf("move awaits destination cache generation or source cleanup")
		}
		var movingAccountID string
		var movingUID int64
		var movingMessageID sql.NullString
		err := tx.QueryRow(
			"SELECT account_id, uid, message_id FROM messages WHERE id = ? AND folder_id = ?",
			movingLocalID, destinationFolderID,
		).Scan(&movingAccountID, &movingUID, &movingMessageID)
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("moved message %s is no longer in destination", movingLocalID)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to inspect moved message %s: %w", movingLocalID, err)
		}
		if movingUID == int64(uid) {
			results = append(results, MovedUIDReconcileResult{
				MovingLocalID:  movingLocalID,
				DestinationUID: uid,
				MessageIDMatch: true,
				Resolution:     "noop",
			})
			continue
		}
		if movingUID >= 0 {
			return nil, fmt.Errorf("moved message %s already has a different final UID", movingLocalID)
		}

		var existingLocalID, existingAccountID string
		var existingMessageID sql.NullString
		err = tx.QueryRow(
			"SELECT id, account_id, message_id FROM messages WHERE folder_id = ? AND uid = ?",
			destinationFolderID, uid,
		).Scan(&existingLocalID, &existingAccountID, &existingMessageID)
		if err != nil && err != sql.ErrNoRows {
			return nil, fmt.Errorf("failed to inspect destination UID owner: %w", err)
		}
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(
				"UPDATE messages SET uid = ? WHERE id = ? AND folder_id = ? AND uid < 0",
				uid, movingLocalID, destinationFolderID,
			); err != nil {
				return nil, fmt.Errorf("failed to update moved message UID: %w", err)
			}
			results = append(results, MovedUIDReconcileResult{
				MovingLocalID:  movingLocalID,
				DestinationUID: uid,
				Resolution:     "updated",
			})
			continue
		}

		messageIDMatch := movingAccountID == existingAccountID &&
			movingMessageID.Valid && movingMessageID.String != "" &&
			existingMessageID.Valid && strings.Trim(movingMessageID.String, "<>") == strings.Trim(existingMessageID.String, "<>")
		if !messageIDMatch {
			return nil, &MovedUIDConflictError{
				MovingLocalID:   movingLocalID,
				ExistingLocalID: existingLocalID,
				DestinationUID:  uid,
				MessageIDMatch:  false,
			}
		}

		// A repair owns an exact set and reversible backup generations.
		// Reparenting a second row's attachments would corrupt that invariant;
		// deleting a repaired duplicate would cascade away its undo history.
		// Keep both rows unchanged for explicit reconciliation instead.
		var repairedRows int
		if err := tx.QueryRow("SELECT COUNT(*) FROM attachment_repairs WHERE message_id IN (?,?)", movingLocalID, existingLocalID).Scan(&repairedRows); err != nil {
			return nil, err
		}
		if repairedRows > 0 {
			return nil, &MovedUIDConflictError{MovingLocalID: movingLocalID, ExistingLocalID: existingLocalID, DestinationUID: uid, MessageIDMatch: true, RepairProtected: true}
		}

		// Preserve the stable local ID and its richer cached content, but adopt
		// server-authoritative flags from the sync-created row. Fill optional
		// body/security/thread fields only when the moving row lacks them.
		if _, err := tx.Exec(`
			UPDATE messages SET
				in_reply_to = COALESCE(in_reply_to, (SELECT in_reply_to FROM messages WHERE id = ?1)),
				references_list = COALESCE(references_list, (SELECT references_list FROM messages WHERE id = ?1)),
				thread_id = COALESCE(NULLIF(thread_id, ''), (SELECT thread_id FROM messages WHERE id = ?1)),
				inbox_category = CASE WHEN inbox_category = '' THEN COALESCE((SELECT inbox_category FROM messages WHERE id = ?1), '') ELSE inbox_category END,
				is_read = (SELECT is_read FROM messages WHERE id = ?1),
				is_starred = (SELECT is_starred FROM messages WHERE id = ?1),
				is_answered = (SELECT is_answered FROM messages WHERE id = ?1),
				is_forwarded = (SELECT is_forwarded FROM messages WHERE id = ?1),
				is_draft = (SELECT is_draft FROM messages WHERE id = ?1),
				is_deleted = (SELECT is_deleted FROM messages WHERE id = ?1),
				has_attachments = CASE WHEN has_attachments = 1 OR (SELECT has_attachments FROM messages WHERE id = ?1) = 1 THEN 1 ELSE 0 END,
				body_text = CASE WHEN body_fetched = 1 THEN body_text ELSE COALESCE((SELECT body_text FROM messages WHERE id = ?1), body_text) END,
				body_html = CASE WHEN body_fetched = 1 THEN body_html ELSE COALESCE((SELECT body_html FROM messages WHERE id = ?1), body_html) END,
				body_fetched = CASE WHEN body_fetched = 1 OR (SELECT body_fetched FROM messages WHERE id = ?1) = 1 THEN 1 ELSE 0 END,
				body_failed = CASE
					WHEN body_fetched = 1 OR (SELECT body_fetched FROM messages WHERE id = ?1) = 1 THEN 0
					WHEN body_failed = 1 OR (SELECT body_failed FROM messages WHERE id = ?1) = 1 THEN 1
					ELSE 0 END,
				read_receipt_to = COALESCE(read_receipt_to, (SELECT read_receipt_to FROM messages WHERE id = ?1)),
				read_receipt_handled = CASE WHEN read_receipt_handled = 1 OR (SELECT read_receipt_handled FROM messages WHERE id = ?1) = 1 THEN 1 ELSE 0 END,
				smime_status = COALESCE(smime_status, (SELECT smime_status FROM messages WHERE id = ?1)),
				smime_signer_email = COALESCE(smime_signer_email, (SELECT smime_signer_email FROM messages WHERE id = ?1)),
				smime_signer_subject = COALESCE(smime_signer_subject, (SELECT smime_signer_subject FROM messages WHERE id = ?1)),
				smime_raw_body = COALESCE(smime_raw_body, (SELECT smime_raw_body FROM messages WHERE id = ?1)),
				smime_encrypted = CASE WHEN smime_encrypted = 1 OR (SELECT smime_encrypted FROM messages WHERE id = ?1) = 1 THEN 1 ELSE 0 END,
				pgp_status = COALESCE(pgp_status, (SELECT pgp_status FROM messages WHERE id = ?1)),
				pgp_signer_email = COALESCE(pgp_signer_email, (SELECT pgp_signer_email FROM messages WHERE id = ?1)),
				pgp_signer_key_id = COALESCE(pgp_signer_key_id, (SELECT pgp_signer_key_id FROM messages WHERE id = ?1)),
				pgp_raw_body = COALESCE(pgp_raw_body, (SELECT pgp_raw_body FROM messages WHERE id = ?1)),
				pgp_encrypted = CASE WHEN pgp_encrypted = 1 OR (SELECT pgp_encrypted FROM messages WHERE id = ?1) = 1 THEN 1 ELSE 0 END
			WHERE id = ?2 AND folder_id = ?3 AND uid < 0`,
			existingLocalID, movingLocalID, destinationFolderID,
		); err != nil {
			return nil, fmt.Errorf("failed to merge sync-created message state: %w", err)
		}
		if _, err := tx.Exec("UPDATE attachments SET message_id = ? WHERE message_id = ?", movingLocalID, existingLocalID); err != nil {
			return nil, fmt.Errorf("failed to preserve sync-created message attachments: %w", err)
		}
		if _, err := tx.Exec("DELETE FROM messages WHERE id = ?", existingLocalID); err != nil {
			return nil, fmt.Errorf("failed to remove merged sync-created message: %w", err)
		}
		if _, err := tx.Exec(
			"UPDATE messages SET uid = ? WHERE id = ? AND folder_id = ? AND uid < 0",
			uid, movingLocalID, destinationFolderID,
		); err != nil {
			return nil, fmt.Errorf("failed to finalize merged message UID: %w", err)
		}
		results = append(results, MovedUIDReconcileResult{
			MovingLocalID:   movingLocalID,
			ExistingLocalID: existingLocalID,
			DestinationUID:  uid,
			MessageIDMatch:  true,
			Resolution:      "merged",
		})
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit moved UID reconcile: %w", err)
	}
	return results, nil
}

// SetMovedMessageUIDs preserves the prior API for callers that do not need
// per-row reconciliation diagnostics.
func (s *Store) SetMovedMessageUIDs(destinationFolderID string, uidsByLocalID map[string]uint32) error {
	_, err := s.ReconcileMovedMessageUIDs(destinationFolderID, uidsByLocalID)
	return err
}

// DeleteTempUIDs removes messages with temporary negative UIDs in a folder.
// These are left over after MoveMessages assigns -rowid as a placeholder UID.
func (s *Store) DeleteTempUIDs(folderID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Fallback sync without COPYUID (or another simultaneous move) must not
	// cascade-delete exact repaired payloads or their undo generations.
	var protected string
	err = tx.QueryRow(`SELECT m.id FROM messages m JOIN attachment_repairs r ON r.message_id=m.id WHERE m.folder_id=? AND m.uid<0 LIMIT 1`, folderID).Scan(&protected)
	if err == nil {
		return &MovedUIDConflictError{MovingLocalID: protected, RepairProtected: true}
	}
	if err != sql.ErrNoRows {
		return err
	}
	if _, err = tx.Exec("DELETE FROM messages WHERE folder_id = ? AND uid < 0", folderID); err != nil {
		return fmt.Errorf("failed to delete temp UID messages: %w", err)
	}
	return tx.Commit()
}

// DeleteTempUIDsForMessages cleans only placeholders owned by a completed
// reconciliation batch. Other admitted moves may still be in flight.
func (s *Store) DeleteTempUIDsForMessages(folderID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		var protected int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM messages m JOIN attachment_repairs r ON r.message_id=m.id WHERE m.folder_id=? AND m.uid<0 AND m.id=?`, folderID, id).Scan(&protected); err != nil {
			return err
		}
		if protected > 0 {
			return &MovedUIDConflictError{MovingLocalID: id, RepairProtected: true}
		}
		if _, err := tx.Exec(`DELETE FROM messages WHERE folder_id=? AND id=? AND uid<0`, folderID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TempMoveSnapshot is captured by the sync owner before starting its workers.
// New optimistic moves created later are not part of restart recovery.
func (s *Store) TempMoveSnapshot() (map[string][]string, error) {
	rows, err := s.db.Query(`SELECT folder_id,id FROM messages WHERE uid<0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var folder, id string
		if err := rows.Scan(&folder, &id); err != nil {
			return nil, err
		}
		out[folder] = append(out[folder], id)
	}
	return out, rows.Err()
}

// RecordMoveUIDEvidence records only a server-confirmed COPYUID or the verified
// pre-COPY baseline difference. A Message-ID match alone is never evidence.
func (s *Store) RecordMoveUIDEvidence(folderID string, validity uint32, uids map[string]uint32) error {
	if validity == 0 {
		return fmt.Errorf("missing destination UID validity")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for id, uid := range uids {
		if uid == 0 {
			return fmt.Errorf("missing destination UID")
		}
		_, err = tx.Exec(`INSERT INTO move_uid_evidence(message_id,folder_id,uid,uid_validity) SELECT id,folder_id,?,? FROM messages WHERE id=? AND folder_id=? AND uid<0 ON CONFLICT(message_id) DO UPDATE SET folder_id=excluded.folder_id,uid=excluded.uid,uid_validity=excluded.uid_validity,source_folder_id='',source_uid=0,source_validity=0,cleanup_complete=1`, uid, validity, id, folderID)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MoveUIDEvidence returns recorded destination identity only while id remains
// pending in folderID. A caller must verify its generation and server presence.
func (s *Store) MoveUIDEvidence(folderID, id string) (uint32, uint32, error) {
	var uid, validity uint32
	err := s.db.QueryRow(`SELECT e.uid,e.uid_validity FROM move_uid_evidence e JOIN messages m ON m.id=e.message_id WHERE m.id=? AND m.folder_id=? AND m.uid<0 AND e.folder_id=m.folder_id`, id, folderID).Scan(&uid, &validity)
	if err != nil {
		return 0, 0, fmt.Errorf("interrupted move outcome unresolved for %s: %w", id, err)
	}
	return uid, validity, nil
}

// RecordCopiedMoveUIDs runs before source cleanup, while the original source
// identity is known. A confirmed COPY is not yet a completed MOVE.
func (s *Store) RecordCopiedMoveUIDs(folderID string, validity uint32, uids map[string]uint32, sourceFolderID string, sourceValidity uint32, sources map[string]uint32) error {
	if validity == 0 || sourceValidity == 0 {
		return fmt.Errorf("missing copy generation")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for id, uid := range uids {
		if uid == 0 || sources[id] == 0 {
			return fmt.Errorf("missing copy identity")
		}
		_, err = tx.Exec(`INSERT INTO move_uid_evidence(message_id,folder_id,uid,uid_validity,source_folder_id,source_uid,source_validity,cleanup_complete) SELECT id,folder_id,?,?,?,?,?,0 FROM messages WHERE id=? AND folder_id=? AND uid<0 ON CONFLICT(message_id) DO UPDATE SET folder_id=excluded.folder_id,uid=excluded.uid,uid_validity=excluded.uid_validity,source_folder_id=excluded.source_folder_id,source_uid=excluded.source_uid,source_validity=excluded.source_validity,cleanup_complete=0`, uid, validity, sourceFolderID, sources[id], sourceValidity, id, folderID)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MoveCleanupState reads the recorded source identity and cleanup status. A
// copied destination is not a completed move until source cleanup is verified.
func (s *Store) MoveCleanupState(folderID, id string) (string, uint32, uint32, bool, error) {
	var source string
	var uid, validity uint32
	var done bool
	err := s.db.QueryRow(`SELECT source_folder_id,source_uid,source_validity,cleanup_complete FROM move_uid_evidence WHERE message_id=? AND folder_id=?`, id, folderID).Scan(&source, &uid, &validity, &done)
	return source, uid, validity, done, err
}

// ConfirmMoveCleanup marks source cleanup complete only for the matching
// destination UID and generation. It does not itself verify remote state.
func (s *Store) ConfirmMoveCleanup(folderID string, validity uint32, uids map[string]uint32) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for id, uid := range uids {
		result, err := tx.Exec(`UPDATE move_uid_evidence SET cleanup_complete=1 WHERE message_id=? AND folder_id=? AND uid=? AND uid_validity=?`, id, folderID, uid, validity)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("copy evidence changed before cleanup confirmation")
		}
	}
	return tx.Commit()
}

// LiveMutationIDs excludes only explicit retained snapshots, never unresolved
// optimistic moves. Their history remains readable but has no server target.
func (s *Store) LiveMutationIDs(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM quarantined_repair_messages WHERE message_id=?`, id).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			out = append(out, id)
		}
	}
	return out, nil
}

// PendingProvenMoveIDs returns recovery candidates with recorded copy evidence.
// It does not confirm the destination exists or that source cleanup completed.
func (s *Store) PendingProvenMoveIDs(folderID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT m.id FROM messages m JOIN move_uid_evidence e ON e.message_id=m.id AND e.folder_id=m.folder_id WHERE m.folder_id=? AND m.uid<0`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ReattachRetiredRepairs restores a retired row only when its exact recorded UID
// appears in a listing from the same generation. Unknown identities stay snapshots.
func (s *Store) ReattachRetiredRepairs(folderID string, validity uint32, remote map[uint32]bool) ([]uint32, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.Query(`SELECT r.message_id,r.uid FROM retired_repair_uids r JOIN messages m ON m.id=r.message_id JOIN folders f ON f.id=r.folder_id WHERE r.folder_id=? AND r.uid_validity=? AND f.uid_validity=? AND m.folder_id=r.folder_id AND m.uid<0 AND m.id IN(SELECT message_id FROM quarantined_repair_messages) AND NOT EXISTS(SELECT 1 FROM messages live WHERE live.folder_id=r.folder_id AND live.uid=r.uid)`, folderID, validity, validity)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		id  string
		uid uint32
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.uid); err != nil {
			rows.Close()
			return nil, err
		}
		if remote[c.uid] {
			candidates = append(candidates, c)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	// A retired row missed flag changes below the old folder watermark. Reset
	// it transactionally so even a failed next fetch cannot skip reconciliation.
	if len(candidates) > 0 {
		if _, err = tx.Exec(`UPDATE folders SET flags_sync_modseq=0 WHERE id=?`, folderID); err != nil {
			return nil, err
		}
	}
	var restored []uint32
	for _, c := range candidates {
		if _, err = tx.Exec(`UPDATE messages SET uid=? WHERE id=?`, c.uid, c.id); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(`DELETE FROM retired_repair_uids WHERE message_id=?`, c.id); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(`DELETE FROM quarantined_repair_messages WHERE message_id=?`, c.id); err != nil {
			return nil, err
		}
		restored = append(restored, c.uid)
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return restored, nil
}
