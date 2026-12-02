package message

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// Conversation summaries (PERF-SUMMARY-001,
// docs/plans/2026-12-02-conversation-summaries.md): one precomputed row per
// conversation per folder. Triggers only mark (folder, thread) keys dirty;
// RebuildDirtySummaries recomputes them in short background transactions.
// Summaries ignore whether the account is enabled; readers filter that.

// summaryAggregateSQL computes one conversation of one folder with the same
// visibility and aggregates as the list queries (buildConversationAggregateQueryFor).
func summaryAggregateSQL(recipients bool) string {
	// Newest message first, so the first participant is the latest sender
	// (or recipient) as the list shows it; SQLite leaves aggregate order
	// undefined otherwise.
	participants := `json_group_array(DISTINCT json_object('name', m.from_name, 'email', m.from_email) ORDER BY m.date DESC, m.id DESC)`
	if recipients {
		participants = `json_group_array(json(m.to_list) ORDER BY m.date DESC, m.id DESC)`
	}
	return `SELECT COUNT(*), COALESCE(MIN(m.subject), ''), COALESCE(MAX(m.snippet), ''),
		COALESCE(SUM(CASE WHEN m.is_read = 0 THEN 1 ELSE 0 END), 0),
		COALESCE(MAX(CASE WHEN m.has_attachments = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(MAX(CASE WHEN m.is_starred = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(MAX(m.date), ''),
		COALESCE(GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC), ''),
		COALESCE(MAX(CASE WHEN m.smime_encrypted = 1 OR m.pgp_encrypted = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(MAX(m.inbox_category), ''),
		` + participants + `
		FROM messages m
		WHERE m.account_id = ? AND COALESCE(m.thread_id, m.id) = ? AND +m.folder_id = ?` + preferNativeGmailCopy
}

type summaryFolder struct {
	account    string
	recipients bool
}

// RebuildDirtySummaries recomputes up to max dirty conversation summaries in
// one short transaction and returns how many keys it processed. Folder counts
// are adjusted by the difference each summary makes, so they never need a
// full recount.
func (s *Store) RebuildDirtySummaries(ctx context.Context, max int) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT folder_id, thread_key FROM conversation_summary_dirty LIMIT ?`, max)
	if err != nil {
		return 0, err
	}
	type key struct{ folder, thread string }
	var keys []key
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.folder, &k.thread); err != nil {
			rows.Close()
			return 0, err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}

	folders := map[string]*summaryFolder{}
	countDelta := map[string][2]int{}
	for _, k := range keys {
		f, seen := folders[k.folder]
		if !seen {
			var account, kind string
			err := tx.QueryRowContext(ctx, `SELECT account_id, folder_type FROM folders WHERE id = ?`, k.folder).Scan(&account, &kind)
			if err != nil && err != sql.ErrNoRows {
				return 0, err
			}
			if err == nil {
				f = &summaryFolder{account: account, recipients: kind == "sent" || kind == "drafts"}
			}
			folders[k.folder] = f
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_summary_dirty WHERE folder_id = ? AND thread_key = ?`, k.folder, k.thread); err != nil {
			return 0, err
		}
		if f == nil { // folder deleted: its summaries went with it (ON DELETE CASCADE)
			continue
		}

		var oldUnread sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT unread_count FROM conversation_summaries WHERE folder_id = ? AND thread_key = ?`, k.folder, k.thread).Scan(&oldUnread)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
		existed := err == nil
		var (
			count, unread, attachments, starred, encrypted int
			subject, snippet, latest, ids, category        string
			participantsRaw                                sql.NullString
		)
		if err := tx.QueryRowContext(ctx, summaryAggregateSQL(f.recipients), f.account, k.thread, k.folder).Scan(
			&count, &subject, &snippet, &unread, &attachments, &starred, &latest, &ids, &encrypted, &category, &participantsRaw); err != nil {
			return 0, fmt.Errorf("summarize conversation: %w", err)
		}
		delta := countDelta[k.folder]
		if count == 0 {
			if existed {
				if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_summaries WHERE folder_id = ? AND thread_key = ?`, k.folder, k.thread); err != nil {
					return 0, err
				}
				delta[0]--
				if oldUnread.Int64 > 0 {
					delta[1]--
				}
			}
			countDelta[k.folder] = delta
			continue
		}
		var participants []Address
		if f.recipients {
			participants = parseAggregatedToListJSON(participantsRaw.String)
		} else {
			participants = parseParticipantsJSON(participantsRaw.String)
		}
		participantsJSON, err := json.Marshal(participants)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_summaries
			(folder_id, account_id, thread_key, latest_date, subject, snippet, message_count, unread_count, has_attachments, is_starred, is_encrypted, inbox_category, message_ids, participants_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(folder_id, thread_key) DO UPDATE SET account_id = excluded.account_id, latest_date = excluded.latest_date,
			subject = excluded.subject, snippet = excluded.snippet, message_count = excluded.message_count, unread_count = excluded.unread_count,
			has_attachments = excluded.has_attachments, is_starred = excluded.is_starred, is_encrypted = excluded.is_encrypted,
			inbox_category = excluded.inbox_category, message_ids = excluded.message_ids, participants_json = excluded.participants_json`,
			k.folder, f.account, k.thread, latest, subject, snippet, count, unread, attachments, starred, encrypted, category, ids, string(participantsJSON)); err != nil {
			return 0, err
		}
		if !existed {
			delta[0]++
		}
		was, now := existed && oldUnread.Int64 > 0, unread > 0
		if was != now {
			if now {
				delta[1]++
			} else {
				delta[1]--
			}
		}
		countDelta[k.folder] = delta
	}
	for folderID, delta := range countDelta {
		if delta == [2]int{} {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO folder_conversation_counts (folder_id, conversations, unread_conversations) VALUES (?, ?, ?)
			ON CONFLICT(folder_id) DO UPDATE SET conversations = conversations + excluded.conversations,
			unread_conversations = unread_conversations + excluded.unread_conversations`, folderID, delta[0], delta[1]); err != nil {
			return 0, err
		}
	}
	return len(keys), tx.Commit()
}

// ConversationSummaries returns a folder's stored summaries newest first, in
// the same order as the computed list (latest date, then thread key).
func (s *Store) ConversationSummaries(folderID string) ([]*Conversation, error) {
	rows, err := s.rdb.Query(`SELECT thread_key, subject, snippet, message_count, unread_count, has_attachments, is_starred,
		latest_date, message_ids, is_encrypted, inbox_category, participants_json, account_id, folder_id
		FROM conversation_summaries WHERE folder_id = ? ORDER BY latest_date DESC, thread_key ASC`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Conversation
	for rows.Next() {
		c := &Conversation{}
		var latest, ids, participants string
		var attachments, starred, encrypted int
		if err := rows.Scan(&c.ThreadID, &c.Subject, &c.Snippet, &c.MessageCount, &c.UnreadCount, &attachments, &starred,
			&latest, &ids, &encrypted, &c.InboxCategory, &participants, &c.AccountID, &c.FolderID); err != nil {
			return nil, err
		}
		c.HasAttachments, c.IsStarred, c.IsEncrypted = attachments == 1, starred == 1, encrypted == 1
		c.LatestDate = parseTimeString(latest)
		if ids != "" {
			c.MessageIDs = strings.Split(ids, ",")
		}
		if err := json.Unmarshal([]byte(participants), &c.Participants); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// FolderConversationCounts returns the maintained conversation and unread
// conversation counts of a folder.
func (s *Store) FolderConversationCounts(folderID string) (total, unread int, err error) {
	err = s.rdb.QueryRow(`SELECT conversations, unread_conversations FROM folder_conversation_counts WHERE folder_id = ?`, folderID).Scan(&total, &unread)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return total, unread, err
}
