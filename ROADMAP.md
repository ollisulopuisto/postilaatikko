# Roadmap

### Frozen message index (2026-11-18)

Owner-approved: freeze every loaded row and its inbox card until a deliberate action changes the message set or context. Selecting, reading and incoming mail do not re-sort. Explicit mutations, compose/reply/forward, view/filter changes and refresh may reconcile. A counted pending-change pill offers immediate reconciliation; plain folders follow the same rule. This supersedes releasing the selected-row pin when another conversation is selected.

O6 selection actions are implemented in PR #324 and included in the current DMG. Live-mailbox verification is still open: Olli reported that his installed Postilaatikko showed the old selection UI, so confirm which build is installed before closing that check.

Planned, in flight, open questions, and parked items for this fork. Done items are marked with the version that shipped them. Suitable changes are intended to be proposed upstream to Eterno Mail after they are stable.

## Product direction

### Triage workspace navigation (updated 2026-11-17)

Approved single Later pile: Read Later and Reply Later become one manual mark on every UI surface. Reading does not remove it. Existing memberships are shown as a deduplicated union, without schema migration or rewriting legacy Gmail labels. New marks use the existing read-later path; explicit removal clears both old flags.

The mail workspace uses three columns: a thin, persistent favorites/queue rail; one medium context column; and a wide reader. The context column has one row of All, Unread, and Later toggles at its top. It accordion-switches between folder browsing and the selected folder's messages; selecting a folder reveals its messages in that same column, and a clear back/collapse action returns to folders. Tabs represent individual open emails only and sit above the reader; switching tabs keeps the rail and context column visible and restores the corresponding folder/message context. A preference may auto-hide the context column when no conversation is open, with the rail remaining visible and hover revealing the column. While reading mail on desktop (768px and wider), keep the message index beside the reader; only phone layouts and explicit focus mode use a full-window reader. This supersedes the simultaneous folder sidebar + message-list columns in the main mail workspace.

The goal is a strong personal email client for one person using multiple accounts. Keep Gmail API support advancing where it improves Gmail, while preserving IMAP and other existing provider paths. Spark and Gmail remain interaction references; the accepted conversation/navigation design also borrows selected ideas from Spike, HEY, Shortwave, Unibox, MailMate and Superhuman. Keep the focus on one person's mail and workflows.

### Needs me (2026-11-20)

Needs me is unread OR the manual Later mark, available within every selected folder. All folders is the default aggregate across enabled accounts, excluding Spam, Sent, Drafts, Archive, Trash, All Mail and hidden folders. Snoozed conversations stay out until due, and reading never removes Later. Existing saved navigation is preserved. A configurable exclusion editor is not part of this first slice.

### Provider direction (updated 2026-11-03)

Keep IMAP support. The app now feels faster, so the earlier CPU/memory concern is not a reason to remove a working provider path. Pause IMAP retirement, provider migration, and Gmail-only setup changes. Continue measured performance work only when it helps diagnose a reproduced issue. Gmail-native features such as server search, labels, history refresh, and filters can continue incrementally for Gmail accounts, with IMAP retained for supported accounts and fallback paths. Revisit provider retirement only after new evidence and an explicit product decision. The Gmail-only transition queue in TASKS.md is deferred, not active.

### Always-on mail service (2026-11-06, updated 2026-11-11, 2026-11-25)

Decision 2026-11-25 (owner), supersedes the deprecation path in the
2026-11-11 note below for the user-operated case: the helper is always the
mailbox owner. The DMG installs and starts it on localhost by default; the
same helper can instead run on the user's own other computer (macOS or
Linux), and the desktop connects to it the same way. Localhost is a
configuration of remote mode, not a separate desktop-owned mode. The
mailbox-service mode is therefore not deprecated for one user's own
machines; the zero-knowledge design still governs any hosted multi-tenant
service. Priorities: streamlined pairing (one-time code, no CLI token
copying), a first-class Linux helper service, and remote/local feature
parity. Moving existing data between computers is deferred. The
`HOSTED-SERVER-*` work continues. Queue: `HELPER-*` rows in TASKS.md.

Responsibility split (same decision): the helper is the core and does the
heavy work in its own concurrent Go process (sync, filters, moves, search,
scheduled delivery, mailbox mutations); the desktop renders and holds device
state (preferences, content policy, certificate trust). Undo follows that
split: composer text edits and the composer's Undo Send countdown are
desktop state; folder/message operations are undone through the helper's
durable undo history, with no redo.

Small slices for lighter models (Easy, one area each; details and
dependencies in TASKS.md):

- Linux helper: `HELPER-LINUX-UNIT-001` (systemd unit renderer),
  `-INSTALL-001`, `-CONTROL-001`, `-MIGRATION-001`, `-DOCS-001`, `-SMOKE-001`.
- Pairing: implemented in `HELPER-PAIRING-001` (Review, 2026-12-01):
  `postilaatikko-helper setup` + desktop "Pair with a helper". Open:
  external crypto review, QR code, certificate rotation, revoke button.
- Parity: `HELPER-PARITY-DOCS-001`, `-INVENTORY-001`, `-TEST-001`,
  `-SNOOZED-001`, `-GUARDS-001`.
- Always-helper: `HELPER-ALWAYS-AUTOINSTALL-001`.

Keep for a stronger model and review: the pairing handshake's external
crypto review, per-account archive and S/MIME/PGP in remote mode, the
localhost-as-remote cutover and removing the desktop's mailbox-database
paths.


Update 2026-11-11: the single-user, user-operated trusted service below still
stands (first deployment: Send Later-only on the owner's Mac Studio,
`--no-sync`). The *hosted, multi-tenant* direction is replaced by the
zero-knowledge design in
[docs/plans/2026-11-11-zero-knowledge-server.md](docs/plans/2026-11-11-zero-knowledge-server.md):
if a hosted service is built, the server must not hold the mailbox - mail and
provider credentials stay on client devices, the server keeps only the Send
Later helper role plus optional TTL'd device-transfer envelopes. Whether a
hosted helper may deliver scheduled mail itself (it would then hold sending
credentials) is an open owner decision in that document. The
mailbox-service mode (a helper holding mailbox data for remote desktops) is
therefore on a deprecation path: opt-in first, retired when usage reaches
zero. Do not start new work that expands server-held mail storage; whether
the already open `HOSTED-SERVER-*` tasks are finished or frozen is an open
owner decision (section 22 of the design). The paragraphs below describe the
single-user trusted helper only.

Build one always-on service/core that owns mailbox change detection, persisted cross-account filtering and safe moves, and scheduled delivery while the desktop UI is closed. The desktop and remote clients should call the same service operations; localhost and user-operated Mac Studio/VPS deployments are configurations of one implementation, not forks. Reuse the current sync, filter/move, and scheduled-send logic where their lifecycle and storage contracts fit. Keep routine sync header/flag-only and body fetch explicit. Make the client feel immediate with bounded header-page queries, a presentation cache, targeted change events, and body fetch only when needed; service ownership should remove background work from the UI without adding full-folder reloads.

The first deployment is user-operated: normally localhost, with optional self-hosting on the user's Mac Studio or VPS. Postilaatikko Cloud is deferred and may never be built. The service host is trusted with account authorization and, for scheduled delivery, prepared message content; do not describe host-readable data as end-to-end encrypted. Specify device authentication, credential/key storage, revocation, retention, backup, delivery ambiguity and recovery before remote access. Avoid independent desktop/service sync owners or duplicated filter/move logic; define a single service lifecycle and database ownership before moving operations behind the API. The background service has an independent OS-managed lifecycle: quitting the desktop must not stop it, so it can keep sync, cross-account filters, and scheduled delivery running with a headless footprint.

Private-key custody for S/MIME and PGP in remote mode (decided 2026-11-13): keys stay on the user's device by default; helper-held keys are an explicit per-account opt-in that shows a clear security warning first and is never a silent migration. The opt-in is a later slice behind the device-local work. See [the remote crypto parity design](docs/plans/2026-11-13-remote-crypto-parity.md).

For Gmail, `users.watch` notifications require a Cloud Pub/Sub receiver and periodic watch renewal; maintain a bounded polling fallback. An in-app send should add the accepted message to its conversation immediately rather than waiting for the hosted sync cycle. See [the always-on service plan](docs/plans/2026-11-06-always-on-mail-service.md).

### Helper responsiveness and eventual consistency (2026-12-02)

Owner decision: the helper may lag Gmail's live state (new mail ~30 s late is fine) as long as the helper itself behaves coherently; the list header's refresh button is the "sync now". The desktop shows the helper's state immediately and never waits on sync.

Done: Gmail sync no longer walks the whole account per message (#415: 29 s -> ~2 ms per 25-message batch on a 117k-message account; lists/counts went from p95 8 s / 4 s to 4-30 ms on the owner's helper). Calm, self-retrying list fail state (#413).

Owner approved the plan below on 2026-12-02 (supersedes the earlier step list). Step 1, planner statistics, is done (#417: cold Sent/All Mail lists 2-3x faster on a copy of the owner's DB).

Execution order, one PR each (TASKS.md rows PERF-LIST-*):

1. **Keyset paging everywhere newest-first** (PERF-LIST-KEYSET-001): unified All Mail and Archive and the unread filter join the keyset path (first check why `keysetUnifiedFolderType` excludes all/archive: label copies of one message). "Load more" continues from the keyset cursor instead of a numeric offset, so page 10 costs what page 1 does.
2. **One prioritized writer** (PERF-WRITER-001): user actions > sync > summarizer/backfill/maintenance; sync writes in short batched transactions.
3. **Conversation summaries** (PERF-SUMMARY-001, schema 88): one row per conversation per folder (latest date, counts, unread, flags, participants), indexed by folder and date in both directions. Lists, counts, unread/Needs me filters and oldest-first read summaries; exact totals stay (no "many").
   - Sync only marks conversations dirty (tiny insert); a low-priority summarizer rebuilds dirty rows in batches, a few seconds behind, which the eventual-consistency decision allows.
   - User actions (archive, read, move, Later) update their summary row synchronously in the same top-priority transaction, so the UI never shows a stale row for something the user just did.
   - Drift: no periodic full rebuild (it would cost ~60 s of a core and long locks every run). Every 10 min recompute 200 random conversations plus everything changed in the last hour; on a mismatch fix those rows, log a warning naming the code path, and mark the account dirty for a chunked sweep. Full rebuild only via `postilaatikko-helper repair-summaries` or after detected drift, in ~1000-conversation transactions with pauses. Tests compare summaries with today's computed conversations after every write kind.
   - Migration builds summaries once at helper startup (estimate 30-60 s on 190k messages), before serving, like planner statistics. Update the helper before desktops.
4. **Full-text search keeps the computed path** (no summary needed).
5. **Concurrent Gmail fetches** (PERF-SYNC-PARALLEL-001): batch metadata requests and a parse worker pool; writes still through the single writer.
6. **Delta list updates and ETag/304** (PERF-DELTA-001), built on summary row changes.
7. **Optimistic UI** (OPTIMISTIC-UI-001): removals done 2026-12-23, the rest open; see below.

**Optimistic UI for actions.** Parked 2026-12-02 until the owner felt lag again or `/v1/actions` p95 passed 300 ms. Both held on 2026-12-23: p50 638 ms and p95 1963 ms over two days on the owner's helper. Done for archive, bin, move and spam in every list (folders and All inboxes in fix/archive-redraw; virtual folders, search results, a person's mail and the right-click menu in fix/archive-everywhere): the row leaves and the next message opens at once, results that still hold it are ignored until the action is confirmed, and a failure puts it back. A virtual folder or search asks the provider, so a removed row stays hidden there until a result without it arrives after the confirmation, or for 30 seconds. Still waiting for the server: read/unread, star and Later. Tested in Chromium with a slow synthetic helper, not yet in the Mac app. Other slow helper routes seen in the same log: contact search (p50 1.3 s, max 9 s) and missing message bodies (p95 0.7 s).

### Message list: active row vs open message (2026-12-13)

Owner decision: the list keeps two states. The active row is what T (target; X until 2027-01-01) and Enter act on; mouse movement over a row and the arrow keys move it, and neither opens anything. (Until 2027-01-01 the other list keys acted on it too. Mail was archived by accident, so they now act on ticked mail, else on the open mail; owner decision.) The open message is what the reading pane shows; only Enter or a click changes it. After an archive or delete the active row returns to the message last open in that folder or view (also after the reader was closed); only when that message is gone does the next row down become active (owner 2026-12-17; not yet checked in WebKit). Goal: almost everything works from the keyboard alone, with triage (acting without opening) the same for mouse and keyboard. Status: merged (#575, in 2026.12.14.1); the owner approved the look. Not yet checked in WebKit: whether a row scrolling under a still mouse sends a mousemove with movement (it must not activate the row). Fixed 2026-12-14 (owner report): an action on another row redrew the open message and re-downloaded its body. The chevron covers the scrollbar lane at the open row (owner's choice 2026-12-14, over an auto-hiding scrollbar or a gap). When the open row is also active, its highlight follows the chevron shape (owner 2026-12-14). When the open row scrolls out of view, a half-height, dimmed chevron with an arrow stays at that edge and scrolls back on click (owner picked sketch B, 2026-12-14; not yet checked in WebKit). Open but not active: the row's right end fades into the reading pane's colour (lifted 6% toward the text colour, since list and pane share one background in the dark theme), the point carries it on, and only the point has a border (owner 2026-12-14; not yet checked in WebKit). A row partly under the list header gets its chevron clipped to the scroll area (owner report 2026-12-15). Open question (owner report 2026-12-15): an archived row (anna_offline) stayed in the list until re-sort. Clicking such a row now drops it; still unknown whether it was archived in this app (which should remove it at once) or elsewhere. Also unverified: E on such a row. Parked: the Tori message flipping back to unread (owner report 2026-12-14). When the open row scrolls out of view, a half-height, dimmed chevron with an arrow stays at that edge and scrolls back on click (owner picked sketch B, 2026-12-14; not yet checked in WebKit). Open but not active: the row's right end fades into the reading pane's colour (lifted 6% toward the text colour, since list and pane share one background in the dark theme), the point carries it on, and only the point has a border (owner 2026-12-14; not yet checked in WebKit).

Looks changed 2026-12-30 (owner report: the row under the mouse looked more active than the open mail): the open row has the accent fill and outline, and the active row a faint grey. While mail is being selected, ticked rows still have the only colour, and the open row fades into its chevron as before.

### Selkeä design system (2026-12-13)

Owner decision: Postilaatikko follows Selkeä, the shared design system for the owner's apps (kept by the Kuulas session; decisions in its Decisions section). Order: (1) Selkeä's semantic colour tokens with the shadcn names as aliases, then light/dark take Selkeä's values and the system accent colour; (2) radius and shadow scales with a guard test; (3) system fonts, 11 px floor, no bold; (4) Lucide icons, an icon on every command, with a test; (5) behaviour: F6/Esc focus, fewer confirmations, animation setting, density. All 12 theme families stay, each as values for the same tokens. Status: step 1a merged (#566, tokens and aliases, no visible change); step 1b (light/dark take Selkeä values, system accent, bubbles on the raised surface) merged (#568, in 2026.12.13.1); not yet confirmed in the real app: whether the Mac web view reports the system accent (CSS AccentColor) is unverified. 23 theme contrast pairs in other families below AA remain as a baseline to fix. 2026-12-23: tokens brought to Selkeä's version of 2026-12-22; fills use `accent-fill` with black or white text by contrast in every theme, checked against the eight Mac accents; Inter dropped (step 3 fonts done). Proposed back to Selkeä: message bubbles at 10 px, scheduled items dashed, a row that accepts a drop. Not yet done from Selkeä: Settings as a window of its own. Step 2 (radius and shadow scales): Tailwind's corner and elevation classes resolve to Selkeä's tokens (lg/xl/2xl = 10 px, md/lg/xl shadows = shadow-raised, 2xl = shadow-dialog), guarded by `selkeaRadiusShadow.test.mjs`, which also caps hard-coded values at today's count (68 radii, 28 shadows, 5 arbitrary classes in CSS/Svelte). List rows (6 px) and bubbles (10 px) moved on 2026-12-23 (owner chose mock B); the guard counts 67 hard-coded radii now. Open for Kuulas: Selkeä has no small elevation, so `shadow-sm`/`shadow` stay Tailwind's. Step 4 started with the reading-pane toolbar (Lucide only, guarded by `viewerToolbarIcons.test.mjs`; 2026-12-14, owner report); the rest of the app followed on 2026-12-23 (guard: `lucideIcons.test.mjs`; company logos exempt). Commands without a drawing of their own show a lightning icon in the palette.

Tests, owner's rule of 2026-12-23: all pass, stay passing, and test the right thing (rules in AGENTS.md). Until then 33 of the 67 browser tests ran nowhere in CI and four had broken unseen; CI now runs them all by pattern, guarded by `browserTestsRun.test.mjs`. Five unit tests that compared a pasted copy or timed the code now test the app's own code. Not covered by any of this: the real Mac app, and tests that need a tool or data the machine lacks (they say so when skipped).

Speed against Hyperbox, measured 2026-12-24 (`docs/performance/2026-12-24-open-and-archive.md`, tool `frontend/bench/speed.mjs`): theirs opens a mail in 17 ms on their own machine. Done the same day: opening asks the helper once instead of nine or more times in a row (675 → 126 ms with a helper 70 ms away, 463 → 70 ms when pointed at first), and an unchanged mail is not drawn again. Not verified in the Mac app against the real helper. Open: why archiving slows down as more rows are loaded; the 220 ms fade is the owner's choice; contact search on the helper took 3.6 s. Done on 2026-12-25 (#691): commands no longer ask for the helper's capabilities first (that was 13,948 times in one day), archiving takes one trip instead of four, and address suggestions do not read the whole mailbox for a common word. With a simulated helper 40 ms away, archiving went from 169 to 42 ms and a list from 85 to 42 ms. Not measured against the real helper yet.

Review against Selkeä of 2026-12-23 (owner's choices the same day): the reading toolbar has at most nine commands, and Done is archive and mark as read (E), with plain Archive in the ⋯ menu; guarded by `readerToolbar.test.mjs`. The list and the reader take their colours from tokens in every theme. Next, in this order: (1) the Mac's language: the app now declares its languages, so Sparkle's window follows the Mac (owner saw it in English in 2026.12.23.3; not yet seen in Finnish in a real build), while a language chosen only in the app does not reach it; the Window and app menus take the app's language and the Finnish "Postilaatikko" menu is "Kansio" (tested in AppKit, not yet in the real app); (2) F6 between panes: done, F6 and Shift+F6 beside Alt+arrows, also from a text field and inside a message (tested in Chromium, not yet in the Mac app; does nothing while a dialog, a menu or the composer is open); (3) confirmations that could be Undo: virtual folders and filter rules are deleted at once with Undo (tested in Chromium, not yet in the Mac app); still asking, because nothing here can bring them back or they reach a server: deleting mail for good, emptying the bin, accounts, contact and calendar sources, trusted certificates, contacts and calendar events; (4) Settings as seven panes that save at once, with search, and About in the app menu: done (#689), guarded by `settingsPanes.test.mjs` and `settingsWindow.browser.test.mjs` (tested in Chromium and AppKit, not yet in the Mac app). It is still a dialog inside the main window, not a window of its own; Contacts has no switch for Mac contacts, because that is macOS's permission; on Linux, About is only in the command palette. Open: hard-coded greys remain in the dark theme's sidebar and in `.bg-background`, `.bg-muted` and `.bg-card`.

Start of the app, measured 2026-12-25 with the production build in the Mac's own WebKit, a simulated helper 40 ms away: the main window read 3.2 MB of its own script before the list, and 62 % of it was the composer, the settings, the calendar and the contacts. They now come after the list, in the background (`frontend/src/lib/late`), which leaves 1.2 MB. The build stops when a window's first load passes its limit (`frontend/scripts/late-files.mjs`). A part whose background load failed is loaded again when it is opened; WebKit never asks twice for a module that failed, so the files are read before the import. The start also asks the app for its settings, state and the rest at once: the list is asked for on the fourth trip, not the fourteenth (guard: `startTrips.browser.test.mjs`). Not yet tried in the Mac app itself.

Arrow keys in a long list, measured 2026-12-25 in the Mac's own WebKit with 300 rows loaded: every closed dialog left an empty layer over the whole window, and each row brought three. A closed dialog is no longer laid out, and a row's dialogs are made when one is first opened (guard: `closedDialogs.browser.test.mjs`): 56 to 38 ms from a key press to the next frame. Each row also listened to the scroll wheel, in a way that made WebKit wait for the page; the list now reads it once for all rows (`wheelSwipe.ts`, guard: `wheelSwipe.browser.test.mjs`). Measured 2026-12-26 on a busy machine, twice: 102 to 76 ms and 71 to 25 ms. Not yet tried in the Mac app itself.

Feedback for actions on the row itself (owner 2026-12-27): the motion language is in [`docs/motion.md`](docs/motion.md) and `frontend/src/motion.css`, neither tied to mail. The owner approved it and it is in Selkeä since 2026-12-27 (sections Feedback, Motion, Decisions; check 25), for all apps. Not in a test: a failed deletion for good bringing the row back, and taking a star off in a list of starred mail. Not done: the times and colours as tokens in Selkeä. Since 2026.12.27.4 the star and the bookmark are buttons on the row that offer themselves when pointed at (docs/motion.md, "Before the act"); not yet in Selkeä, waiting for the owner to try it on real mail. The highlight and the reader now stay with the mail acted on until its strip starts to leave (rule 7, `leavingHold.svelte.ts`); the same wait applies.

Settings against Selkeä (owner 2026-12-28): tables on top with whole rows and a count, radio buttons for two choices, plain help, an Animation setting (kept on this computer), a narrow layout. Since then Settings is a window drawn over the app's own (`FloatingWindow.svelte`): dragged by its title row, not modal, and its keys are its own while it has the focus. Not yet tried in the real Mac app or with a screen reader. The height of a pane is not animated.

Legible without seeing (owner 2026-12-28): Selkeä has a page on names, roles, states and actions, for people who use a screen reader and for agents alike. The mail rows follow it, checked in `frontend/tests/rowsWithoutSeeing.browser.test.mjs` by name, role and keyboard alone. Left: try the list with VoiceOver on a real Mac (not done, only the accessibility tree is tested); the reading pane, which still has many `role="button"` elements; the folder tree; the composer.

Opening a mail, measured 2026-12-25 in the Mac's own WebKit with a simulated helper 40 ms away: a 200 kB newsletter took 134 ms from the click, a short mail 101. The app made a short text of every mail that nothing showed, at a cost that grew with the square of its length; it is removed (guard: `replyContent.test.mjs`), and the newsletter takes 100 ms. A mail's frame also tells its height at once, not in its next animation frame, which WebKit gives it only every 33 ms: 100 to 66 ms for a short mail (guard: `bodyHeight.browser.test.mjs`). In the dark theme the colours are adapted when the mail is parsed, not after its last picture; a newsletter was white for about 230 ms, longer when it loads pictures (guard: `darkMailAtOnce.browser.test.mjs`). Not yet tried in the Mac app itself.

Archiving in a long list, traced 2026-12-24 (`docs/performance/2026-12-24-open-and-archive.md`, guarded by `archiveCost.browser.test.mjs`): the menu bar searched the whole page about 80 times per update, and the open row's marker restyled every row. Both fixed. Left: the browser still lays out every loaded row; not drawing the ones off screen (`content-visibility`) would bring 200 rows from 318 to 273 ms, but may make the list jump when scrolling in the Mac's engine, so it needs a try in the real app first.

### One row per Gmail message (2026-12-10)

Owner approved on 2026-12-10 as the next big item. Gmail sync stores a full message row per label, so 54 % of the helper's 875k rows (44 % on the owner's MacBook) are copies; they bloat the 2.9 GB helper database, summaries and indexes, and caused the wrong-copy bugs #522, #529 and #531. Target: one row per Gmail message plus a thin label-membership table; plain IMAP unchanged. Design and measurements: `docs/decisions/2026-12-10-gmail-one-row-per-message.md`. Steps, one PR each (TASKS.md GMAIL-ONEROW-*): measure a migration on a copy of the Cube database, dual-write memberships, move readers, collapse copies, remove copy handling. Status: step 1 done 2026-12-10 (migration on a copy of the Cube database: 4 min 33 s, 3.06 GB -> 1.48 GB, every folder total unchanged); step 2 dropped (the existing `gmail_message_refs` table already is the membership table); step 3 readers done (summaries #536, virtual folders #539, thread scope #540, search #556); step 4 writers (#557), acting folder for moves (#558) and the collapse-on-request migration (#559) merged. Trial on a copy of the Cube database 2026-12-12: 934k -> 444k rows, every folder total unchanged, about 25 minutes of helper downtime. Run on the Cube on 2026-12-13 (946k -> 452k rows, 25 min); checked 2026-12-23: no Gmail message has more than one row. Known gaps: trash/spam/move-to-Inbox still act from the row's folder; deleting a Gmail label folder locally drops messages whose row sits there until the next sync. Step 5 (remove copy handling) can start.

**Read mail shown as unread (#635):** checked on the Cube 2026-12-23. Gmail's own unread counts match the helper's for Trash, so read marks were not missed. The reported message was in Trash and still filed under All Mail, like 19 others: a folder sync re-filed messages from a listing that lagged behind a delete. Fixed, with a repair at each account sync. Not explained: 4 sent messages that are unread here and not in Gmail.

### Sender follows recipients (2026-12-11)

Owner request: default to the right account per person ("work Gmail for work stuff"). A new message's From follows its recipients: the address last used to write to any of them, else the account holding their latest mail (via the folder's account). Hand-picked senders, replies, forwards and drafts are never changed. Backed by a `correspondents` table (migration 91, triggers on new messages). Status: merged (#541); not yet tried on the owner's mail. Possible follow-up: explicit per-folder or per-domain sender rules if history guesses wrong.

### One vocabulary (2026-12-11)

Owner rule: no hard-coded UI text, and a command has one name, its registry label (`shortcuts.action.*`), with optional detail in `shortcuts.hint.*` for the palette and help. Guarded by `noHardcodedUiText.test.mjs` and `commandNamesFromRegistry.test.mjs`. Menu bar: in review — commands take their registry label, other entries a `labelKey` from the locale files; the app sends the names to the Go menu on every language change. Not yet tried on the owner's Mac. The Window menu and the app menu (About/Hide/Quit), which Wails writes in English, are renamed by action after each menu rebuild.

### Reply quotes Gmail folds (2026-12-13)

Sent replies mark the quoted history with Gmail's own markup (div.gmail_quote, div.gmail_attr, blockquote.gmail_quote) so Gmail folds it behind •••; only the blockquote after a "wrote:"/"kirjoitti:" citation is marked. Status: merged (#578, in 2026.12.14.1). Not yet checked: a real reply sent from the app and opened in Gmail.

### Upstream names out of the app (2026-12-14)

Owner request: no "Aerion" in the app or on Google's sign-in screen. On-screen text: done (badge and help text, guarded by `noUpstreamNameInUi.test.mjs`). Google's consent screen shows the name of the Cloud project behind the built-in Google client (`internal/oauth2/public_clients.go`, inherited from Eterno Mail); changing it needs the owner's own Google Cloud project and client, and every Google account signs in again after the switch. In progress since 2026-12-29: the project exists; an account now keeps the client it signed in with, and a helper gets the user's own client with the sign-in, so accounts can move one at a time. Not yet tried with a real own client. Still named Aerion internally: the data folder (`Application Support/Aerion`), `aerion.db`, the Keychain service `aerion` (shown in macOS Keychain prompts). Owner approved planning the rename (2026-12-14): plan in `docs/decisions/2026-12-14-storage-rename-aerion.md` (five PRs: one path source, move folder and database with symlinks back, Keychain read-through, socket names, clean-up). Status: step 1 (one path source) merged (#582, in 2026.12.14.2). Step 2 (folder and database) built 2026-12-23, tested with synthetic folders only, not on a real mailbox: back up the data folder before the first start with it. On the Cube nothing changes until `storage-rename.request` is created. Steps 3–5 not started. The encryption key derivation string (`aerion:…`) must never change.

### macOS updates with Sparkle (2026-12-18)

Owner decision 2026-12-18: macOS release builds install updates with Sparkle 2, and only published releases reach users (drafts and test DMGs never do). App side merged in #610: `internal/sparkle` bridges to `SPUStandardUpdaterController`, linked only with the `sparkle` build tag. One feed per architecture: `releases/latest/download/appcast-<arch>.xml`, written by `scripts/make_appcast.py` from `sign_update` output. With Sparkle the GitHub release check and its notice are skipped; Settings → Tietoja "Tarkista nyt" and Ohje → "Tarkista päivitykset…" open Sparkle. Other builds keep the GitHub check.

Key (owner 2026-12-18: a new key for Postilaatikko, kuulas convention): the private key is the repository secret `SPARKLE_ED_PRIVATE_KEY`, also kept in the owner's login Keychain. The public key is not committed: `scripts/sparkle_env.sh` derives it from the secret (`scripts/sparkle_public_key.py`, RFC 8032, ported from kuulas) and the Makefile writes `SUPublicEDKey` and `SUEnableAutomaticChecks` into the built app. Without the secret the build goes on without Sparkle ("updates off"). Signing: `scripts/sign_macos_app.sh` signs inside-out without `--deep` and removes Sparkle's XPC services (not sandboxed). Framework stays in `Contents/Frameworks` (kuulas moved it because of Briefcase's parallel signing; Postilaatikko signs serially).

Rollout: the first release with Sparkle has to be installed by hand; only builds with the same public key update each other. The first real test needs two published releases with the key. Verified 2026-12-18 in the 2026.12.18.2 test build: notarization and stapling with Sparkle inside, `SUPublicEDKey` in Info.plist. Fixed after it: a manual check pressed while startup was still asking about Sparkle ran the GitHub check, and the About text still named GitHub Releases. 2026.12.20.1 (published 2026-12-20) is the first release with appcasts for arm64 and amd64. Not verified: an update between two published releases.

Update window (owner report 2026-12-23): the feed linked to the GitHub release page, so the window showed all of it. The notes now come from CHANGELOG.md inside the feed, and Sparkle hides the installed version and older ones. Rendered in Chromium, not yet seen in Sparkle. `releases/latest` used to move to a new release before its feeds were uploaded, so update checks failed (404) while a release was building. `release-macos.yml` now creates the release unmarked and marks it latest when every file is there (`scripts/release_latest.sh`); tested with a fake `gh`, first real run is the next release.

### Smaller macOS download (2026-12-25)

- Done: the DMG is compressed with LZMA instead of zlib (31.1 MB to 24.5 MB, measured with 2026.12.24.3 on Apple silicon). It needs macOS 10.15 to open, below what the app's Go runtime needs.
- Done (#695), released in 2026.12.26.1: the app contains the helper, and `postilaatikko-helper` in the bundle is a small launcher that starts the app program in that role. Measured on Apple silicon with the same frontend and Sparkle: DMG 25.1 MB to 17.1 MB, app bundle 77.6 MB to 49.0 MB. Linux and Windows keep the helper as a program of its own.
  - Tried 2026-12-26 on Apple silicon with Developer ID signed apps: launchd starts the helper inside the new app, also when the app is replaced under a login item of 2026.12.24.3, and after a new login. The helper got as far as reading its key; it had none, so a helper that goes on running, and Settings > Install, are not tried yet.
  - The Mac-only tests (`go test . ./internal/helpercmd`) run on no CI machine yet.

### Compose as a bubble (2026-11-09)

The composer becomes a bubble docked at the bottom of the conversation view. Owner decisions across three sketch rounds; the consolidated build spec is [docs/plans/2026-11-09-compose-bubble-build-spec.md](docs/plans/2026-11-09-compose-bubble-build-spec.md).

- Default composer is Variant A: a docked bar holding text only; To/Cc, subject, identity and attachments live outside the bubble. Replying to a specific bubble anchors the draft under that bubble, indented (Variant C's anchoring).
- Brand-new mail opens a blank conversation view (Cmd+N or the rail +): a header strip holds To and Subject, the first keystroke autosaves the draft, and sending turns the view into the thread in place.
- Attachments are drag-and-drop anywhere onto the conversation, landing as chips in the bar, plus a visible + button.
- Forward is an action on the bubble's ... menu, never a composer mode; it spawns the blank conversation view with the original as a quote card switchable to a real .eml attachment. Subject lives in the header strip only. Decided 2026-11-09: forwarded part and note are two bubbles, note first (top-posted), joined visually as in Solmu's quote cards (see the spec); a traditional composer stays available next to the bubble composer.
- Send Later is a dedicated visible clock-icon button (Gmail-style) next to Send, and Opt+Cmd+Enter focuses its time list (arrows, Enter), with quick picks; a scheduled draft shows as a dashed bubble in the timeline, editable until it fires. One queue shared with the Undo Send delay and the planned send-later relay.
- Undo Send keeps the status toast (since 2026-12-29 one small line that opens for the pointer or the keyboard; owner request) and also shows the sending state on the bubble (draining line plus Undo chip); Esc, Cmd+Z, the chip or the toast cancel and restore the draft.
- Keys: Enter inserts a newline, Cmd+Enter sends (starting the Undo Send countdown), Opt+Cmd+Enter opens Send Later. No send-without-delay bypass key in the editor; Cmd+Shift+Enter only releases an already-pending send.

**Visible-action rule (whole app):** every action must have a visible button or a menu item; a keyboard shortcut is an accelerator, never the only way. This covers Send, Send Later, Forward, Undo, attachments and scheduling, and applies to future UI work too.

### Accepted UI and agent-access direction (2026-10-26)

Detailed implementation plan: [D-002 — conversation, navigation and agent API](docs/plans/2026-10-26-conversation-navigation-agent-api.md). Its 41 small `UX-*` tasks, dependencies, owner slots and recommended model/effort are in [TASKS.md](TASKS.md#d-002-conversation-navigation-and-agent-api-queue). These are planned changes; a candidate branch or successful build does not mean they are integrated or released.

Execution checkpoint: UX-002's shared view/thread contract is integrated in PR #29 (`d3490b1`), and UX-004's extraction schema plus 22 synthetic fixtures in PR #30 (`664f630`). Those accepted models remain the foundation for parser/service work. PR #31 adds the coordination protocol. PR #32 (`2191cb8`) and the UX-001 follow-up (`dcafd9b`, `bab920e`) integrate the virtual-folder date/NULL-subject repair and refresh path; actual-device verification remains open. UX-016 action targets and UX-019 API design are integrated. The former divergent local-main Send Later candidate remains on GitHub as `codex/p011-local-main-backup-20261026` through `cba3457`, with its live/security gates intact.

Parser checkpoint: PR #33 (`74ed7ff`) integrates plain-text extraction, then stacked PR #34 (`7436026`) integrates safe HTML extraction. UX-007 service/cache is in Review on its existing owner branch; its dependencies are the integrated reference contract and both parsers, independently of the remaining virtual-folder/live-device gate. No conversation-reader UI is shipped by these parser changes.

- **Compact reading refinement:** conversation mode uses directional bubbles with sender labels once per run and details/originals on demand; signature/source controls stay out of the reading flow. Double-click a message-list row to open an email-only tab; its pop-out action opens an independent reader window. Folder/browser views are never opened as tabs. Track implementation in READER-001 and P-073.
- **Email reactions:** display recognized Gmail reactions and delivered Outlook notification emails as reversible emoji chips on their exact source message; preserve unknown/unresolved messages and all originals. Sending reactions is a later task.
- **Two reader formats:** Conversation extracts each email's new contribution into a readable timeline; Traditional shows full emails. Provide a visible toggle and per-message Show original. Preserve inline replies, meaningful formatting, attachments and crypto status; extraction uncertainty falls back to complete content.
- **Unified and virtual views:** All Inboxes belongs inside the Virtual folders card. Real folders, saved queries and system views use consistent cross-account scope/filter semantics; query, grouping, reader format and panel layout remain independent.
- **Navigation on demand:** open folder cards in a dismissible drawer with Keep open. Cards support reorder, collapse, hide/restore and moving individual entries between cards. Preserve all-folder browsing and existing account-tree expansion. The rail holds chosen real folders and views with Cmd/Ctrl+1…0; Contacts/Calendar shortcuts default off for new layouts.
- **Thread Focus mode:** show only the open thread with nearby actions and reply controls. Exiting restores the previous layout, selection, scroll and keyboard focus. Build on the existing focus behavior.
- **Actions close to messages:** buttons on list rows and message headers, a bulk-selection bar, More menus and shortcut hints. They share explicit target resolution with the command panel, keyboard and backend API. Marking read must not remove the selected row from under the pointer.
- **Undo ownership:** text edits made within any composer belong to the front end's composer-local branching history, including Cmd-Z/Ctrl-Z and the native Edit → Undo command while a composer field is focused. Mailbox mutations belong to the always-on helper's durable undo history; global Undo outside an editable composer targets the newest mailbox operation, while toast Undo stays scoped to its operation. Edit → Undo History shows a bounded, privacy-minimal list of durable mailbox operations. Mailbox undo has no redo or branching.
- **Inline replies:** reuse durable drafts, sender identities, signatures and templates; expand to full compose without losing the draft or changing recipients.
- **Recipient-safe replies:** make Reply, Reply All and the actual To/Cc recipients explicit. During the existing Undo Send countdown, offer “Edit recipients” that cancels the pending send and restores the same draft for correction; after SMTP delivery begins, never imply that Undo can recall it. When the user quits the app, dispatch pending Undo Send messages immediately and wait for the send attempt; a failure keeps its draft and leaves the app open. This does not alter long-term Send Later jobs.
- **Agent access as a foundation:** provide versioned authenticated operations/endpoints for scoped search, structured threads, authored/original content, explicit content fetch, drafts, mail actions and supported queues/scheduling. CLI/MCP are thin adapters. Report incomplete/unfetched data so external LLM summaries cannot silently assume a full thread.
- **Personal reply workflow:** Reply Later is an explicit, durable triage queue for conversations the user chooses to answer. It is distinct from a provider's replied/unreplied flag, Snooze, and critical Send Later delivery scheduling. Expose an in-folder quick filter for queue members and a first-class Reply Later mail view in the sidebar. Queue membership changes use the normal undo flow; only a confirmed immediate send completes a queued item.
- **Later options:** People grouping, correspondence attachment browsing, optional sender bundles, configurable columns/density, related searches and optional saved-view tabs. Track which defaults are recommendations in D-002; do not treat every inspiration feature as approved scope.
- **Resource discipline:** keep header/flag sync, explicit body/attachment fetch, bounded extraction/caches, cancellation and incremental rendering. Respect explicit per-folder body-download preferences without eager attachment downloads or unlimited backfill.

### Find in message: smaller box (2026-12-22)

Done (owner chose mock B): a small box floats over the thread's head, counts matches over every message in the thread and steps through them (Enter, Shift+Enter, arrows). The all-mail button is gone (#619). A collapsed message in list mode is not searched, because its body is not rendered.

### Scheduled replies in their thread (2026-12-22)

Owner: "scheduled messages should show up in threads!" A pending reply from the mailbox helper's queue shows as a dashed bubble with "Vaihda aika" and "Muokkaa"; the helper reports which thread a job answers and, with `schedule.read` and `draft.read`, its content. Not verified against the owner's helper or in the Mac app. Left out: messages scheduled through the older Studio channel (it does not tell the thread), "send now" on the bubble, a mark in the message list, editing a repeating series. Cancelling in the Scheduled view keeps the message as a draft too (#634).

### Send later over the paired helper (#427) and redesign round 1 (#448): done (2026-12-22)

#427: scheduling, listing, moving, cancelling, live updates and the notice for old pairings all go through the paired connection. The older Studio channel stays for setups without a paired helper; removing it is a separate decision. #448: all items built; the owner confirmed that "Myöhemmin" holds only what is saved for later, not unread mail.

### Opening a message faster (#645, 2026-12-23)

Measured from click to text in a browser test with a helper that answers in 60 ms: 479 ms before, about 105 ms after, and about 45 ms for a row that was pointed at. Not measured in the Mac app or against the real helper. A double click now also opens the message in the reading pane.

### Compose panel: collapse and move (2026-12-22)

Owner wanted to see the message being answered. The panel collapses to a bar and moves within the window; its place is not remembered for the next message. While a draft is collapsed, the mail behind works with the mouse and Cmd-F, but the other mail shortcuts stay off. Not verified in the Mac app.

### Compose in its own window (2026-12-22)

Owner: the pop-out took dozens of seconds and then came up empty. Fixed in code: a slow draft load no longer blocks the window, the popped-out draft is handed over by the main app, and a draft that did not load gives an error with a retry instead of an empty editor. The panel stays, locked, until the new window reports it has the draft; a window that fails or needs over 45 s is closed. Not verified in the Mac app or against the owner's helper. Likely cause of the empty window, not confirmed: the helper took longer than the 30 s the app waits. Not known: why the helper was that slow.

### What remote mode still cannot do (2026-12-26)

Each of these now gives a message instead of no answer (#732). To do through the helper, most useful first: answer or ignore a read receipt request; the online count of a saved view (hidden there). An account with its own sign-in app is renewed on the computer that has the mail. Refresh now has the helper get new mail and waits up to 20 seconds for it (#733); a folder of an IMAP account that the regular sync leaves out is not refreshed by it. Marking a whole folder as read or unread goes through the helper too (#734), 2,000 messages at a time; each such step is undone separately. Emptying the trash and deleting for good go through the helper (#736) and need the right to manage accounts there. When it takes over 20 seconds, the app says it is done while the helper goes on, and a later failure is only in the helper's log. Searching on the mail server goes through the helper as well (#737); a folder of a Gmail account is searched that way by default, so such a search never ended before #732 and gave an error after it.

Not tried in the real app yet: draft undo, signing in again, syncing, refreshing, marking a folder, swiping, dragging, the separate mail window, emptying the trash, searching on the mail server and copying mail with the mail on another computer. Open: until #732 the steps of sent and discarded drafts were not deleted. Those left in a mail database from before are not cleaned up; the helper's database has none.

### Search through a remote helper (2026-12-22)

All inboxes and single-folder search go through the helper's `/v1/conversations/search` (#617). Not verified against the owner's real helper; it needs a helper build with the same change.

### Ideas from other mail clients (2026-12-24)

Owner request: take the best from similar open projects and credit them (`docs/CREDITS.md`). Compared: Aerion v0.3.4-0.3.7, monday, Petrel, Velo.

Done after 2026.12.24.3 (#683): the faults Aerion fixed in v0.3.7 that were still here (encrypted drafts saved readable, header injection and wrong login in read receipts, sign-in ended by a stray request). Already fixed here in another way: STARTTLS fallback, attachment decoding, certificate trust per host, calendar and contact logins sent to other hosts, S/MIME trust roots, print preview. Not compared yet: Aerion's OAuth ID token checks and grant removal, PGP protected headers, the random fallback key, the Linux socket folder, and its sync and calendar fixes.

The owner approved a mock of two features on 2026-12-24:

- Done (#686): unsubscribe from a mailing list (Petrel). Tested with invented lists only, never against a real one. Known limits: an ad blocker's DNS can block a list's address, and then the app offers its page instead; a list that answers with a redirect counts as failed, as RFC 8058 says; the mail's DKIM signature is not checked before the link is offered.
- Done (#688): a reminder when nobody has replied (Velo, monday). Tested with invented mail only, never through a real server or Gmail.
  - A bell beside Send later: tomorrow, in 3 days, in a week (at 9:00) or a chosen time. The choice shows as a chip until sending and stays with the draft, so Undo Send brings it back.
  - The helper stores the reminder before the mail leaves (a mail never goes out with a lost reminder) and checks every minute, so the laptop can be closed. The bell shows only in remote mode with a helper that keeps reminders.
  - Mail from anyone else in the conversation cancels it; the user's own mail does not. When due, the sent mail gets the Inbox and Unread labels (Gmail) or an unread copy in the inbox (IMAP), so a phone shows it too. Nothing is moved or deleted. The row says for example "Ei vastausta 3 päivään" until someone replies or the mail leaves the inbox.
  - Known limits: an automatic out-of-office answer counts as a reply; editing a scheduled mail drops its reminder; a repeating mail cannot have one; not available in local mode or with a separately paired Send Later helper. The user's filter rules skip a returned mail. An app that has been open since the mail was sent shows an ordinary new-mail notification for it; one opened later does not.

Worth a look later: Petrel's in-memory test mail server.

### Building the Apple silicon app on Intel machines (2026-12-24)

The macOS release of 2026.12.24.2 was never finished: in three tries GitHub had no free Apple silicon machine, so only the Intel app was built and the update is not offered. From 2026.12.24.3, releases and manual builds make both apps on `macos-26-intel`. A test build opened its window and quit normally on an Apple silicon Mac; what the window showed was not seen. The signing-password check moved to the same machines. Tests on `main` still use `macos-latest`, because they should run on the processor most Macs have.

### Message list and composer in modules (2026-12-26)

2026.12.26.1 is published for Mac (Apple silicon and Intel), Windows and Linux. The Mac apps are signed and notarized, and the update feeds point to them. The Intel build waited about 80 minutes for a free machine at GitHub, so the Mac update came later than the others.

Done in 2026.12.26.1 (#710, #711, #712, #713): the list's rows, searches, grouping and selection, and the composer's mail, signature, senders, encryption, files and pictures are modules with their own tests. `MessageList.svelte` went from 4,338 lines to about 2,900, `Composer.svelte` from 3,290 to about 1,950. Tested with simulated mail only, not yet with a real mailbox.

Left in the code:
- Composer: saving, history and the dialogs are still in the component. `ConversationViewer.svelte` (about 2,970 lines) is not split.

Fixed in 2026.12.26.2: mail marked for encryption that went out readable without a key (#715), texts that were in English in every language (#716), empty and unreadable attachments and search errors that were not told (#717), the old sender's signature in a reply and a cursor that jumped when the signature arrived (#718), undo written once instead of in nine places, which also tells the result after a snooze (#719), a refused second send that was explained only in English (#720), and a removed signature that came back when the draft was opened again (noted in the draft itself as invisible text that is never sent; no change in the helper; #722), and a sent mail that lost its text when the copy to Sent failed without the helper (#723). The older direct way to send, which nothing used, is removed with its window messages (#724), and so are 34 functions that the app offered to its window and nothing called (#726) and about 80 inner ones that nothing reached (#729). The database column `body_failed` stays, though nothing sets it any more. Looking for unused code showed two ways to lose data: a mail opened over a connection that dropped (#725), and an address book emptied by a full sync that could not be stored (#727). Neither has been tried against a real IMAP or contact server. Filter rules ran on new Gmail mail only when the folder was opened or refreshed first; they now run when the regular sync finds it (#728), but not on mail that came while the app was off for more than about a week, when Gmail no longer has the list of changes. After such a break, mail deleted elsewhere now leaves the lists (#730). Both tested with a simulated Gmail. The helper downloads the text of new inbox mail ahead (#731). With the mail on another computer, 30 functions of the window reached for mail stores that do not exist there; such a call never gets an answer, so the window waits. Draft undo, signing in again and syncing now work there, the rest say what they cannot do, and a test calls every function the window has in that setup (#732). Refresh there gets new mail at once; it used to show again what the helper had (#733). A whole folder can be marked as read or unread there (#734). Swiping, dragging to a folder, Delete inside a conversation and most of what a separate mail window does named the mail without its account and failed there; the helper now tells the account (#735). The trash can be emptied and mail deleted for good there (#736), folders searched on the mail server (#737), mail copied to a folder (#738), a folder downloaded again (#741), and the folders of queued mail counted (#742).

On an IMAP server without UIDPLUS, deleting for good also removed what another program had marked as deleted; that mail is now kept and its mark put back (#739). Tested with a server in memory.

With "Always encrypt by default" or "Always sign by default", turning it off for one mail now holds when the mail is sent. With rules for both PGP and S/MIME, mail that did not come from the composer was protected with both; now with one.

Its draft keeps that choice (schema 97, two columns in `drafts`), also when the background service keeps the draft; a service from before this version drops it, and the draft then opens with the account's rule on. A database opened once by this version does not open in 2026.12.26.1 or older.

Filter rules ran on old mail that was only stored late, also rules that archive or delete; now only on mail that arrived (#740). On IMAP the folder's saved next number tells which that is, on Gmail the change log and when the mail was received. Tested with servers in memory. Left: mail that another program moves to a folder still counts as arrived on IMAP, because it gets a new number there.

Done took 1-2.5 s on the Cube on 25 December, measured from the helper's log: marking as read waited in the queue for the helper's own Gmail calls, and only the archiving went ahead of it. Now a person's changes and downloads go ahead, a few of them at once, and Done is one call. To check after the update: the time of `POST /v1/actions` in the helper's log, and `quota_wait_ms` on its "Gmail move" lines. The aim is under 0.7 s.

The way from the app through the service to the mail server has a test of its own, `app/remote_whole_chain_test.go`: the real service with a mail server in memory, and the app's commands on it one by one, from reading and Done to a sent reply and a filter rule. Until then each side was tested against a stand-in for the other. Its first find: Refresh (#733) took a sync that had ended within 10 seconds as its answer, so mail that came just after it waited, and "Force Re-sync" could throw the texts away without syncing. Now only a sync that began after the request answers it. Not in the test: Gmail accounts, a real SMTP server, Later with its reminders, and what the window itself does.

The test's second find: with the mail on another computer, the numbers beside the folders were read when the window opened and not again. The helper stored them at each sync, and no change told the window to read them. Now the helper counts the unread mail when asked (`GET /v1/folders/unread-counts`, 11 ms for the Cube's 622,000 mails), and the app asks after each change. It counts the same mail as the lists show; three folders on the Cube differ from Gmail's own number by one or two, and why is not known. Left: the total beside a folder without unread mail is still from the last sync, and a mail in the trash stays in the lists of its labels, where Gmail hides it.

Rows of deleted Gmail mail left in the lists before #704: 81 of 883,787 on the Cube on 26 December (label folders, trash, spam), found one at a time by the ten-minute check of 200 random rows. The service now looks through all rows once, a minute after it starts, about 13 s of reading there without the write lock, and records that in `summary_state`. To check after the update: the log says how many it took off, and no "drifted" warnings follow. Done there on 26 December at 09:17 Helsinki: 81 rows.

Mail was missing from label folders on the Cube from 13 December, when the helper began to keep each Gmail mail as one row, until this version: the plain newest-first list looked only at the folder that the row is filed under. About half of the label folders' mail (562,000 of 1,083,000 places) was left out. Nothing was lost, and filters, search and counts were right, which is why the comparisons before the change did not show it. Pages now come from the conversation summaries, which know every label, in about 1 ms. To check after the update: open a label folder whose mail is also in the inbox. Found by a test with a Gmail account in memory, which comes next.

The whole-chain test runs against a Gmail account in memory too (`app/whole_chain_gmail_test.go`): every command on both servers, and what labels do (`TestLabelsOnAnotherComputer`). It found the label lists above, and that mail in the trash or spam stayed in the lists of its other labels (43 mails on the Cube on 26 December; the sync puts up to 25 for each account right at a time). The query that looks for such mail read all mail of the account on every sync, 2.3–3.7 s on the Cube with the account locked; it now starts from the trash and takes under 10 ms. Left: a database that keeps a copy of a mail for each label (every new one, until it is asked to collapse) changes only one copy when mail is read or moved, and the next sync does the rest. New databases could start with one row for each mail. The program interface's list of a folder's mail (`GET /v1/messages/headers`) missed the same mail as the label lists and is right now; it takes 4–40 ms in ordinary folders but 2.4 s for a page of a label with 87,000 mails, because the order comes from the mails themselves.

The whole-chain test also has conversations of several mails, with an answer in Sent (`app/whole_chain_conversation_test.go`): Done, Undo, a late answer, Delete, one mail of it, a move and an answer from another program, on both servers. It found that the service's reader kept trashed mail in an open conversation, which the app's own reader leaves out. Spam is left out too now, by the service only.

Every way the app reads a label folder is tested with mail that is also in the inbox (`app/whole_chain_label_reads_test.go`): order, filters, search, counts and saved views. It found that the unread number beside a saved view missed such mail. Open: the number beside a view with a search counts the unread mail of its folders and not of the search, because only Gmail can answer a search with its own operators. It could count what Gmail last gave for the view, which misses newer mail, or the view could have no number.

Unused functions, 26 December: 23 more that no window called are gone, with what only they used. `boundFunctionsUsed.test.mjs` now fails when a function is offered to the windows and none calls it, and when the composer's own window asks the main one for something it does not offer. Kept without a caller: `AttachmentStore.RestoreRepair`, the only way to put back what an attachment repair replaced. Go's own `deadcode` lists about 35 more; most are used only by tests, on other systems, or come with the copied recurrence library.

For the owner to decide:
- Changing the sender sets signing and encryption by the new account's rules, and a choice made by hand is lost. Keep the choice when the new sender has a key, and say so when it has not?
- A draft whose local history is newer than its saved text opens with the saved text; the newer one is only in Undo. Offer the newer one?
- What should happen to mail from an account set to "Always encrypt by default" when its key has expired?

### Layers between hostile mail and the owner (2026-12-24)

Done in 2026.12.24.2: attachments carry macOS's download mark; the mail frame runs only the app's own script and asks no server for anything while images are blocked; edge helpers are published only after green tests. The download mark is tested only on macOS, which CI does not run Go tests for on this package, and has not been tried in the app.

Done in 2026.12.24.2, not yet watched with real mail on the owner's server: (1) the helper locks itself to its own files, cannot start programs and cannot reach local sockets (Landlock and seccomp; systemd's file options had no effect in the owner's user service); (2) the desktop cleans HTML again when a helper sent it (mail, reply blocks, prepared replies, drafts, signatures; about 3 ms per 100 kB). Until then Gmail mail was stored uncleaned; without a helper, Gmail mail stored before this change is still shown as stored, behind the mail frame's own limits; (3) on Linux, the helper takes downloaded mail apart and cleans it in a process without files, network or keys (`internal/mailreader`). Left in the helper: headers, Gmail's character sets, reply splitting and unpacking opened attachments. CI actions are pinned to exact commits in #692; the pins do not update by themselves, and there is no Dependabot configuration yet (owner decides).

Done on 2026-12-25 (#690, #693): receipts and unsubscribe mails go to one plain address, quoted mail and printouts load no outside pictures, names are shown without hidden characters, one calendar event can only cause a limited amount of work, and releases are built with Go 1.26.12. A sender's name that contains another address shows the real address first (#698), and a saved draft asks before it loads the quoted mail's pictures. Tested with invented mail and events only.

Done on 2026-12-25: each window sets a rule at start that only the app's own scripts run there. Checked in Chromium and in Apple's web view with the built pages, and on 2026-12-26 in the real Mac app without an account: the page and Settings open, and a script added to the page does not run. Not tried in WebKitGTK or WebView2.

### Release-baseline checkpoint

REL-001 restores the Send Later code already present in the remote v0.3.16 tag (`73ca27a`) onto current main in an isolated review branch. The tag and main had diverged; earlier statements that this code was never released were incomplete. Delivery/security/live-device gates remain open. The tagged message-focus shortcut change (`e30b37e`) touches Claude-owned EmailBody and is deferred until UX-008 integration; it must be reconciled before promoting a replacement release.

### Historical requested build (2026-10-27; sequencing superseded above)

Implement sidebar cards/rail shortcuts, then Gmail-first operations, global server search and API-backed virtual folders, automatic metadata refresh, and a GitHub-built DMG. GLOBAL-001 owns this delivery on an isolated review branch; it is not merged into main. Gmail views must work from server results without requiring a pre-populated IMAP cache. Preserve bounded header/history backfill and explicit body/file downloads. Existing notification-only IMAP IDLE may remain where there is no configured Gmail push service; reads/mutations prefer Gmail REST.

### Priorities

1. **Recipient autocomplete and address-book sync — integrated in PRs #60 and #106.** Suggestions use explicitly configured contact sources and locally available message headers without fetching message bodies. Native composer interaction and live contact-source sync remain device-verification follow-ups.
2. **Scheduled send — critical.** Compose now, choose a delivery time, and have Postilaatikko send it reliably.
3. **Gmail API integration.** Continue Gmail-native capabilities such as server search, history refresh and filters while retaining IMAP support and existing provider paths.
4. **Calendar from email:** recognize date/time mentions and offer links that open or create events in installed calendar applications.
5. **Reliable virtual folders and the accepted UI/API design:** first verify the empty-folder repair in the actual installed build, then implement D-002 backend contracts/query/extraction and agent access before dependent presentation. Add the navigation drawer, conversation/Traditional toggle, thread focus and nearby actions in small increments.
6. **Fast everyday mail:** preserve Gmail-style keyboard bindings and quick reply snippets; add full templates, Finnish-layout support and configurable bindings.
7. **Better compose controls:** reuse cross-account sender identities and durable drafts, with signatures selected from sender, recipient and available context.
8. **Cross-account automation:** extend the existing local rules when provider-side filters cannot cross accounts.
9. **Tabbed mail workspaces:** open independent mail views in tabs, preserve each tab’s folder/search/thread state, and detach a tab to a native window (P-043).
10. **Smart notifications:** optional sender- and rule-based controls. Useful, but lower priority than the core workflows above.

### Product boundaries

- This is a personal mail client. Shared inboxes, team assignment, collaboration features and built-in AI writing are out of scope. External LLM tools may use the authenticated API for summarization or user-directed workflows.
- Prefer local cross-account behavior when a provider API cannot perform the action, and never delete a source message until a cross-account copy has been confirmed.
- Keep notifications configurable and avoid making them a requirement for the core mail workflow.
- Prefer contextual action surfaces (selection bar, context menus, selection popovers) over a floating or dockable tool palette. All of them, and the command panel, draw on one shared action definition list tied to the shortcut registry. See `docs/plans/2026-10-25-contextual-toolbars-design.md` (D-001; follow-ups P-029 to P-034).

### Recommended implementation order

1. **Recipient lookup (P-065) is integrated** in PRs #60 and #106; verify suggestions and contact sync in the installed macOS app.
2. **Gmail API capabilities:** continue incremental Gmail-specific features while preserving IMAP and existing provider paths. Profile/budget work (GMAIL-001) is still in progress and gates the broader GMAIL-002 plan.
3. **Scheduled send (P-011) remains critical:** continue its helper/security/live-delivery release gates in parallel; candidate code is not a shipped guarantee.
4. **Remaining roadmap:** continue D-002 presentation/agent clients, calendar recognition, templates and notifications with their existing dependencies. Safety and delivery recovery fixes may proceed throughout.

## Guidance for agents

Read this before writing code in this repo. Full contributor rules are in `CONTRIBUTING.md`; these are the ones that matter most here.

- **Test first (red, then green).** For every bug fix or feature, write a test that reproduces it, run it and confirm it fails, then implement and confirm it passes. Do not fix and move on without a regression test. If the project lacks test infrastructure for a case, add it rather than skip the test.
- **Go tests are table-driven** where several cases share a shape. Run `go test ./...` (or `make test`, which sets the WebKit build tags) before committing.
- **Go style:** `gofmt`, explicit error handling with no silently dropped errors, zerolog for logging, a comment on every exported function.
- **Control flow:** avoid `else` and `else if` chains. Use guard clauses with early returns, or a `switch`.
- **Keep the CHANGELOG current.** Each commit that changes behaviour adds its entry under the version heading. Write it for whoever promotes the release, in terms of what changes for users or operators, not file names.
- **Keep this roadmap current in the same commit as the work.** Mark items done with the version, and list anything unfinished, untested or waiting on a human.
- **Commit messages** use the `feat:`, `fix:`, `docs:`, `refactor:`, `test:` or `chore:` prefixes from `CONTRIBUTING.md`. Commit locally; push only when asked.
- **Ask before deciding things that are the user's to decide** (e.g. the open questions below). Choose sensible defaults for everything else and say what you chose.

## PR-sized tasks

Use the [task board](TASKS.md) for current claims and integration status; the [D-002 plan](docs/plans/2026-10-26-conversation-navigation-agent-api.md#9-small-implementation-tasks) contains the new small delivery slices. Existing in-flight fixes are not complete until verified in their target environment and integrated.

### Easy

- **Bounded UI follow-ups:** reader toggle/original controls, rail hints, nearby action wiring, related-search controls and column/density preferences. These have individual UX task IDs and accepted contracts; Luna High is the starting recommendation where the task table says so.
- **Preserve completed conventions:** Finnish core/extension localization, account display names, stable Edit Account geometry and macOS Preferences/title-bar behavior must survive the redesign.

### Medium

- **Query and extraction integration:** preserve header-only sync and existing virtual-folder criteria while adding consistent saved queries, bounded derived-content caching and API reads.
- **Navigation and reply integration:** drawer/cards, restored Focus state and inline draft reuse. Sol 6.1 Medium is the default recommendation after the contracts are integrated.
- **macOS Contacts source.** Start with read-only browsing and recipient autocomplete. Offer a link/action to open the selected person in Apple's Contacts app for modifications; Postilaatikko will not write contact changes in the first version.

### Large

- **Sensitive work gets stronger review:** HTML/plain-text extraction fidelity, scope/target semantics, authorization and delivery/draft races start with Sol 6.1 High. See D-002 for escalation criteria; effort size and required reasoning capability are separate.
- **Gmail API extensions.** Build on the existing Gmail server-side search/spam baseline for Gmail accounts, distinguishing live-provider checks from compilation and preserving IMAP/provider fallbacks.
- **Scheduled send.** Durable E2EE queue plus the always-on Mac Studio helper, retries, cancellation, and delivery status. The helper is the trusted endpoint; a future paid hosted sender needs a separate, clearly disclosed trust model.
- **Calendar links from email.** Create a standard ICS event from a structured time, then recognize dates and times in email and offer the event for review/import in the installed calendar app.
- **Tabbed mail workspaces.** Open independent mail views in tabs, preserve each tab’s folder/search/thread state, and detach tabs to native windows; the primary workspace remains available (P-013/P-043).

## Must have

- **Gmail API integration.** Server-side search and native spam actions have a v0.3.13 baseline. Continue adding Gmail-native features with least-required scopes while preserving IMAP and existing provider paths. Track actual Gmail authorization/provider verification separately. See the [Gmail API overview](https://developers.google.com/workspace/gmail/api/guides) and [scope guide](https://developers.google.com/workspace/gmail/api/auth/scopes).
- **Scheduled send (critical).** Compose now and send at a chosen time. Candidate P-011 work exists on local/integration branches and retains live/security release gates; it is not integrated into the surveyed origin/main. Keep the durable E2EE queue and always-on Mac Studio helper: paired devices encrypt to the helper, relays retain ciphertext, and the helper holds its private key/sending credentials locally. Recover interruptions without unsafe duplicate sends. A future paid hosted sender is a separate trust mode if the service decrypts mail to send it.
- **Unified virtual folders (v0.3.10; criteria expanded in v0.3.15).** Saved sets of real folders across accounts, shown in the sidebar. Base folder-set behavior implemented in v0.3.10; criteria facets (include/exclude, read/unread, starred/unstarred, replied/unreplied, date windows) implemented in v0.3.15. A search limited to one account saves as that account's folders (2026-12-07); open: folders added to the account later are not included automatically, since virtual folders store folders, not accounts.
- **Reliable saved views.** Repair and verify virtual-folder population on the actual mail device, then share filtering/count/search semantics with All Inboxes and saved searches. A released criteria feature does not establish that the later empty-folder repair shipped.
- **Conversation/Traditional reader.** Shared email-specific extraction with original fallback, readable thread cards and a remembered format toggle; see UX-004–009.
- **Fast folder access and customizable cards.** Pins and section-order/visibility baselines exist from P-007/P-008. Extend them into the on-demand drawer, typed entries/cards, All Inboxes in Virtual folders and rail shortcuts; see UX-010–014. Preserve the all-folder browser and main's deletion confirmation behavior.
- **Header-only bulk sync with sidebar-aware prefetch.** Keep headers/flags for all folders. Prefetch bounded bodies for Inbox, Starred and real folders the user pins in the sidebar, unless explicitly disabled for that folder; folders outside the sidebar remain header-only unless explicitly enabled. Attachments stay on demand and historical backfill requires a bounded explicit action (UX-040/041). With a background service (after 2026.12.26.1): the service downloads the text of new inbox mail when it arrives, up to 5 MB. It does not know the choices made per folder on each computer, so turning the inbox off there stops only that computer from asking.
- **Authenticated agent API.** Structured thread/search/original-content access and shared mail/draft/view/queue operations, with explicit fetching, capabilities, CLI/MCP adapters and honest completeness. Use a privacy-first permission model and require clear user authorization for consequential actions such as sending or deleting mail. This is a foundational requirement, not built-in AI writing; see UX-019–024 and UX-037–039.
- **Cross-account message moves.** Already supported. Preserve the safety rule: confirm the destination copy before removing the source.
- **Multiple sender identities across accounts.** Already supported in the composer. Improve it with contextual signature selection (sender, recipient, and message type); signatures can already be configured per identity.
- **Per-identity outgoing server.** Owner decision 2026-12-16: an identity can send through its own SMTP server. Reason then: Gmail was to end "Send as" for third-party addresses in January 2027. Google took that back: the feature stays (support.google.com/mail/answer/17101213, updated 2026-12-16, read 2026-12-26), so an own server is a choice and no longer needed by a date. The app warned about the ending until #743. Phase 1 (backend): identity server fields (TLS or STARTTLS only), a separate password slot (keyring first, encrypted column as fallback, covered by key rotation), and both send paths (Send and Send Later) use the identity's server before the Gmail API, fail closed when its password is missing, and always store a Sent copy. Phase 1 merged as #598. Phase 2 (backend): saving an identity's server takes an optional write-only password, kept by the helper (or by the desktop without a helper) and never returned; switching back to the account's server or deleting the identity removes it; a password with no server is refused before anything is saved. "Testaa yhteys" uses the existing SMTP test from the desktop with the typed password, so a saved password has to be typed again to test it; a helper-side test with the stored password is not built. Phase 3: identity editor and list (mock approved 2026-12-16; copying settings between identities is left out). Phase 3 built 2026-12-17: Settings → account → Sähköpostiosoitteet shows each address's server; the editor has "Tilin palvelin" / "Oma palvelin" with server, port, security, username, password and "Testaa yhteys". Tested with synthetic fixtures in Chromium only; not yet tried in the app (WebKit) or against a real server. Not covered: read receipts (MDN) still go out through the account. Nothing is verified against a real server yet. On Gmail accounts the Sent copy failed every time until 2026-12-25, because it was appended over IMAP to the label name `SENT`; it now goes through Gmail's API, not yet tried with a real message. Open: without a helper, a failed Sent copy is only logged and the draft is removed anyway; with a helper the draft is kept.
- **Sends with an uncertain outcome.** Since 2026-12-25 only a lost answer or a server failure counts as uncertain; a refusal by Gmail counts as not sent. The helper then looks for the mail in Sent, by sender, first recipient, subject and time, because Gmail replaces our Message-IDs. Found means sent. For mail that Gmail files itself, missing after a sync at least 15 minutes later means not sent, and the draft is free again. Open: mail through another server stays uncertain if no copy is found; sends from before this change have no such note and stay uncertain; the same check for mail in the Send later queue.
- **Import Gmail aliases (shipped in 2026.12.08.1, untested live).** "Tuo Gmailista" on the Identiteetti tab adds Gmail's verified "Send mail as" addresses as identities. Not yet tried against a live Gmail account: it assumes Gmail's sendAs list accepts the full-mail scope the account already has; if Gmail refuses, the button shows the error. Signatures and reply-to addresses from Gmail are not imported; re-running only adds new addresses.
- **Local cross-account filters.** Baseline shipped in v0.3.13. Extend the existing confirmed-copy move service when new rules need it.
- **Gmail-style keyboard bindings and nearby buttons.** Existing shortcuts/registry/command panel are the baseline. Complete reading/iframe coverage, Finnish layouts and configurable overrides while sharing targets with visible actions; disable single keys in editable fields. See UX-016/017/029 and `docs/KEYBOARD_SHORTCUTS.md`.
- **Gmail-native spam actions.** Existing v0.3.13 API baseline supports native spam/not-spam label operations with fallback. Verify actual provider behavior and undo; do not claim classifier-training guarantees without evidence.
- **Quick replies and email templates.** Short snippets shipped in v0.3.13; full email templates remain P-020. Reuse them in inline/full compose while preserving sender, recipients and unsaved draft content.
- **Calendar recognition.** Finnish date/time recognition and the “Add to Calendar” ICS handoff shipped in PR #217. Four-digit years are required; ambiguous slash dates and yearless dates remain unsupported. Live-app handoff verification is still open.
- **Tabbed mail workspaces.** Open independent mail-list/reader workspaces in tabs by default, preserving each tab’s folder, search and thread state. Allow detaching a tab into its own native mail window. Limit the number of extra live readers to keep memory bounded. P-013 provides independent mail-window support; P-043 implements the tab shell and detach action. Native lifecycle and real-mail checks remain before release. **Separate mail window shelved (2026-12-07):** on macOS it opened blank ("Opening mail… settings"/"theme"/"ui state" timeouts) through 2026.12.07.11 despite #491, #493 and #495, cause unproven (the window log was empty). Its entry points are commented out (`window.new` in App.svelte and MailWindowApp.svelte, File-menu item removed from catalog.json); tabs and reader windows stay.

## Planned

- **Phones (Send Later from Open Mailbox).** Released in 2026.12.28.3: a one-time QR code in Settings, a schedule-only token, and a list of phones. The app's side (`openmailbox://pair`) is made in the Open Mailbox repository. Not yet tried with a real phone. Known limits: one queue for all devices, so a phone sees and can cancel mail scheduled on the computer; the code ends when the helper restarts; many Android cameras do not open such links, so there the link must be copied. Owner decision 2026-12-28: Open Mailbox uses the helper for Send Later only, and each app keeps its own snoozes for now. If the phone later reads mail from the helper, it needs a second, wider kind of access in Add a phone, and a list of phones that does not recognise them by their rights.

- **Wails 2.17.4** (2026-12-23): bumped for the Linux IPC security fix. Go tests pass and the Mac binary compiles; not yet run as an app, and the Flatpak has not been built with it.
- **Reply Later and Focus & Reply.** Personal queue and focused reply sessions, preserving skipped items/drafts and completing entries only on confirmed send acceptance; UX-025–027. Separate from Send Later scheduling.
- **People and attachment browsing.** The owner chose sketch A on 2026-12-23: a person opens in the message list, with Threads and Attachments (feat/browse-person). Tried with synthetic mail only, not in the Mac app or against real Gmail. Queries timed read-only on the owner's helper database: up to about 0.4 s for most people, 3 to 4 s for the largest bulk senders. Not started: the same Threads/Attachments choice for a folder and for search results, also part of the sketch.
- **Layout/search refinements.** Related searches/save view, configurable columns/density and optional sender bundles; UX-028/033/034. Optional saved-view tabs and hiding empty views remain later decisions.
- **macOS Contacts integration.** Start with read-only address book browsing and recipient lookup/autocomplete, with macOS privacy authorization. For edits, link to the selected person in Apple's Contacts app; do not write contact changes from Postilaatikko in the initial version.
- **Smart notifications.** Done: rules per sender and domain (Settings > Inbox), and since 2026-12-23 notifications also in remote mode, where there were none. Not yet confirmed on the owner's Mac. Possible later: muting a sender from the message's menu.
- **Snooze and reminders.** Snooze presets and custom time shipped in PR #216. Live-device verification is still open.

- Punakynä (Finnish proofreading) in the composer: merged (#462). Punakynä.app install/update from Settings: in review (feat/punakyna-app-updater); waits for the first signed Punakynä.app release (punakyna #63, #64, signing secrets in that repo). Untested on the owner's Mac until Punakynä is installed there (`uv tool install`, needs punakyna PR #63). Next: F7 to step through Punakynä hits, and style-advice settings (sentence length, actor clarity) in Settings.
- Write the message in Markdown: merged as a third format (#469). Owner 2026-12-05 decided the next step: a Markdown composer by default with Obsidian-style live preview on CodeMirror 6 (markers shown only at the cursor, rendered/source toggle in the composer), HTML as the second choice chosen in Settings only, plain-text mode dropped, replies quoted as Markdown. Phases: 1) editor + toggle (merged #471), 2) spellcheck and Punakynä on CodeMirror (merged #472), 3)+4) composer integration and Markdown as the default (merged #473). Follow-ups: F7 for Markdown hits; quoted original's inline images (left out today).
- New mail in the visible list without a manual sync: merged (#468). Not yet verified against the Cube.

## Open questions

- **Later layout options.** Whether to add saved-view tabs, hide empty views, per-view reader overrides or incoming-mail presentation schedules. Do not block the accepted core UI/API work on these decisions.
- **Mailbox activity history.** Built on the owner's request of 2027-01-01 (U1 of the proposal): a drawer by day with an Undo on each row and the reason when there is none, opened from the top bar, the Edit menu or Cmd-K. Subjects are read from the mailbox when the history is opened and are not stored with the operation. Undo stays at 24 hours and the list shows the latest 100 operations. Sends and permanent deletes are not recorded, so they are not listed. Open: whether to list those too, undo for longer than 24 hours, and a page of all the mail of one operation (U2).
- **Dark email rendering and message-list density.** Sketches only; no implementation is approved. D1 proposes honoring an email's own dark CSS, otherwise darkening background and text while leaving images unchanged. For “space reclaim,” confirm whether Olli means screen space or disk/cache; S1 proposes one-line dense rows (~20 messages instead of 7), S1+S2 as the default density, and S3 as a separate opt-in shortcut toggle. GitHub Issues are disabled in this repository, so no issue was created; keep this proposal here until the tracker can accept it and Olli confirms the choices.

## Parked

- Nothing parked right now.

## Done

- Done (#684): Undo of a deleted virtual folder restores its star, badge and place even if other favourites changed in between. Found while looking into one failed run of `undoDelete.browser.test.mjs` on GitHub (2026-12-24). That run's own cause is not proven: thirteen runs here, slowed down or with late settings, did not repeat it.
- **Reply extraction parsers (PRs #33/#34; developer foundation).** Conservative plain-text segmentation and DOM-based sanitized HTML segmentation share the accepted result schema. Combined email/views tests, vet and macOS app-package build pass. Service/cache wiring, reader UI and actual-mail fidelity checks remain subsequent work.
- **Reply-extraction schema and fixture corpus (PR #30; developer foundation).** Shared block/status/source-range validation and 22 synthetic text/HTML fixtures. No parser or conversation-reader UI is implemented by this change.
- **Virtual-folder timestamp/subject query repair (PR #32; unreleased).** Normalize legacy Go timestamps for windowed list/search/count/unread queries and tolerate NULL subjects. Affected Go tests/vet and macOS app-package build pass. Actual mailbox verification and header-refresh/exclude-mode follow-ups remain open.
- **Narrower default pane widths (PR #28; unreleased).** Sidebar and message list default to 260px and 320px. The migration applies once; widths chosen afterwards are preserved. PR CI and 26 focused pane/sidebar/deletion checks passed; the running layout remains unverified.

- **Virtual-folder criteria and default sync (v0.3.15).** Saved folder sets expanded into full cross-account views with include/exclude folder selection, read/unread, starred/unstarred, replied/unreplied, and date window (7d, 30d, 90d, 1y, all-time) criteria. Removed hardcoded unread-only constraint; criteria apply consistently across conversation lists and in-folder search. Default sync period updated to All Messages (0 days) across models, OAuth, and UI, with migration 52 upgrading legacy defaults.
- **Command palette and Gmail shortcuts (v0.3.14).** Alfred-style quick launcher (`⌘P` / `Ctrl+P`), Gmail standard shortcuts (`v`, `e`, `c`, `r`, `a`, `f`, `x`, `/`, `!`, `#`, `z`, `Shift+I`, `Shift+U`, `o`, `u`), shortcut dialog layout stabilization, configurable mark-as-read delay, sidebar subfolder tree navigation, and i18n cleanup.
- **Keyboard shortcut overlay and discoverability (v0.3.13).** Unified keyboard shortcut registry, searchable `?` reference dialog, and UI tooltips and key hints.
- **Gmail API integration (v0.3.13).** Server-side search using Gmail query syntax and native mark-as-spam / not-spam actions through the Gmail API, with graceful fallback to IMAP.
- **Composer quick replies (v0.3.13).** Saved snippets managed from the composer footer without mutating draft state.
- **Local cross-account filters (v0.3.13).** Automatic routing of incoming mail across accounts based on rules, using confirmed copy before source deletion.
- **ICS event handoff (v0.3.13).** Standard `.ics` event creation and handoff to system calendar.
- **Accessibility and localization (v0.3.13).** Localized accessible names across Contacts and shared UI kit controls.
- **Routine header-only IMAP sync (v0.3.12).** Body content loaded on demand.
- **Finnish localization and macOS window conventions (v0.3.12).** Finnish translations, `⌘,` shortcut, title-bar maximize.
- **Unified virtual folders (v0.3.10).** Saved views across selected folders and accounts, including sidebar management, message listing, and unread counts.
- **Postilaatikko product naming (v0.3.10).** Updated visible product branding while retaining compatibility-sensitive app identifiers.


Create-filter UI follow-up is in review preparation on `agent/create-filter-ui`: message-derived conditions, settings CRUD/order, multiple-account scope, List-ID, same-account moves and mark-read/archive/Trash actions. Existing-mail application is explicit, limited to 500 locally matched messages, and helper jobs are durable. Migration 82 has schema clearance and follows merged migration 81. Hidden destination pause/resume is integrated; final review and CI gate the merge.
