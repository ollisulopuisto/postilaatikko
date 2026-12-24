# Linux helper user service

This guide describes the Linux systemd user-service implementation. It is not a claim that deployment, logout, reboot or real-mail delivery has been tested on a clean Ubuntu VM.

## Install and keep it updated (quick path)

Releases made after this change carry a static helper per architecture plus `SHA256SUMS`. As the user that should own the mail data (not root):

```sh
ARCH=amd64   # or arm64, e.g. Oracle Ampere / Raspberry Pi
BASE=https://github.com/ollisulopuisto/postilaatikko/releases/latest/download
curl -fLO "$BASE/postilaatikko-helper-linux-$ARCH" && curl -fLO "$BASE/SHA256SUMS"
sha256sum --ignore-missing -c SHA256SUMS
install -D -m 755 "postilaatikko-helper-linux-$ARCH" ~/.local/bin/postilaatikko-helper
~/.local/bin/postilaatikko-helper setup --address HOST
```

`setup` prints a pairing code; everything else, including adding accounts, happens in the desktop app. It also installs `postilaatikko-helper-update.timer`, which once a day runs `postilaatikko-helper update --restart`: it downloads the latest stable release's binary for this architecture, checks it against that release's `SHA256SUMS`, runs it once to confirm it starts and reports the expected version, replaces the binary in place and restarts the service. Keep the binary in a directory your user can write (such as `~/.local/bin`). Pass `--no-auto-update` to `setup` to turn this off, and run `postilaatikko-helper update` (or `update --check`) by hand instead. `postilaatikko-helper version` shows the installed version.

If the restarted service is not running 20 seconds after an update, the updater puts the previous binary back (kept as `postilaatikko-helper.prev`) and restarts it. A rollback restores the binary only: a database the new version already migrated stays migrated, so take a copy of `aerion.db` before updating across a schema change if you need to go back.

To follow `main` instead of stable releases, run `postilaatikko-helper auto-update --channel edge`. A build is published for a commit on `main` only after all its tests pass, and only when the helper changed. The helper checks the rolling `helper-edge` pre-release every 15 minutes. Edge builds are installed only when `gh attestation verify` confirms their signed build provenance: built by this repository's `helper-edge.yml` workflow from `main` on a GitHub-hosted runner. Install the GitHub CLI (`apt install gh`) first; without it, edge updates fail closed. `auto-update --channel stable` returns to daily stable checks, and `auto-update --off` turns updates off. Edge builds are versioned `vVERSION.RUN` (for example `v2026.12.02.1.57`).

Limit: the checksum comes from the same GitHub release as the binary, so it protects against a corrupted download, not against a compromised release or repository. Signed releases are a follow-up.

## Requirements and scope

Use a Linux build of `postilaatikko-helper`, systemd with a working user manager, and an already configured helper-local account profile. Keep the executable at a stable absolute path. Do not run the user service as root. The helper does not install itself or create mail accounts through `install-agent`.

**Easiest path:** `postilaatikko-helper setup --address HOST` does everything below in one step (database, identity, self-signed API certificate, service, linger, pairing code). See [remote service setup](REMOTE_MAILBOX_SERVICE.md#quick-start-pair-with-a-code-recommended). On Linux, `setup` uses the `encrypted-file` identity store by default, so it works on a headless server without a Secret Service.

`install-agent` forwards `--identity-store encrypted-file` into the unit's `serve` command; the default remains the keyring. With a keyring identity, the user's Secret Service must be available and unlocked when the service starts, and enabling linger does not unlock it after reboot. For the encrypted-file backend's limitations and threat boundary, read [HEADLESS_IDENTITY.md](HEADLESS_IDENTITY.md). Do not omit the backend flag or assume a same-named keyring identity is the same identity.

## Prepare the profile

Replace the paths below with absolute private paths. Use the same identity, data and queue options for all setup and administration commands. Never point `--data` at another machine's copied live database.

```sh
HELPER=/absolute/path/postilaatikko-helper
DATA=/absolute/private/mail-profile
QUEUE=/absolute/private/helper-queue
"$HELPER" bootstrap --data "$DATA"
```

`bootstrap` initializes or upgrades the helper database. When an installed helper is running, the Linux migration-pause path stops it before upgrading and the existing bootstrap logic restarts it afterward. Inspection or stop failures abort the upgrade. Do not run competing helpers against the same profile.

Configure accounts using the [headless account guide](HEADLESS_ACCOUNTS.md). If creating a new keyring identity is needed, initialize it once:

```sh
"$HELPER" init --identity studio --data "$DATA"
"$HELPER" public-key --identity studio --data "$DATA"
```

Do not reinitialize an existing identity. Verify public keys independently before pairing; see [SEND_LATER.md](SEND_LATER.md). No new pairing handshake is included here.

A desktop paired with a one-time code needs none of this for Send later: it schedules through the helper's mailbox API with no Studio key, extra port or helper CLI (see [REMOTE_MAILBOX_SERVICE.md](REMOTE_MAILBOX_SERVICE.md)). The Studio key channel and the `--identity studio` service below are the legacy path, for unpaired desktops and messages already queued.

## Install, inspect and control

The following installs a loopback-only Send Later service without mailbox sync:

```sh
"$HELPER" install-agent --identity studio --data "$DATA" --queue "$QUEUE" --no-sync
"$HELPER" agent-status
"$HELPER" stop-agent
"$HELPER" start-agent
```

Omitting `--no-sync` from `install-agent` enables mailbox sync, so choose deliberately. Existing TLS, host-allowlist and API listener flags can be passed at install time. Do not expose either listener remotely without following the TLS and host-allowlist requirements in SEND_LATER.md.

The installer exclusively creates `~/.config/systemd/user/postilaatikko-helper.service` with mode 0600 and newly created directories with mode 0700. It refuses to overwrite an existing unit, including a symlink. It runs `systemctl --user daemon-reload` and `systemctl --user enable --now postilaatikko-helper.service`. If either command fails, it reports the error and leaves the saved unit for inspection. Stop/uninstall it before changing its configuration.

`agent-status` reports `supported`, `installed` and `running`. A missing user bus is an error, not proof the service is inactive. Inspect the unit and logs directly:

```sh
systemctl --user status postilaatikko-helper.service
journalctl --user -u postilaatikko-helper.service
curl --fail http://127.0.0.1:8028/healthz
```

Use the configured port if it differs. Health checks only prove the Send Later process responds, not that accounts are paired, mailbox sync works or messages were delivered. The authenticated mailbox API is separate.

## What the running helper can reach

When `serve` starts, the helper limits itself (`internal/sandbox`) and writes one line about it to the journal: `The helper is locked to its own files.`

- **Files:** it can write only to its data and queue folders, the performance recording folder and the temporary folders. It can read those, its certificates and system configuration. The rest of the home folder, including the helper program and its service files, is closed. This uses Landlock (Linux 5.13 or newer, enabled by default in Ubuntu, Debian and Fedora).
- **Programs:** it can start only itself, to read mail (see below).
- **Local sockets:** closed, because the user's service manager listens on one and could start a program outside the lock. They stay open if passwords are in the desktop keyring, which needs one; a headless helper keeps them in its encrypted database.
- **Network:** not limited. Mail servers can be anywhere.

The lock is in the program, so an installed helper gets it with an update. Units written by a new `install-agent` or `setup` also set `NoNewPrivileges` and similar options. `ProtectSystem` and other file options are left out on purpose: in a user service, systemd can accept them and still not apply them.

If the kernel lacks something, the helper runs anyway and the journal line says what is missing. To check whether the lock causes a problem, set `POSTILAATIKKO_HELPER_LOCKDOWN=off` in the service's environment and restart it.

### Reading mail

Downloaded mail is taken apart and cleaned in a process of its own (`internal/mailreader`), started by the helper from its own program. It gets one mail at a time through a pipe and answers with the texts and attachments. It cannot open files, use the network or start programs, and it is replaced after 50 mails. The journal says at start: `Mail is read in a separate process without files or network.`

If a mail crashes or stalls that process, the mail is kept with its plain text and the others are not affected. If the process cannot be started at all, the helper reads mail itself and says so in the journal. That is also what happens in a helper you built yourself with shared libraries; build it with `CGO_ENABLED=0`, like the released one.

Still done in the helper itself: message headers, base64 and character sets of mail from Gmail's API, splitting replies from quotes, and unpacking an attachment when you open it.

## Logout and boot

The unit uses `Restart=on-failure` and `WantedBy=default.target`. A user manager normally follows login. To ask systemd to keep the user manager after logout and start it at boot, an operator can run:

```sh
loginctl enable-linger "$USER"
loginctl show-user "$USER" -p Linger
```

This may require administrator permission. It does not keep an offline/sleeping computer sending, unlock a keyring, guarantee network availability, or prove successful service startup. Verify logs and health after logout and a reboot before relying on it. 

## Uninstall

```sh
"$HELPER" uninstall-agent
```

This disables and stops the user unit before removing its file, then reloads systemd. Stop/disable failure preserves the unit. It does not delete accounts, queues, identities or mail data. Linger is independent; if you enabled it only for this helper, review other user services before considering `loginctl disable-linger "$USER"`.

## Manual VM smoke

Read `scripts/linux-helper-smoke.sh --help` before running it in a disposable Ubuntu LTS VM. It requires an existing throwaway keyring identity and an unlocked Secret Service, refuses an existing service unit or profile, bootstraps a new isolated database, installs without sync, restarts, probes health and uninstalls. It retains the profile for inspection. It is not wired into CI and does not initialize/delete identities, enable linger, reboot, pair devices or send mail. CI's `Linux helper (systemd)` job covers the headless path instead: `setup` with an encrypted-file identity under a real systemd user manager, pairing and account creation.
