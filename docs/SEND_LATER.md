# Send Later with a Mac Studio helper

P-011 has a review-stage helper/SMTP path, composer controls, and a paged Scheduled view. It is not marked complete or released: live delivery, keychain/login lifecycle, native failure recovery and independent security review are still outstanding. Automated queue/recovery regressions now cover the boundaries listed below. The initial transport is a direct helper connection; there is no hosted relay or paid hosted sender in this implementation.

## Set up the Studio

Install Postilaatikko on the Studio and configure its mail accounts and sender identities there. Keep the machine awake and connected. The helper uses those local account credentials; clients never upload passwords or OAuth tokens.

macOS app builds bundle the helper at:

```sh
POSTILAATIKKO_HELPER="/Applications/Postilaatikko.app/Contents/MacOS/postilaatikko-helper"
"$POSTILAATIKKO_HELPER" init --identity studio
"$POSTILAATIKKO_HELPER" accounts
```

That file is a small launcher: the helper itself is inside the app's own program, which runs without a window when it is started this way. Use it where it is, or make a link to it; a copy taken out of the app does not work. Activity Monitor shows the running helper under the app's name, and `ps` shows its full path.

`init` prints the Studio's public key and creates its private key in the OS keyring. Run it once. Later, use `public-key --identity studio` to display the same public key. A missing/locked key stops delivery; the helper does not silently generate a replacement.

`accounts` prints the helper-local account IDs. Account IDs from another computer may differ, even for the same email address.

## Pair a composing device

1. In the composing device's Postilaatikko composer, choose **Send Later → Studio connection → Create device key**.
2. Read its public key directly on that device and grant it only the required account/sender pairs on Studio:

```sh
"$POSTILAATIKKO_HELPER" pair --identity studio \
  --client-key 'VERIFIED_DEVICE_PUBLIC_KEY' \
  --allow 'STUDIO_ACCOUNT_ID=sender@example.com'
```

Repeat `--allow` for more account/sender pairs in the same command. A new `pair` command for the same key replaces its permission set. To revoke a device, run `revoke --identity studio --client-key 'DEVICE_PUBLIC_KEY'`; pending jobs from that key are blocked. A delivery already inside SMTP cannot be recalled.

3. In the composing device's connection form, enter the Studio address, verify the Studio public key directly against its `public-key` output, and enter the helper-local account ID. Save the connection. Each local mail account has its own helper account mapping.

Keep the key comparison independent of an untrusted server or relay. Accepting a replacement key solely because a server supplied it would defeat E2EE.

## Run the helper

For the same Studio's app, start with the default loopback connection:

```sh
"$POSTILAATIKKO_HELPER" serve --identity studio
```

The Send Later endpoint defaults to `http://127.0.0.1:8028`. The authenticated mailbox API runs separately at `http://127.0.0.1:8029`; create a scoped API credential with `postilaatikko-helper api-client create` before using it. See [the API guide](API.md) for client and remote TLS setup. Send Later content and acknowledgements remain end-to-end encrypted and authenticated.

```sh
curl --fail http://127.0.0.1:8028/healthz
```

`/healthz` reports only whether the Send Later helper process is serving requests; it does not expose account, queue, or message data. The mailbox API requires a bearer token and checks its granted capabilities.

Off-loopback connections require HTTPS with a certificate trusted by the client, plus an explicit allowlist of the exact Host names the listener answers:

```sh
"$POSTILAATIKKO_HELPER" serve --identity studio \
  --listen '0.0.0.0:8028' \
  --tls-cert '/absolute/path/studio-certificate.pem' \
  --tls-key '/absolute/path/studio-tls-key.pem' \
  --allowed-host 'studio.example.com'
```

Non-loopback `--listen` refuses to start without at least one `--allowed-host`; repeat the flag for each accepted name (exact match, no wildcards). The client would use the corresponding reachable HTTPS hostname, and it must match an allowed host. Redirects and untrusted TLS certificates are rejected; the pinned helper key is an additional E2EE identity check. Request size, concurrent request count and network timeouts are bounded. The helper caps its logical queue at 10,000 job records and 512 MiB of encrypted envelopes. Existing jobs can still be cancelled at capacity. Revision tombstones are retained to reject delayed replays; there is no automatic history pruning. SQLite WAL and free pages can use additional disk space. A public relay remains a separate deployment with its own quotas, retention policy and rotation requirements.

To run the existing bounded, header-first mailbox sync scheduler and automatic filters in the foreground, pass `--sync`:

```sh
"$POSTILAATIKKO_HELPER" serve --identity studio --sync
```

The helper and desktop share a process lock, so they do not sync concurrently. If the desktop owns the lock, the helper keeps Send Later and its API available while it waits, then takes sync ownership after the desktop exits. If the helper exits while the desktop is open, the desktop can reacquire the lock and resume its scheduler. Sync uses periodic polling as its recovery path. Optional Gmail Pub/Sub pull reception provides faster change hints without adding an inbound listener; the helper renews Gmail watches daily and acknowledges notifications only after the existing incremental sync succeeds.

### Optional Gmail Pub/Sub notifications

Before enabling Pub/Sub, configure a Google Cloud project that matches the project used by the Gmail OAuth client, enable the Pub/Sub API, create a topic and a **pull** subscription, and grant `gmail-api-push@system.gserviceaccount.com` the Pub/Sub Publisher role on the topic. Grant the identity used by the helper Pub/Sub Subscriber on the subscription. Gmail requires the topic to be in the same developer project that executes `users.watch`; use a project and OAuth client you can administer to create the topic and grant that permission. Watches expire and should be renewed daily. See Google's [Gmail push setup](https://developers.google.com/workspace/gmail/api/guides/push).

For a local user account, set up Application Default Credentials with `gcloud auth application-default login`. For a service-account identity, pass a protected credentials JSON path with `--gmail-pubsub-credentials`; never put its contents in shell history or source control. The Gmail account must already be configured in Postilaatikko with a Gmail OAuth grant that allows watch and history reads.

```sh
postilaatikko-helper serve --sync \
  --gmail-pubsub-project my-google-project \
  --gmail-pubsub-topic projects/my-google-project/topics/postilaatikko-mail \
  --gmail-pubsub-subscription projects/my-google-project/subscriptions/postilaatikko-mail
```

Pass the same flags to `install-agent` to persist the configuration. Add `--gmail-pubsub-credentials /absolute/path/service-account.json` when using a service-account key file. The subscription must already exist and refer to the configured topic. With none of the Pub/Sub flags, the helper uses periodic sync only; partial Pub/Sub configuration is rejected.

The desktop routes bounded conversation pages, search, thread reads, explicit body fetches, and supported same-account mail actions through the authenticated local API when connected. Routine lists and sync remain header-only, and message bodies remain on demand. The helper applies saved cross-account filter rules while it owns the sync lock. Cross-account user moves remain on the desktop path until account-aware Undo is available.

Install the macOS login agent to keep the service independent of the desktop. It enables bounded mailbox sync and automatic filters by default; use `--no-sync` only for a Send Later-only agent:

```sh
"$POSTILAATIKKO_HELPER" install-agent --identity studio
# Optional: install only the Send Later endpoint and authenticated API.
"$POSTILAATIKKO_HELPER" install-agent --identity studio --no-sync
```

It starts at login and restarts after failure. Use `uninstall-agent` to stop and remove it before changing its configuration. A login agent requires that user to be logged in; the keychain must be available. It does not make a sleeping/offline Studio able to send. The mail UI can be closed while the helper runs. Restarting/upgrading during a send can leave an ambiguous outcome that needs inspection.

On macOS, General Settings also shows whether the bundled background service is installed and running. Use **Install and start background service**, **Start background service**, or **Stop background service** there. Stop keeps the LaunchAgent configuration installed; closing the desktop does not stop the service. Use the helper's `uninstall-agent` command when you want to remove its configuration.

Custom app-data and queue locations are supported through explicit `--data` and `--queue` flags; use the same values for setup, serve, pairing and administration. The queue directory must be private (owner-only). Do not point it at a shared/home directory and do not upload its database to a relay.

## Schedule and manage messages

Pick a future local date/time in **Send Later**; the dialog shows the resolved timezone. The app saves the draft, prepares/signs/encrypts MIME once, seals the complete command for Studio, and durably saves those encrypted bytes locally before submission.

Only a verified encrypted acknowledgement from Studio's durable queue counts as accepted. Offline submissions retain their exact encrypted request for **Retry saved request**. Do not create another job because a network request timed out. Draft-linked uniqueness and atomic SQLite arbitration across composer processes prevent a draft from winning both Send Now and Send Later. A Send Now attempt leaves a small durable marker even on failure, since the provider might have accepted it: inspect delivery before using a new draft to schedule that content. Ordinary Send Now retry behavior is unchanged; this is not an exactly-once SMTP guarantee.

The **Scheduled** pane provides all-account or per-account filters, active/history pages of 40 messages, encrypted local previews, last confirmed status, cancellation, time-only rescheduling, and bounded status refresh. It is mounted by the main app when the `scheduled` view is selected. Its sidebar entry is left for coordinator integration with the concurrent sidebar changes. Composer dialogs retain their per-account latest-100 list, including detached composers. The pane never loads attachments during normal refresh; two visible statuses are refreshed per 15-second interval, and polling stops when the pane closes. Locked/unavailable client keys allow cached status metadata, while previews and actions require the key.

**Cancel delivery** succeeds only when Studio confirms it before delivery starts. Offline cancellation stays pending and must not be treated as recalled mail. **Reschedule** submits a higher authenticated revision with the new future time, preserving the prepared MIME, Message-ID and signatures. Changing recipients, content or attachments requires cancelling the old job and composing a new one. If delivery already started, the rejected change reconciles to the helper's real status instead of claiming success. A missed due time is delivered when the awake, authorized helper next processes its queue; an ambiguous interrupted SMTP attempt instead requires inspection.

The original draft remains until this client refreshes a delivery-confirmed `sent` status. Cleanup compares the scheduled draft fingerprint and exact local row version. Synced drafts additionally require matching UIDVALIDITY, application draft markers, and a streamed body hash check before deleting the recorded remote UID. Edited drafts, legacy drafts without proof, or remote content that cannot be verified are preserved with a visible cleanup outcome. A save racing local deletion creates a new draft instead of losing the edit. Sent-copy failures preserve the original draft and encrypted payload for manual repair; queue acceptance alone never deletes a draft. Cleanup does not run while the composing device/app is offline, and does not affect routine header-only sync.

The helper sets the Date header to the time it hands the mail to the provider, in the time zone the mail was written in, so the mail is not dated when you scheduled it. Only that outer header changes: signed and encrypted content and the Message-ID stay as prepared. The copy in Sent has the same date.

Raw MIME is limited to 10 MiB. Apart from that header, prepared payloads are immutable; large attachment streaming, relay transport, automatic Sent-copy repair and multi-device job discovery remain outside this helper milestone. Paired static keys have no forward secrecy, and key rotation/history retention still need an explicit migration design. Keep queue metadata/tombstones when backing up or moving a helper, so old encrypted submissions cannot be replayed as new deliveries.

### Repeating sends and mailing-list mode

The Send Later dialog has a **Repeat** row (every N days, weeks or months; ends never, after N sends, or on a date) and a **Mailing list** choice. The first send is the chosen time; later runs are computed from it in your time zone, so 09:00 stays 09:00 across daylight-saving changes and a monthly send on the 31st goes out on the last day of shorter months.

- One queue row is the series. The Studio queues the next run in the same database update that follows provider acceptance of the current one. A crash between the two leaves the row in `sending`, which becomes `outcome_unknown` and stops the series; it never sends twice.
- A failed, rejected or uncertain run stops the series until you inspect it. Runs missed while the Studio was off are skipped, not sent late in a batch.
- Each run gets its own Message-ID (derived from the job and run number, so a retry reuses it). The text, attachments and recipients are the ones prepared at scheduling time.
- Cancel and Reschedule use the normal revision. Rescheduling restarts the series at the new time; its runs get fresh Message-IDs.
- Mailing-list mode sets To to your sender address and moves every other recipient into Cc or Bcc once (Bcc by default). It sends one identical message. There is no unsubscribe link, no per-recipient copy and no merge field; recipients ask you to remove them. Gmail limits a free account to 500 recipients per message and 500 messages a day.
- A repeating series keeps its source draft, because the job is still queued.

## Ambiguous SMTP results

If a connection fails after message data was submitted, the provider may already have accepted it. Studio records `outcome_unknown` and does not automatically resend. Check the provider's Sent folder and delivery evidence before resolving it locally:

```sh
"$POSTILAATIKKO_HELPER" list --identity studio
"$POSTILAATIKKO_HELPER" resolve --identity studio \
  --job 'JOB_UUID' --revision 1 --outcome sent
```

Use `--outcome failed` only after confirming the provider did **not** accept the mail. It is not an instruction to retry blindly. A lost acknowledgement to SMTP does not become exactly-once delivery merely because the MIME has a stable Message-ID. Sent-copy errors after provider acceptance are recorded as sent with a warning and retained encrypted payload; they never trigger a resend. Automatic Sent-copy repair remains future work.

## Security scope and remaining review

E2EE protects composing-device ↔ trusted-helper content and status responses, including recipients, attachments, account choice and due time. Public keys, sizes and traffic timing remain visible to a relay. Helper-local status metadata is not sent in plaintext. Private keys use the OS keyring without plaintext fallback; mail credentials remain on Studio in its existing credential store.

Static paired keys do not provide forward secrecy for previously captured ciphertext. This does not itself encrypt ordinary outbound email for its final recipient; existing S/MIME/PGP settings are applied before scheduling. Live/helper login verification, provider fault checks, key rotation and independent security review remain required before release. Automated regression coverage is described below; it does not establish real delivery or a complete security audit. See the [implementation plan](plans/2026-10-24-send-later.md) for the complete checklist.


## Automated verification and native acceptance

P-011-SEC adds real encrypted-command and SQLite tests for lost durable acknowledgements with exact-byte retry, old receipt rejection on fresh queries, cross-client ownership, stale status after confirmed cancellation, cross-process Send Now/schedule arbitration, and concurrent helper claim/cancel/reschedule behavior. Recovery tests cover active-claim grace periods, stale worker completion, revision-bound manual resolution, transport failure classes and retry limits, and an injected database completion-write failure after provider acceptance. Ambiguous acceptance never automatically retries; recoverable encrypted payloads remain available.

A regression using a temporary app database and an in-process mock keyring reproduced missing Gmail OAuth credentials incorrectly becoming `outcome_unknown` before any provider submission. Local credential lookup/refresh failures now retain the authorization-required classification, consistent with SMTP. This test does not access the login keychain or a real account.

The Mac Studio acceptance gate remains open: verify direct and remote paired delivery with the mail UI closed; cancellation/rescheduling before and during provider submission; sleep/offline missed times; helper termination/restart and reboot/login-agent recovery; locked/missing keys and expired/revoked credentials; ambiguous provider acceptance; Sent-copy failure and draft cleanup racing live edits. Check real Gmail/SMTP/IMAP, recipient/Bcc/attachment fidelity and provider Sent evidence. Automated SQLite and HTTP fault injection cannot substitute for those checks. See the [P-011-SEC handoff](diagnostics/2026-10-29-send-later-security-recovery.md) for reproducible commands and limits.
