# Changelog

## Unreleased

### Fixed

- Account menu `l` (logout) and `r` (reconnect) now act on the selected
  account, not the active account.
- `storage.AddMessage` now updates a missing raw media payload even when the
  message already has a thumbnail; existing thumbnails are kept.
- Logout now uses one path, removes `media.json.bak`, and keeps the media
  folder.
- The status cache keeps at most 100 statuses and drops the oldest ones.
- `--add-account` reports an error when the account registry cannot be
  reloaded.
- TXT chat export now writes every reaction, matching JSON export.
- The footer is truncated instead of becoming empty when it is wider than the
  screen.

### Changed

- Removed unused media wrappers, the unused app name constant, unused UI
  styles, and the unused `contactSearching` field.
- Preview protocol detection is shared between renderers.

## v0.7.0

Architecture refactoring and codebase cleanup. No v0.6.1 feature was removed.
The update checker, startup update banner, and self-update behavior are
preserved. The application version is now `0.7.0`.

### Changed

- `cmd/wa/main.go` is the entry point; root `package app` is now only the
  orchestration layer (`app.go`, `accounts_state.go`, `ui_env.go`).
- `internal/security` holds AES-256-GCM cache crypto, key management, and
  masked file logging.
- `internal/util` holds shared helpers and atomic file writes.
- `internal/config` holds the version constant.
- `internal/storage` holds the encrypted store, statuses, search/edit helpers,
  account registry, folder layout, and legacy migration.
- `internal/media` holds upload validation, media download, thumbnails, image
  metadata/EXIF orientation, and terminal preview rendering.
- `internal/whatsapp` holds the whatsmeow client, connection lifecycle, event
  handling, reconnect loop, and message sending.
- `internal/export` holds TXT/JSON chat export.
- `internal/updater` holds release checks, checksum verification, and
  self-update. The startup notice and TUI refresh use `updater.Hooks`.
- `internal/ui` holds the Bubble Tea model, views, modals, emoji picker,
  preview glue, and demo data. It talks to services through `ui.Env`.
- `.gitignore` anchors `/media/` so package paths under `internal/media` are
  tracked; `wa.bak` and `.wa-update-*` are ignored.

### Tests

- Tests moved next to their packages (storage, media, whatsapp, export,
  security, ui, updater).
- Updater regression tests cover old versions detecting newer releases, API
  403 with a working redirect, both methods failing without a false notice,
  current version showing no notice, banner refresh while the TUI runs, and
  `--update --yes`.
- Storage tests cover encrypted reload, plaintext migration, missing/invalid
  keys, corrupt cache preservation, old schema compatibility, account
  migration, conflicts, logout cleanup, and permissions.
- UI tests use a deterministic `ui.Env` implementation and still cover chat
  list, search, reply/react, emoji, media preview, story viewer, modals, and
  responsive layout.

## v0.6.1

- Fix update notice when the GitHub API is rate limited: prefer the public
  `releases/latest` redirect and use the API as fallback.
- Keep the `Update tersedia` notice at the top of the TUI on every start until
  the binary is updated.

## v0.6.0

- Multi-account support with per-account folders and safe legacy migration.
- Contact and group manager, filtered global message search, image previews.
- Linux-only release builds (amd64, arm64).

## Earlier releases

See the GitHub releases page for v0.1.0 through v0.5.0.
