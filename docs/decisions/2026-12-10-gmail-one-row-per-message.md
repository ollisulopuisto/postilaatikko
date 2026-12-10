# One row per Gmail message (design draft, 2026-12-10)

Status: direction approved by the owner on 2026-12-10 ("yes u should").
This document is the design for review; no code has been written yet.

## Problem

Gmail sync stores a full `messages` row for every label a message carries:
its All Mail copy, its Inbox copy and one per user label. Measured read-only
on 2026-12-10:

| Database | rows in `messages` | distinct messages | extra copies |
|---|---|---|---|
| Helper on the Cube (`/mnt/ssd/postilaatikko/data/aerion.db`, 2.9 GB) | 874,634 | 403,885 | 54 % |
| Owner's MacBook (`~/Library/Application Support/Aerion/aerion.db`) | 872,151 | 492,458 | 44 % |

On the Cube, user-label folders hold 830,633 rows, All Mail 10,407. Bodies
are small (most messages are headers-only, a few MB in total), so the cost
is rows, not bodies. Largest objects on the Cube:

| Object | MB |
|---|---|
| `messages` (without bodies) | 828 |
| `conversation_summaries` | 638 |
| `messages_fts_data` | 182 |
| `gmail_message_refs` + its two indexes | 402 |
| `messages` indexes (account_conv, folder_date_conv, thread, message_id, …) | ~670 |

Every copy is synced, indexed, counted and summarized. Copies also cause
bugs where a thread picks the wrong copy: the attachment flag lost on the
All Mail copy (#522) and drafts that could not be opened from the All Mail
copy (#529, #531). `internal/message/thread_copies.go` exists only to hide
copies.

`gmail_message_refs` already has one row per (label folder, Gmail id)
and 403,945 distinct Gmail ids on the Cube, so every copy is a Gmail label
copy. Plain IMAP accounts are out of scope: a message in two IMAP folders
really is two messages with separate UIDs and flags.

## Target model (Gmail accounts only)

- `messages`: one row per (account, Gmail provider id). Holds headers, body,
  flags (Gmail flags are per message, not per label) and the thread.
- `message_folders(message_id, folder_id, uid)`: membership, one thin row
  per label. Primary key `(folder_id, message_id)`; index on `message_id`.
  `uid` keeps the synthetic per-folder UID that native sync assigns, for code
  that still addresses a folder copy.
- `gmail_message_refs` collapses to `(account_id, provider_id) -> message_id`.
- `conversation_summaries` stays per folder (a folder list needs its own
  latest date and counts), but is built from memberships instead of copies.
- Attachments, FTS, Later marks, virtual-folder caches and undo records
  point at the single message row.

Expected effect: `messages`, its indexes and FTS shrink by roughly half on
the Cube. The membership table costs about 875k narrow rows (tens of MB).
Size and timing are estimates until step 1 measures them.

## Steps (one PR each, behind the helper-first update order)

1. **Measure on a copy.** Script the migration against a copy of the Cube
   database: wall time on the Celeron, peak disk, final size, and a diff of
   every list/count/search result before and after. No product code.
2. **Membership table, dual-written.** Gmail sync and actions write
   `message_folders` alongside today's copies. Nothing reads it yet. A
   consistency check compares it with the copies.
3. **Readers move to memberships.** Lists, counts, summaries, thread reads,
   search and virtual folders join through `message_folders`, behind a
   setting, compared against the copy path on the owner's data.
4. **Collapse copies.** Migration keeps one row per Gmail id (the one with a
   downloaded body, else the Drafts/Inbox copy), repoints every foreign key,
   deletes the rest, rebuilds FTS and summaries in chunks. Backup first
   (pre-migration copy as for schema 88, plus the nightly restic run).
5. **Remove copy handling.** `DeduplicateThreadMessages`, the attachment
   flag merge (#522) and the All Mail -> Drafts tracing (#529, #531) go.

## Risks and open questions

- Actions are already label edits on Gmail (archive = remove INBOX), so
  they map to membership changes; undo must restore memberships, not rows.
- Desktop/helper version skew: the helper migrates first; a desktop older
  than step 3 must keep working against it (API shapes do not change).
- Migration time on the Cube: summaries took 30-60 s for 190k messages;
  ~400k messages plus FTS is likely several minutes, so it runs before
  serving with progress in the log, like schema 88.
- Does the desktop's own database (MacBook) need the same migration, or
  is it only a cache that can be rebuilt from the helper? To decide in step 1.
- Overlaps PERF-LIST-KEYSET-001: unified All Mail/Archive keyset paging was
  blocked by label copies; it becomes straightforward after step 4.
