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

## Step 1 result (GMAIL-ONEROW-001, 2026-12-10)

`scripts/onerow/collapse_copy.sql` run on a copy of the Cube helper
database (online `.backup`, 112 s), at `nice 19` / idle I/O priority while
the live helper kept running:

| Measure | Result |
|---|---|
| Wall time, whole script incl. VACUUM | 4 min 33 s |
| Largest steps | FTS rebuild 80 s, choosing canonical rows 42 s, memberships 33 s, VACUUM 27 s, deleting copies 23 s |
| Peak memory | 25 MB |
| Message rows | 874,720 -> 403,996 |
| Membership rows | 874,720 (one per label) |
| File size | 3.06 GB -> 1.48 GB (-52 %) |
| Folders whose total changed | 0 |
| Copies disagreeing on read / star / attachment | 2 / 0 / 22 |
| Unread-count drift across folders | 2 (exactly the 2 read disagreements) |

Conclusions:

- The migration fits the plan: under five minutes on the Celeron at lowest
  priority, before serving, with the helper's usual pre-migration copy as
  the backup (needs about one database size of free disk).
- Folder totals are reproduced exactly by memberships. The only differences
  are 2 read flags and 22 attachment flags where copies had already drifted
  apart; the migration takes "attachment on any copy" (as #522 does) and
  the canonical copy's read state.
- Not measured yet, left for step 3: `conversation_summaries` (638 MB) was
  not rebuilt here, so its size after the change is unknown; list and
  search results were compared only as per-folder totals, not row by row.
- The desktop database question stays open; the MacBook copy has the same
  shape (872k rows, 492k messages).

## Plan change: step 2 dropped (2026-12-10)

Checked on the Cube copy: `gmail_message_refs` already holds exactly one
row per (account, label folder, Gmail id); every one of the 874,720 message
rows has its ref, and no ref disagrees with its message on folder or
account. All writers (sync, moves, deletes) already maintain it, and the
summary triggers watch it. A separate dual-written `message_folders`
table would duplicate it, so:

- **Step 2 is dropped.** `gmail_message_refs` is the membership table.
- **Step 3** moves readers to join `gmail_message_refs` and group by
  `(account_id, provider_id)` instead of counting message rows.
- **Step 4** relaxes `gmail_message_refs.message_id UNIQUE`, points every
  ref of a Gmail id at one canonical row and deletes the other rows. The
  per-folder UID moves onto the ref row at that point.

## Step 3b: virtual folders (2026-12-11)

Measured on the Cube copies (`orig.db` today, `mig.db` collapsed), warm,
same aggregates (per-conversation count, unread, latest date):

| Virtual folder | Today | Union of refs + rows, before collapse | Set of member ids, after collapse |
|---|---|---|---|
| Gmail ilman github (234 folders) | 3.5 s | 8.7 s | 4.4 s |
| Lukematon / Peliteoria (78 folders) | 2.8 s | 2.0 s | 1.1 s |

Conversations are identical in every case. After the collapse a message in
several selected folders counts once (today each copy counts).

Decision: queries switch on a database flag, `summary_state` key
`gmail_onerow_collapsed`, which step 4 sets. Before it, today's folder-index
query stays (exact and fastest on copies). After it, the scope is
`m.id IN (refs of the selected folders UNION ALL rows in them)`. Shapes that
lost: driving from refs with a planner-chosen order (11 s), scanning all
messages with a per-row `EXISTS` (60 s), and a per-call `IN` list inside a
correlated query (see 3a).

## Step 4: the migration (2026-12-12)

`message.CollapseGmailCopies` runs in one transaction. It keeps one row per
Gmail id (the copy with a body, else Drafts/Inbox/Sent), turns every label
into a `gmail_message_refs` row (message_id no longer unique), moves
dependents, deletes the copies, rebuilds FTS, puts each row in its
Drafts/Inbox/Sent label when it has one, queues every summary, and sets
`gmail_onerow_collapsed`. The helper runs it at start only when
`gmail-onerow-collapse.request` is in its data directory: it first writes
`aerion.db.pre-onerow` (`VACUUM INTO`, refuses if that file exists),
rebuilds summaries before serving, then VACUUMs, and renames the request
to `.done` or `.failed` with the outcome.

Trial with the service's own code (`scripts/onerow/trial`) on a fresh copy
of the Cube database, 2026-12-12, nice 19 / idle I/O:

| Measure | Result |
|---|---|
| Rows | 934,093 -> 443,913 (refs 934,093) |
| Collapse transaction | 8 min 59 s |
| Summary rebuild | 10 min 16 s |
| Folders whose membership total changed | 0 of 393 |
| Largest label: count / search "kokous" | 79,915 conversations; 0 ms / 57 ms |
| Peak memory | 250 MB |

Expect the helper to be unavailable about 25 minutes (backup, collapse,
summaries, VACUUM). Writers and readers before this point (3a-3d, 4a, 4b)
switch on the flag, so they must ship before the request file is created.
