-- GMAIL-ONEROW-001: measure collapsing Gmail label copies on a COPY of a
-- helper database. Never run this against a live database.
-- Usage: sqlite3 copy.db < collapse_copy.sql   (prints per-step timings)
.timer on
.bail on
PRAGMA journal_mode=WAL;
PRAGMA synchronous=OFF;
PRAGMA foreign_keys=OFF;
PRAGMA temp_store=FILE;

-- 0. Baseline per-folder counts, to compare with memberships afterwards.
CREATE TABLE onerow_before AS
  SELECT folder_id, COUNT(*) AS total, SUM(is_read=0) AS unread FROM messages GROUP BY folder_id;

-- 1. Pick one canonical row per (account, Gmail id): a downloaded body
--    first, then the Drafts, Inbox, Sent copy, then any; ties by id.
CREATE TABLE onerow_map (copy_id TEXT PRIMARY KEY, canonical_id TEXT NOT NULL) WITHOUT ROWID;
INSERT INTO onerow_map
SELECT r.message_id, FIRST_VALUE(r.message_id) OVER (
  PARTITION BY r.account_id, r.provider_id
  ORDER BY m.body_fetched DESC,
           CASE f.folder_type WHEN 'drafts' THEN 0 WHEN 'inbox' THEN 1 WHEN 'sent' THEN 2 ELSE 3 END,
           m.id)
FROM gmail_message_refs r JOIN messages m ON m.id = r.message_id JOIN folders f ON f.id = r.folder_id;
SELECT COUNT(*) AS copies, COUNT(DISTINCT canonical_id) AS canonical FROM onerow_map;

-- 2. Memberships: one thin row per label, keeping the folder's UID.
CREATE TABLE message_folders (
  folder_id TEXT NOT NULL, message_id TEXT NOT NULL, uid INTEGER NOT NULL,
  PRIMARY KEY (folder_id, message_id)) WITHOUT ROWID;
INSERT OR IGNORE INTO message_folders
  SELECT m.folder_id, mp.canonical_id, m.uid FROM messages m JOIN onerow_map mp ON mp.copy_id = m.id;
CREATE INDEX idx_message_folders_message ON message_folders(message_id);

-- 3. How often do copies of one message disagree on flags? (Gmail flags
--    are per message, so any disagreement is sync drift.)
SELECT SUM(read_mix) AS read_disagree, SUM(star_mix) AS star_disagree, SUM(att_mix) AS attachment_disagree FROM (
  SELECT MIN(m.is_read)<>MAX(m.is_read) AS read_mix, MIN(m.is_starred)<>MAX(m.is_starred) AS star_mix,
         MIN(m.has_attachments)<>MAX(m.has_attachments) AS att_mix
  FROM messages m JOIN onerow_map mp ON mp.copy_id = m.id GROUP BY mp.canonical_id HAVING COUNT(*) > 1);

-- 4. Merge flags onto the canonical row (attachment flag from any copy, #522).
UPDATE messages SET has_attachments = 1
 WHERE has_attachments = 0 AND id IN (
   SELECT mp.canonical_id FROM onerow_map mp JOIN messages c ON c.id = mp.copy_id WHERE c.has_attachments = 1);

-- 5. Repoint dependents to the canonical row.
UPDATE OR IGNORE attachments SET message_id = (SELECT canonical_id FROM onerow_map WHERE copy_id = attachments.message_id)
 WHERE message_id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id);
UPDATE OR IGNORE message_list_ids SET message_id = (SELECT canonical_id FROM onerow_map WHERE copy_id = message_list_ids.message_id)
 WHERE message_id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id);

-- 6. Collapse gmail_message_refs to (account, Gmail id) -> message.
CREATE TABLE gmail_message_refs_onerow (
  account_id TEXT NOT NULL, provider_id TEXT NOT NULL, message_id TEXT NOT NULL UNIQUE,
  PRIMARY KEY (account_id, provider_id)) WITHOUT ROWID;
INSERT OR IGNORE INTO gmail_message_refs_onerow
  SELECT r.account_id, r.provider_id, mp.canonical_id FROM gmail_message_refs r JOIN onerow_map mp ON mp.copy_id = r.message_id;
DROP TRIGGER IF EXISTS summaries_mark_gmail_ref_insert;
DROP TRIGGER IF EXISTS summaries_mark_gmail_ref_delete;
DROP TABLE gmail_message_refs;
ALTER TABLE gmail_message_refs_onerow RENAME TO gmail_message_refs;

-- 7. Delete the copies. Summaries are rebuilt afterwards and FTS is rebuilt
--    in one pass, so their per-row triggers are dropped first.
DROP TRIGGER IF EXISTS summaries_mark_insert;
DROP TRIGGER IF EXISTS summaries_mark_delete;
DROP TRIGGER IF EXISTS summaries_mark_update;
DROP TRIGGER IF EXISTS messages_fts_insert;
DROP TRIGGER IF EXISTS messages_fts_delete;
DROP TRIGGER IF EXISTS messages_fts_update;
DROP TRIGGER IF EXISTS retain_receipt_before_prune;
DELETE FROM attachments WHERE message_id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id);
DELETE FROM message_list_ids WHERE message_id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id);
DELETE FROM messages WHERE id IN (SELECT copy_id FROM onerow_map WHERE copy_id <> canonical_id);
INSERT INTO messages_fts(messages_fts) VALUES('rebuild');

-- 8. Check: memberships reproduce every folder's total; unread may differ
--    only where copies disagreed in step 3.
SELECT COUNT(*) AS folders_with_total_mismatch FROM onerow_before b
  LEFT JOIN (SELECT folder_id, COUNT(*) AS total FROM message_folders GROUP BY folder_id) a USING (folder_id)
 WHERE COALESCE(a.total, 0) <> b.total;
SELECT SUM(ABS(b.unread - COALESCE(a.unread, 0))) AS unread_count_drift FROM onerow_before b
  LEFT JOIN (SELECT mf.folder_id, SUM(m.is_read = 0) AS unread FROM message_folders mf JOIN messages m ON m.id = mf.message_id GROUP BY mf.folder_id) a USING (folder_id);
SELECT COUNT(*) AS messages_after FROM messages;

DROP TABLE onerow_before;
DROP TABLE onerow_map;
PRAGMA wal_checkpoint(TRUNCATE);
VACUUM;
