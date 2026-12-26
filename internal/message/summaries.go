package message

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// Conversation summaries (PERF-SUMMARY-001,
// docs/plans/2026-12-02-conversation-summaries.md): one precomputed row per
// conversation per folder. Triggers only mark (folder, thread) keys dirty;
// RebuildDirtySummaries recomputes them in short background transactions.
// Summaries ignore whether the account is enabled; readers filter that.

// summaryAggregateSQL computes one conversation of one folder with the same
// visibility and aggregates as the list queries (buildConversationAggregateQueryFor).
// summaryAggregateSQL counts a message in a folder when its row is there or
// a Gmail ref puts it there. The ref test must stay a correlated EXISTS on
// the ref's message_id: an IN (SELECT … WHERE folder_id = ?) list is built
// per call from the whole folder and took 130 s instead of 28 ms for 300
// summaries on the owner's helper database (GMAIL-ONEROW-003a).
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
		WHERE m.account_id = ?1 AND COALESCE(m.thread_id, m.id) = ?2
		AND (+m.folder_id = ?3 OR EXISTS (SELECT 1 FROM gmail_message_refs r WHERE r.message_id = m.id AND r.folder_id = ?3))` + preferNativeGmailCopy
}

type summaryFolder struct {
	account    string
	recipients bool
}

// RebuildDirtySummaries recomputes up to max dirty conversation summaries in
// one short transaction and returns how many keys it processed. Folder counts
// are adjusted by the difference each summary makes, so they never need a
// full recount.
// It is the background path: it first waits, at most 2 s, while a user
// action is writing. Read-time catch-up calls rebuildDirtySummaries directly.
func (s *Store) RebuildDirtySummaries(ctx context.Context, max int) (int, error) {
	database.YieldToForeground(ctx, 2*time.Second)
	return s.rebuildDirtySummaries(ctx, max, nil)
}

// rebuildDirtySummaries limits the batch to folderIDs when given. Draining
// the whole queue for the first time marks the summaries built.
func (s *Store) rebuildDirtySummaries(ctx context.Context, max int, folderIDs []string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	query, args := `SELECT folder_id, thread_key FROM conversation_summary_dirty`, []any{}
	if len(folderIDs) > 0 {
		query += ` WHERE folder_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",") + `)`
		for _, id := range folderIDs {
			args = append(args, id)
		}
	}
	rows, err := tx.QueryContext(ctx, query+` LIMIT ?`, append(args, max)...)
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
		if folderIDs == nil && !s.summariesBuilt.Load() {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO summary_state (key, value) VALUES ('built', strftime('%Y-%m-%dT%H:%M:%SZ','now'))`); err != nil {
				return 0, err
			}
			if err := tx.Commit(); err != nil {
				return 0, err
			}
			s.summariesBuilt.Store(true)
		}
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

// maxReadRebuild bounds how many pending conversations a read brings up to
// date before serving summaries; more than this (the first build) falls back
// to the computed queries, or with one row per Gmail mail to summaries that
// are partly behind.
const maxReadRebuild = 200

// summariesReady reports whether summaries have been fully built once.
func (s *Store) summariesReady() bool {
	if s.summariesBuilt.Load() {
		return true
	}
	var n int
	if err := s.rdb.QueryRow(`SELECT COUNT(*) FROM summary_state WHERE key = 'built'`).Scan(&n); err != nil || n == 0 {
		return false
	}
	s.summariesBuilt.Store(true)
	return true
}

// summaryFilter maps a list filter onto summary columns. Filters that need
// the Later queues stay on the computed path for now.
func summaryFilter(filter string) (string, bool) {
	if strings.Contains(filter, "+") {
		clause := ""
		for _, part := range strings.Split(filter, "+") {
			if part == "" {
				continue
			}
			c, ok := summaryFilter(part)
			if !ok {
				return "", false
			}
			clause += c
		}
		return clause, true
	}
	switch filter {
	case "":
		return "", true
	case "unread":
		return " AND cs.unread_count > 0", true
	case "starred":
		return " AND cs.is_starred = 1", true
	case "attachments":
		return " AND cs.has_attachments = 1", true
	case "readLater", "replyLater":
		// Both names select either queue, as filterHavingClause does.
		return " AND " + summaryLaterCondition, true
	case "needsMe":
		return " AND (cs.unread_count > 0 OR " + summaryLaterCondition + ")", true
	}
	return "", false
}

const summaryLaterCondition = `(EXISTS (SELECT 1 FROM read_later_queue rl WHERE rl.account_id = cs.account_id AND rl.conversation_id = cs.thread_key)
	OR EXISTS (SELECT 1 FROM reply_later_queue rp WHERE rp.account_id = cs.account_id AND rp.conversation_id = cs.thread_key))`

const summarySnoozeClause = ` AND NOT EXISTS (SELECT 1 FROM snoozed_conversations sz WHERE sz.account_id = cs.account_id
	AND sz.conversation_id = cs.thread_key AND julianday(sz.wake_at) > julianday('now'))`

// prepareSummaryRead decides whether a read of folderIDs can be served from
// summaries and brings their pending changes up to date first. multi requires
// at most one folder per account, which keeps one conversation per row.
func (s *Store) prepareSummaryRead(ctx context.Context, folderIDs []string, filter string, multi bool) (string, bool, error) {
	clause, supported := summaryFilter(filter)
	if !supported || len(folderIDs) == 0 || s.computedReads.Load() || !s.summariesReady() {
		return "", false, nil
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
	args := make([]any, len(folderIDs))
	for i, id := range folderIDs {
		args[i] = id
	}
	if multi {
		var shared int
		if err := s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT account_id FROM folders WHERE id IN (`+in+`) GROUP BY account_id HAVING COUNT(*) > 1)`, args...).Scan(&shared); err != nil || shared > 0 {
			return "", false, err
		}
	}
	var dirty int
	if err := s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM conversation_summary_dirty WHERE folder_id IN (`+in+`)`, args...).Scan(&dirty); err != nil {
		return "", false, err
	}
	if dirty > maxReadRebuild && !s.gmailCopiesCollapsed() {
		return "", false, nil // the computed queries go by the row's folder, which is only one of a collapsed mail's labels
	}
	if dirty > 0 {
		if _, err := s.rebuildDirtySummaries(ctx, maxReadRebuild, folderIDs); err != nil {
			return "", false, err
		}
	}
	return clause, true, nil
}

// listFromSummaries serves a conversation list from summaries when possible.
func (s *Store) listFromSummaries(ctx context.Context, folderIDs []string, offset, limit int, sortOrder, filter string, multi bool) ([]*Conversation, bool, error) {
	clause, ok, err := s.prepareSummaryRead(ctx, folderIDs, filter, multi)
	if err != nil || !ok {
		return nil, false, err
	}
	list, err := s.readSummaries(ctx, folderIDs, clause, nil, offset, limit, sortOrder, multi)
	return list, err == nil, err
}

// pageFromSummaries is one page of a newest-first list after a cursor. It has
// the mail of each label; the rows' own folders name only one of them. Each
// folder is read by itself, in the order of its index: one query for several
// would sort every conversation in them.
func (s *Store) pageFromSummaries(ctx context.Context, folderAccount map[string]string, cur conversationCursor, limit int) ([]*Conversation, string, bool, error) {
	folderIDs := slices.Sorted(maps.Keys(folderAccount))
	clause, ok, err := s.prepareSummaryRead(ctx, folderIDs, "", len(folderIDs) > 1)
	if err != nil || !ok {
		return nil, "", false, err
	}
	var from time.Time
	if cur.Date != "" {
		if from, err = time.Parse(time.RFC3339Nano, cur.Date); err != nil {
			return nil, "", false, fmt.Errorf("malformed keyset cursor date: %w", err)
		}
	}
	page := []*Conversation{}
	for _, folderID := range folderIDs {
		after, args := clause, []any(nil)
		if cur.Date != "" {
			// At the cursor's own date the accounts and then the threads go in order.
			switch account := folderAccount[folderID]; {
			case account < cur.Account:
				after, args = clause+` AND cs.latest_date < ?`, []any{from.UTC()}
			case account > cur.Account:
				after, args = clause+` AND cs.latest_date <= ?`, []any{from.UTC()}
			default:
				after, args = clause+` AND cs.latest_date <= ? AND (cs.latest_date < ? OR cs.thread_key > ?)`, []any{from.UTC(), from.UTC(), cur.Thread}
			}
		}
		found, err := s.readSummaries(ctx, []string{folderID}, after, args, 0, limit+1, "newest", false)
		if err != nil {
			return nil, "", false, err
		}
		page = append(page, found...)
	}
	slices.SortFunc(page, func(a, b *Conversation) int {
		return cmp.Or(b.LatestDate.Compare(a.LatestDate), cmp.Compare(a.AccountID, b.AccountID), cmp.Compare(a.ThreadID, b.ThreadID))
	})
	if len(page) <= limit {
		return page, "", true, nil
	}
	page = page[:limit]
	last := page[limit-1]
	return page, EncodeConversationCursor(last.LatestDate.UTC().Format(time.RFC3339Nano), last.AccountID, last.ThreadID, "newest"), true, nil
}

func (s *Store) readSummaries(ctx context.Context, folderIDs []string, clause string, clauseArgs []any, offset, limit int, sortOrder string, multi bool) ([]*Conversation, error) {
	direction := "DESC"
	if sortOrder == "oldest" {
		direction = "ASC"
	}
	order := ` ORDER BY cs.latest_date ` + direction + `, cs.thread_key ASC`
	accounts := ` LEFT JOIN accounts a ON a.id = cs.account_id`
	if multi {
		order = ` ORDER BY cs.latest_date ` + direction + `, cs.account_id ASC, cs.thread_key ASC`
		accounts = ` JOIN accounts a ON a.id = cs.account_id AND a.enabled = 1`
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
	args := make([]any, 0, len(folderIDs)+len(clauseArgs)+2)
	for _, id := range folderIDs {
		args = append(args, id)
	}
	args = append(args, clauseArgs...)
	rows, err := s.rdb.QueryContext(ctx, `SELECT cs.thread_key, cs.subject, cs.snippet, cs.message_count, cs.unread_count, cs.has_attachments,
		cs.is_starred, cs.latest_date, cs.message_ids, cs.is_encrypted, cs.inbox_category, cs.participants_json, cs.account_id, cs.folder_id,
		COALESCE(a.name, ''), COALESCE(a.color, '')
		FROM conversation_summaries cs`+accounts+` WHERE cs.folder_id IN (`+in+`)`+clause+summarySnoozeClause+order+` LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Conversation{}
	for rows.Next() {
		c := &Conversation{}
		var latest, ids, participants string
		var attachments, starred, encrypted int
		if err := rows.Scan(&c.ThreadID, &c.Subject, &c.Snippet, &c.MessageCount, &c.UnreadCount, &attachments, &starred,
			&latest, &ids, &encrypted, &c.InboxCategory, &participants, &c.AccountID, &c.FolderID, &c.AccountName, &c.AccountColor); err != nil {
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

// countFromSummaries serves a conversation count from summaries when possible.
func (s *Store) countFromSummaries(ctx context.Context, folderIDs []string, filter string, multi bool) (int, bool, error) {
	clause, ok, err := s.prepareSummaryRead(ctx, folderIDs, filter, multi)
	if err != nil || !ok {
		return 0, false, err
	}
	accounts := ""
	if multi {
		accounts = ` JOIN accounts a ON a.id = cs.account_id AND a.enabled = 1`
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
	args := make([]any, len(folderIDs))
	for i, id := range folderIDs {
		args[i] = id
	}
	var n int
	if filter == "" || filter == "unread" {
		// Maintained folder counters minus active snoozes: constant time
		// instead of walking the folder's summaries.
		column, unreadOnly := "conversations", ""
		if filter == "unread" {
			column, unreadOnly = "unread_conversations", " AND cs.unread_count > 0"
		}
		countAccounts := ""
		if multi {
			countAccounts = ` JOIN folders f ON f.id = c.folder_id JOIN accounts a ON a.id = f.account_id AND a.enabled = 1`
		}
		var total, snoozed int
		if err := s.rdb.QueryRowContext(ctx, `SELECT COALESCE(SUM(c.`+column+`), 0) FROM folder_conversation_counts c`+countAccounts+` WHERE c.folder_id IN (`+in+`)`, args...).Scan(&total); err != nil {
			return 0, false, err
		}
		if err := s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM snoozed_conversations sz JOIN conversation_summaries cs
			ON cs.account_id = sz.account_id AND cs.thread_key = sz.conversation_id`+accounts+`
			WHERE cs.folder_id IN (`+in+`) AND julianday(sz.wake_at) > julianday('now')`+unreadOnly, args...).Scan(&snoozed); err != nil {
			return 0, false, err
		}
		return total - snoozed, true, nil
	}
	err = s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM conversation_summaries cs`+accounts+` WHERE cs.folder_id IN (`+in+`)`+clause+summarySnoozeClause, args...).Scan(&n)
	return n, err == nil, err
}

// SummaryDriftReport describes one drift check.
type SummaryDriftReport struct {
	Checked     int
	Mismatched  int
	CountsFixed int
	// Fields counts which summary fields differed, for the log.
	Fields   map[string]int
	Accounts []string
}

// CheckSummaryDrift recomputes a random sample of summaries (skipping keys
// already pending) and compares them with the stored rows, and checks the
// counters of a sample of folders against their summaries. Wrong summaries
// are queued for rebuilding together with every summary of their account;
// wrong counters are recomputed. A full rebuild is never run here.
func (s *Store) CheckSummaryDrift(ctx context.Context, sample, folderSample int) (SummaryDriftReport, error) {
	report := SummaryDriftReport{Fields: map[string]int{}}
	rows, err := s.rdb.QueryContext(ctx, `SELECT cs.folder_id, cs.account_id, cs.thread_key, cs.subject, cs.snippet, cs.message_count, cs.unread_count,
		cs.has_attachments, cs.is_starred, cs.latest_date, cs.message_ids, cs.is_encrypted, cs.inbox_category, cs.participants_json, f.folder_type
		FROM conversation_summaries cs JOIN folders f ON f.id = cs.folder_id
		WHERE NOT EXISTS (SELECT 1 FROM conversation_summary_dirty d WHERE d.folder_id = cs.folder_id AND d.thread_key = cs.thread_key)
		ORDER BY random() LIMIT ?`, sample)
	if err != nil {
		return report, err
	}
	type stored struct {
		folder, account, thread, subject, snippet, latest, ids, category, participants, kind string
		count, unread, attachments, starred, encrypted                                       int
	}
	var sampled []stored
	for rows.Next() {
		var r stored
		if err := rows.Scan(&r.folder, &r.account, &r.thread, &r.subject, &r.snippet, &r.count, &r.unread, &r.attachments, &r.starred,
			&r.latest, &r.ids, &r.encrypted, &r.category, &r.participants, &r.kind); err != nil {
			rows.Close()
			return report, err
		}
		sampled = append(sampled, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return report, err
	}
	type key struct{ folder, thread string }
	var wrong []key
	accounts := map[string]bool{}
	for _, r := range sampled {
		report.Checked++
		recipients := r.kind == "sent" || r.kind == "drafts"
		var (
			count, unread, attachments, starred, encrypted int
			subject, snippet, latest, ids, category        string
			raw                                            sql.NullString
		)
		if err := s.rdb.QueryRowContext(ctx, summaryAggregateSQL(recipients), r.account, r.thread, r.folder).Scan(
			&count, &subject, &snippet, &unread, &attachments, &starred, &latest, &ids, &encrypted, &category, &raw); err != nil {
			return report, err
		}
		var participants []Address
		if recipients {
			participants = parseAggregatedToListJSON(raw.String)
		} else {
			participants = parseParticipantsJSON(raw.String)
		}
		encoded, _ := json.Marshal(participants)
		diffs := map[string]bool{
			"exists": count == 0, "subject": subject != r.subject, "snippet": snippet != r.snippet, "message_count": count != r.count,
			"unread_count": unread != r.unread, "has_attachments": attachments != r.attachments, "is_starred": starred != r.starred,
			"latest_date": latest != r.latest, "message_ids": ids != r.ids, "is_encrypted": encrypted != r.encrypted,
			"inbox_category": category != r.category, "participants": string(encoded) != r.participants,
		}
		mismatch := false
		for field, differs := range diffs {
			if differs {
				report.Fields[field]++
				mismatch = true
			}
		}
		if mismatch {
			report.Mismatched++
			wrong = append(wrong, key{r.folder, r.thread})
			accounts[r.account] = true
		}
	}

	type counter struct {
		folder                       string
		total, unread, want, wantUnr int
	}
	var badCounters []counter
	crow, err := s.rdb.QueryContext(ctx, `SELECT c.folder_id, c.conversations, c.unread_conversations,
		(SELECT COUNT(*) FROM conversation_summaries cs WHERE cs.folder_id = c.folder_id),
		(SELECT COUNT(*) FROM conversation_summaries cs WHERE cs.folder_id = c.folder_id AND cs.unread_count > 0)
		FROM folder_conversation_counts c ORDER BY random() LIMIT ?`, folderSample)
	if err != nil {
		return report, err
	}
	for crow.Next() {
		var c counter
		if err := crow.Scan(&c.folder, &c.total, &c.unread, &c.want, &c.wantUnr); err != nil {
			crow.Close()
			return report, err
		}
		if c.total != c.want || c.unread != c.wantUnr {
			badCounters = append(badCounters, c)
		}
	}
	crow.Close()
	if len(wrong) == 0 && len(badCounters) == 0 {
		return report, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, k := range wrong {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key) VALUES (?, ?)`, k.folder, k.thread); err != nil {
			return report, err
		}
	}
	for account := range accounts {
		report.Accounts = append(report.Accounts, account)
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key)
			SELECT folder_id, COALESCE(thread_id, id) FROM messages WHERE account_id = ?`, account); err != nil {
			return report, err
		}
		// Leftover rows belong to no message, so only the summaries name them.
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key)
			SELECT folder_id, thread_key FROM conversation_summaries WHERE account_id = ?`, account); err != nil {
			return report, err
		}
	}
	for _, c := range badCounters {
		if _, err := tx.ExecContext(ctx, `UPDATE folder_conversation_counts SET conversations = ?, unread_conversations = ? WHERE folder_id = ?`, c.want, c.wantUnr, c.folder); err != nil {
			return report, err
		}
		report.CountsFixed++
	}
	return report, tx.Commit()
}

// ClearLeftoverSummaries queues the summaries of conversations that have no
// message in their folder any more, and returns how many there were. Until
// schema 95, deleting a Gmail message could leave them behind. It looks
// through the database once, without holding the write lock; after that it
// does nothing.
func (s *Store) ClearLeftoverSummaries(ctx context.Context) (int, error) {
	var done int
	if err := s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM summary_state WHERE key = 'leftovers_cleared'`).Scan(&done); err != nil || done > 0 {
		return 0, err
	}
	// Two lookups instead of COALESCE(thread_id, id): each has its own index,
	// which makes this seconds instead of many minutes in a large database.
	const inFolder = `(m.folder_id = cs.folder_id OR EXISTS (SELECT 1 FROM gmail_message_refs r WHERE r.message_id = m.id AND r.folder_id = cs.folder_id))`
	rows, err := s.rdb.QueryContext(ctx, `SELECT cs.folder_id, cs.thread_key FROM conversation_summaries cs
		WHERE NOT EXISTS (SELECT 1 FROM messages m WHERE m.thread_id = cs.thread_key AND `+inFolder+`)
		AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.id = cs.thread_key AND `+inFolder+`)`)
	if err != nil {
		return 0, err
	}
	var leftovers [][2]string
	for rows.Next() {
		var key [2]string
		if err := rows.Scan(&key[0], &key[1]); err != nil {
			rows.Close()
			return 0, err
		}
		leftovers = append(leftovers, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, key := range leftovers {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key) VALUES (?, ?)`, key[0], key[1]); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO summary_state (key, value) VALUES ('leftovers_cleared', strftime('%Y-%m-%dT%H:%M:%SZ','now'))`); err != nil {
		return 0, err
	}
	return len(leftovers), tx.Commit()
}

// MarkAllSummariesDirty queues every conversation (of one account, or all
// when accountID is empty) for rebuilding and resets folder counters to match
// the stored summaries, so counter deltas stay consistent while the
// background summarizer works through the queue in short batches.
func (s *Store) MarkAllSummariesDirty(ctx context.Context, accountID string) error {
	where, args := "", []any{}
	if accountID != "" {
		where, args = " WHERE account_id = ?", []any{accountID}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		`INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key) SELECT folder_id, COALESCE(thread_id, id) FROM messages` + where,
		`INSERT OR IGNORE INTO conversation_summary_dirty (folder_id, thread_key) SELECT folder_id, thread_key FROM conversation_summaries` + where,
		`DELETE FROM folder_conversation_counts WHERE folder_id IN (SELECT id FROM folders` + where + `)`,
		`INSERT INTO folder_conversation_counts (folder_id, conversations, unread_conversations)
		 SELECT folder_id, COUNT(*), SUM(CASE WHEN unread_count > 0 THEN 1 ELSE 0 END) FROM conversation_summaries` + where + ` GROUP BY folder_id`,
	} {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
