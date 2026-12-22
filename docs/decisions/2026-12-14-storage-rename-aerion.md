# Storage names: Aerion → Postilaatikko (plan, 2026-12-14)

Owner asked for no "Aerion" in the app. On-screen text is done (#581). This plan covers the names that stay on disk and in the Keychain. No code yet.

## What is renamed

| Today | After | Where it shows |
| --- | --- | --- |
| `~/Library/Application Support/Aerion` | `…/Postilaatikko` | Finder, backups |
| `~/Library/Caches/Aerion` | `…/Postilaatikko` | Finder |
| `aerion.db` (+ `-wal`, `-shm`, `.pre-onerow`) | `postilaatikko.db` | data folder, Cube |
| Keychain service `aerion` | `postilaatikko` | macOS password prompts, Keychain Access |
| Linux `~/.local/share/aerion` etc., Windows `%APPDATA%\Aerion` | `postilaatikko` / `Postilaatikko` | file managers |
| Socket/lock dirs and temp prefixes (`aerion-<uid>`, `aerion-ics-*`, notification ids) | `postilaatikko-…` | nowhere persistent |

## What stays, on purpose

- The encryption key derivation strings (`aerion:<host>:…` in `internal/crypto`). Changing them makes every stored secret unreadable.
- Values stored in the database: OAuth choices `aerion-shipped` / `aerion-mail`, contact source `aerion`. Never shown; renaming them is a data migration with no user benefit.
- The extension manifest field `minAerionVersion` (an API contract).
- Old autostart entries the app already cleans up (`autostart_legacy.go`, Windows `Aerion` value).

## How

Steps, one PR each:

1. **One source for paths (no behaviour change).** Today the data folder is decided in two places (`internal/platform/paths.go` and the helper's own copy in `cmd/postilaatikko-helper/main.go`) and `"aerion.db"` is spelled out in about ten. Route all of them through `platform` (`DataDir()`, `DatabasePath(dir)`), with a test that no other package spells the folder or file name.
2. **Move the data folder and database, keep a way back.** At start, under the single-instance lock and before the database opens: if the new folder is missing and the old one exists, rename the old folder to the new name (same volume, atomic), then rename `aerion.db` and its side files. Leave symlinks `Aerion → Postilaatikko` and `aerion.db → postilaatikko.db`, so an older app or helper (rollback, or the helper updating after the app) still finds everything. If both folders exist, touch nothing, use the new one and log it. The helper owns the database, so it runs the move; the app only resolves paths. Before the move, copy the database aside as `postilaatikko.db.pre-rename` (as the one-row collapse does) if there is room.
3. **Keychain read-through.** Read the `postilaatikko` service first; if an item is missing, read it from `aerion`, write it under `postilaatikko`, and keep the old item. macOS may ask once to allow access to the old items (ad-hoc signed builds already ask after updates).
4. **Socket, lock and temp names.** Plain rename; nothing persists across a restart.
5. **Clean-up, two releases later.** Remove the symlinks and the old Keychain items, after the owner confirms the Mac and the Cube run on the new names.

## Tests

- Step 1: a source test that `Aerion`/`aerion.db` appear only in `internal/platform` (and the kept list above).
- Step 2: with a temporary home folder, every case: fresh install; old folder only (moved, symlinks left, contents and database intact, WAL kept); both exist (untouched); old path is already a symlink (no-op); move fails half-way (app still starts on the old path). An older build's path resolution still opens the database through the symlinks.
- Step 3: a fake keyring: item only under the old service is copied; an item under both is not overwritten.
- Live: the owner's Mac first, with a copy of the data folder made beforehand; the Cube last, at a time the owner picks, with a backup.

## Open for the owner

- When to run it on the Cube (the helper restarts; no long downtime expected, unlike the one-row collapse).
- One possible Keychain prompt on the first start after step 3.

## Step 2 as built (2026-12-23)

- `internal/storagemove` does the move; the app calls it right after the single-instance lock and before any file is opened.
- It needs both mailbox locks. If a helper on the same computer has the mailbox open, nothing moves and the next start tries again.
- The database's write-ahead log is folded in first, so a rename can never separate changes from the database.
- `platform.ResolveFolder` and `platform.DatabaseFile` accept both names, so a stop after any single step still finds the mailbox. Tests stop it after each one.
- No copy is made: a rename does not rewrite the database. Back up the folder before the first live run.
- Changed from the plan: the app runs the move, not the helper. The helper only renames its own database, and only on request, because the Cube updates itself from `main`.
- Windows is left on the old names.
- Attachment paths stored in the database still say `Aerion` and work through the link. Step 5 must rewrite them before it removes the link.

## Step 3 as built (2026-12-23)

- `internal/osvault` is the only place that touches the keyring under the app's name (guarded by a test). Reads fall back to `aerion` and copy; writes also update an existing `aerion` item; deletes remove both.
- Not covered: a password changed in an earlier version after an upgrade. The newer version keeps its own copy.
- Send later device keys already have a keyring name of their own and are unchanged.
