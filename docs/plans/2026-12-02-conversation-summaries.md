# Conversation summaries (PERF-SUMMARY-001)

Status: design approved by the owner on 2026-12-02 (ROADMAP "Helper
responsiveness and eventual consistency"). Implemented in #421 (review): background build, read path, drift check and repair. PR 3 below was replaced: a read first rebuilds up to 200 pending conversations of the viewed folders, so user actions need no synchronous summary code. This note turns
the approved plan into a concrete schema and order of work.

## Why

Measured on a copy of the owner's helper database (190k messages, two Gmail
accounts), after #415, #417, #418 and #419:

| View | Time today | Cause |
|---|---|---|
| Unread filter, 100k folder | 318–393 ms | `HAVING` over a full-folder `GROUP BY` |
| Conversation count, 100k folder | 196–257 ms | `COUNT` of grouped threads |
| Oldest-first lists | full-folder aggregate | keyset supports newest only |
| Unified Archive | offset path | merges physical and virtual listings |

Keyset pages (#418, #419) already make unfiltered newest-first lists cost
10–110 ms per page at any depth. Summaries remove the remaining
full-folder aggregations.

## What a list row is today

One row per `(folder, account, COALESCE(thread_id, id))`, computed from the
folder's visible messages:

- Visibility: `preferNativeGmailCopy` (hide a legacy IMAP copy when a native
  Gmail row for the same Message-ID exists in the same folder); Archive also
  hides messages present in that account's Inbox (`excludeInboxCopies`).
- Aggregates: `MIN(subject)`, `MAX(snippet)`, `COUNT(*)`, unread count,
  has-attachments, starred, `MAX(date)`, message IDs ordered by date,
  encrypted, `MAX(inbox_category)`, participants (senders; recipients for
  Sent and Drafts).
- Filters (`filterHavingClause`): unread, needsMe, readLater, replyLater and
  combinations; snoozed conversations are excluded until `wake_at`.

The summaries must reproduce exactly these rows. The parity test below is the
contract.

## Schema (migration 88)

```sql
CREATE TABLE conversation_summaries (
  folder_id TEXT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  account_id TEXT NOT NULL,
  thread_key TEXT NOT NULL,              -- COALESCE(thread_id, id)
  latest_date TEXT NOT NULL,
  subject TEXT, snippet TEXT,
  message_count INTEGER NOT NULL,
  unread_count INTEGER NOT NULL,
  has_attachments INTEGER NOT NULL, is_starred INTEGER NOT NULL,
  is_encrypted INTEGER NOT NULL, inbox_category TEXT,
  message_ids TEXT NOT NULL,             -- ordered as today
  participants_json TEXT NOT NULL,       -- already projected (senders/recipients)
  PRIMARY KEY (folder_id, thread_key)
);
CREATE INDEX idx_summaries_folder_date ON conversation_summaries(folder_id, latest_date DESC, thread_key);
CREATE INDEX idx_summaries_folder_unread ON conversation_summaries(folder_id, latest_date DESC) WHERE unread_count > 0;
CREATE TABLE conversation_summary_dirty (
  folder_id TEXT NOT NULL, thread_key TEXT NOT NULL,
  marked_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (folder_id, thread_key)
);
CREATE TABLE folder_conversation_counts (
  folder_id TEXT PRIMARY KEY REFERENCES folders(id) ON DELETE CASCADE,
  conversations INTEGER NOT NULL, unread_conversations INTEGER NOT NULL
);
```

Snooze and Later stay out of the table: they are small queue tables joined at
read time (`NOT EXISTS` against `snoozed_conversations`, `EXISTS` against the
Later queues) on the 50 candidate rows of a page, not on the folder.

Archive's `excludeInboxCopies` stays a read-time filter on the page's rows,
plus a dirty mark for the Archive summary whenever an Inbox membership of the
same Message-ID changes.

## Keeping summaries current

- **Dirty marking, not recomputing, on sync.** SQLite triggers on `messages`
  (insert, delete, and update of folder_id, thread_id, is_read, is_starred,
  date, subject, snippet, participants, Message-ID) `INSERT OR IGNORE` the old
  and new `(folder_id, thread_key)` into `conversation_summary_dirty`. A tiny
  write; no aggregation inside sync transactions.
- **Summarizer.** A helper goroutine at background priority (it calls
  `database.YieldToForeground`, #420) takes up to 200 dirty keys, recomputes
  each with today's aggregate query restricted to that thread (indexed by
  `idx_messages_account_conv`), upserts or deletes the summary and folder
  counts, and clears the keys, in one short transaction. Target lag: a few
  seconds.
- **User actions are synchronous.** The action executors (archive, move,
  read/unread, star, Later, delete) recompute the affected summaries in the
  same transaction as their message writes, so the list never shows a stale
  row for something the user just did. The trigger's dirty mark for those
  keys is then cleared in that same transaction.
- **Reads:** list = `SELECT ... FROM conversation_summaries WHERE folder_id IN
  (...) ORDER BY latest_date DESC LIMIT ?` with a keyset cursor (both sort
  orders); unread filter uses the partial index; counts read
  `folder_conversation_counts`. While a folder has dirty keys the list still
  serves summaries (eventually consistent by decision); counts may lag the
  same few seconds.

## Drift

- No periodic full rebuild (about 60 s of a core and long locks each time).
- Every 10 minutes the helper recomputes 200 random summaries plus every
  summary touched in the last hour, compares them with stored rows, fixes
  mismatches, logs a warning naming the folder type and fields that differed,
  and if any mismatch was found marks that account's folders dirty for a
  chunked sweep (1000 keys per transaction, yielding between chunks).
- `postilaatikko-helper repair-summaries [--account ID]` does the same sweep
  on demand.

## Migration and rollout

- Migration 88 creates the tables and marks every `(folder_id, thread_key)`
  dirty (one `INSERT ... SELECT DISTINCT`). The helper builds summaries
  before serving, chunked, logging progress; estimate 30–60 s on the owner's
  190k messages. Measure on the Cube database copy before release.
- List and count handlers switch to summaries only after the folder's initial
  build is complete (a per-folder `summaries_ready` flag); until then the
  current keyset/offset paths serve.
- Update the helper before desktops: the desktop does not read the table.

## Tests (red first)

1. Parity: for fixtures covering Inbox, Archive (inbox copies), Sent/Drafts
   (recipients), native Gmail plus legacy IMAP copies, snoozed, Later, and
   every filter, summary-backed pages equal today's computed pages.
2. Every write path (sync upsert, prune, move, archive, read, star, delete,
   thread re-link) marks the right keys; summarizer output equals parity.
3. User actions update their summary in the same transaction (a read inside
   that transaction sees the new row).
4. Drift check detects and fixes a hand-corrupted row and marks the account.
5. Migration on a copy of a real-sized fixture completes within budget and is
   resumable after a crash mid-build.

## Order of PRs

1. Migration, triggers, summarizer, parity tests (no read path change).
2. Read path for lists and counts behind `summaries_ready`, benchmark on the
   Cube copy.
3. Synchronous summary updates in user actions.
4. Drift check and `repair-summaries`.
