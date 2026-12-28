# Connect a desktop to a remote mailbox service

The desktop can connect to a user-operated Postilaatikko helper on another computer. The service host owns account credentials and mailbox data. Remote access uses the same authenticated API as localhost, with HTTPS and per-device revocable API grants.

## Quick start: pair with a code (recommended)

On the computer that will run the helper (for example a Linux server reachable over Tailscale), run one command as the user that should own the mail data:

```sh
postilaatikko-helper setup --address HOST
```

`HOST` is the name or IP address your desktops use to reach that computer; add `:PORT` to use a port other than 8029. `setup` creates the mailbox database, the helper identity and a self-signed certificate for the mailbox API, installs and starts the per-user background service (systemd on Linux, launchd on macOS), and prints a one-time pairing code. On Linux it also tries to enable lingering so the service runs without a login session; if that needs an administrator it prints the single `sudo loginctl enable-linger` command to run.

In Postilaatikko open **Settings → Accounts → Mail comes from → Change… → Pair with a helper on another computer**, paste the code and choose **Pair**. The desktop pins the helper's certificate, proves it knows the code over that TLS connection, verifies the helper's reply and stores the resulting device grant in the OS keychain. Then add mail accounts in **Settings → Accounts** as usual: they are created on the helper.

- A code works once and expires after 15 minutes. Five wrong attempts delete it. Run `postilaatikko-helper pair-code` for a new code, for example for a second desktop.
- The helper prints each pairing (`Paired: <device> …`). `postilaatikko-helper api-client list` shows paired devices and `api-client revoke --client ID` removes one.
- Re-running `setup` keeps the data, identity and certificate and reinstalls the service. Replacing the certificate would require re-pairing every desktop.
- The pairing protocol (`docs/plans/2026-11-25-helper-pairing-protocol.md`) has not yet had the external cryptographic review that is required before a stable release.

## Add a phone

A phone can schedule mail through the helper with the Open Mailbox app. In Postilaatikko open **Settings → Accounts → Phones → Add a phone…** and point the phone's camera at the QR code. The app asks before it connects.

- The phone may only schedule: it holds `schedule.read` and `schedule.write`. It sees your sender addresses and the messages waiting to be sent (up to three recipients and the subject), also those scheduled on the computer, and can cancel them. It cannot read other mail.
- **Phones** lists them by name, with **Remove**. Mail a removed phone had scheduled is still sent.
- The code works once, for 15 minutes. A new code or a restart of the helper ends it.
- The helper's address must have a certificate the phone trusts, for example from `tailscale serve`. A helper with the self-signed certificate that `setup` makes cannot be used.

The API behind it:

- `POST /v1/phones/code`, `GET /v1/phones` and `DELETE /v1/phones/{id}` need `account.manage`, `schedule.read` and `schedule.write`. The last two see only clients that can schedule and do nothing else, so they cannot end a computer's access.
- The QR code holds `openmailbox://pair?helper=<https origin>&code=<code>`.
- `POST /v1/pairing/phone` with `{"code", "deviceName"}` and no token answers `{"data": {"token", "clientId", "capabilities"}}`. A wrong code gives 403 `pairing_failed`. When no code can be used, the route does not exist and gives 401. More than 10 attempts in a minute give 429.
- The code is 128 random bits. The helper keeps only its digest, in memory. There is no channel binding as in the desktop's pairing, because an app cannot do that and a proxy such as Tailscale ends the TLS: the protection is HTTPS with a trusted certificate.

## Manual setup

The manual setup below (your own WebPKI certificate and a hand-copied token) still works.

## Prepare the helper

Configure a trusted TLS certificate whose names match the service URL, then start the helper's API listener on the intended network interface. Set the exact accepted host name with `--api-allowed-host`; non-loopback API binds require both TLS files and an allowlist. For example:

```sh
postilaatikko-helper serve \
  --api-listen 0.0.0.0:8029 \
  --api-tls-cert /path/to/fullchain.pem \
  --api-tls-key /path/to/private-key.pem \
  --api-allowed-host mail.example.net \
  --sync
```

Expose the port only through the operator's intended firewall or reverse-proxy configuration. The helper's Host allowlist must contain the exact host in the desktop URL. Do not expose the API over plain HTTP.

Create a separate, least-privilege API grant for each desktop. The minimum for browsing and reading is:

```sh
postilaatikko-helper api-client create \
  --name "Laptop desktop" \
  --capability mail.read \
  --capability mail.body.fetch
```

The command prints a one-time bearer token and a client ID. Transfer the token to that desktop through a private channel. It is stored in the desktop's OS keychain; do not put it in shell history, source control, logs, or a URL. Add only capabilities the device needs when creating the grant. The current helper CLI creates a replacement grant to change capabilities. A desktop that uses Contacts over the helper additionally needs `contacts.read` and `contacts.write`, plus `contacts.manage` if it may add or reauthorize contact sources. Grants created before these capabilities existed keep working for mail; contact calls fail with `capability_denied` naming the missing capability until the grant is recreated with them. Connecting the mailbox service itself is unchanged.

## Connect and revoke

In Postilaatikko, open **Settings → Accounts → Mail comes from → Change…**, enter the helper's HTTPS URL (for example `https://mail.example.net:8029`) and the one-time token, then connect. The desktop checks the helper's API version and required read capabilities before saving the connection. It uses the platform's normal TLS certificate and hostname validation.

Disconnecting removes the local keychain token and restores the default localhost endpoint. It does not revoke the grant on the helper. To revoke it, use the client ID from creation:

```sh
postilaatikko-helper api-client revoke --client CLIENT_ID
```

List active clients with `postilaatikko-helper api-client list`. Revocation takes effect on subsequent API requests. If a configured remote service is unavailable or rejects the device, the desktop reports the failure and does not switch to its local mailbox database.

The helper host is trusted with account authorization and mailbox data, including prepared content needed for scheduled sending. This connection is not end-to-end encrypted from the service operator. Protect the host, its credentials, database, logs, backups, TLS keys, and network access accordingly.

## Send later over the paired connection

A desktop paired with a one-time code can queue, list, reschedule and cancel scheduled messages through the helper's mailbox API; it needs no Studio key, extra port or helper CLI. Routes (bearer token, capabilities `schedule.read` for reads and `schedule.write` for changes):

- `POST /v1/scheduled-sends` with an `Idempotency-Key` UUID (the job ID). The body holds `accountId`, `from`, `to` (all envelope recipients including Bcc), `rfc822` (the prepared message, base64, with one stable Message-ID and no Bcc header), optional `gmailThreadId` and `repeat`, and `dueAt` as RFC 3339 with an explicit zone. The same key with the same message returns the existing status; a different message is a 409.
- The body may be up to 15 MiB, which fits a prepared message of 10 MiB. Other routes keep the 1 MiB limit.
- `GET /v1/scheduled-sends/senders` lists the accounts that can send, as `accountId` and `addresses` only. A client with just `schedule.read` and `schedule.write` (for example a phone) can use it instead of `GET /v1/accounts`, which needs `mail.read`.
- `GET /v1/scheduled-sends`, `GET /v1/scheduled-sends/{id}`, `POST /v1/scheduled-sends/{id}/cancel`, `POST /v1/scheduled-sends/{id}/reschedule` (`{"dueAt": ...}`). Once delivery has started, cancel and reschedule return 409.

Jobs use the same encrypted queue and worker as the older Studio channel (the payload is sealed with the helper's own key), and the helper sends with its stored account credentials.

**No setup after pairing.** Once a desktop is paired with write access and the helper supports these routes, the Send later dialog schedules through the service on its own. It hides the "Studio connection" section and says "Sent by your mailbox service at the chosen time." There is no Studio key to create, no helper key to compare and no account ID to enter. If the helper is older, the device is read-only or the helper denies the `schedule.*` capabilities, the dialog keeps the Studio connection section.

**The Studio key channel is legacy.** It stays for unpaired setups and for messages already queued through it; those still show in the Scheduled pane and can be cancelled or rescheduled there. New messages on a paired desktop go through the service.

Limits to know about:

- The Scheduled pane lists service jobs together with legacy ones, sorted by due time. While a message is pending, the helper returns its account, sender, recipients and subject. Once it is sent or cancelled the helper keeps nothing readable, so those rows show state and time only.
- Cancel, refresh and reschedule work on service jobs. Once the helper has started delivery it answers 409, and the desktop shows "This message is already being sent and can no longer be changed." Retry does not apply; the helper retries on its own.
- Messages are prepared without the local S/MIME and PGP stores, so signing or encrypting a scheduled message is refused on the service route.
- The draft is deleted once the helper has confirmed the job. Editing a scheduled reply in its thread saves it as a draft again before cancelling the job.
- Every change to the queue is announced on the event stream as `scheduledsend.changed`, and open windows reload. A device paired before scheduling existed is told to pair again. The list shows at most the helper's first 100 jobs.
- If a create call times out, scheduling the same draft for the same time again does not create a second job.

## What runs on each computer

When a remote endpoint is already configured, desktop startup opens only the device database. It does not open the local mailbox database, construct local provider clients, or start local mailbox sync workers. The helper owns mailbox storage and provider work; the desktop keeps rendering, device preferences, content policy and certificate trust locally. The helper downloads the text of new inbox mail when it arrives; for other mail the desktop asks, by its content policy, when the pointer rests on a row. New mail comes with the helper's regular sync; Refresh in the desktop has the helper sync at once. Changing an existing desktop connection does not retroactively prove that its current process has released local resources: restart the desktop to enter the remote-only startup path.

Supported remote paths include mailbox lists/search/counts, message and attachment reads, drafts and immediate send through the helper, and mailbox actions with helper-owned Undo. A configured remote service failure is reported without silently switching to the local mailbox database.

The desktop's device database also holds what is being written there: mail waiting for the end of Undo Send, and the undo steps of drafts with their attachments, until the draft is sent or discarded.

Remote mode is not yet at local-mode feature parity. Calendar service operations and S/MIME/PGP remain explicitly unavailable, and ROADMAP.md lists the smaller gaps under "What remote mode still cannot do". A function that a window can call must ask the helper or return an error: there are no mail stores to fall back on, and Wails sends no answer for a call that panics. `TestEveryWindowCallAnswersWhenTheMailIsElsewhere` checks this for every function named in the windows' source. Native two-computer delivery, failure recovery and CPU/RSS savings remain acceptance work, not guarantees established by compilation or API tests.

The first connection still needs a way to configure the helper URL and grant; configuring it is distinct from migrating accounts, provider credentials or mail to a new host. Back up and provision the trusted helper separately. Connecting a desktop must not be treated as implicit permission to transfer private signing/decryption keys.

For source details, see `app/app.go` (`Preflight`, `startRemoteWorkspace`) and the HOSTED-SERVER-051 onward entries in `TASKS.md`. The owner-operated mailbox mode described here is distinct from the hosted zero-knowledge design, which must not keep a full mailbox or provider credentials on its server.
