# Architecture — whatsapp-terminal v0.6.1 (pre-refactor audit)

This document records the audit performed before the v0.7.0 refactoring. It is
a snapshot of the current layout and the dependency map used to plan the split.

## Current layout

All application code lives directly in the repository root as `package main`:

| File | Responsibility |
| --- | --- |
| `main.go` | Flags, account lifecycle, TUI startup, signal handling, `runTUI` |
| `wa.go` | WhatsApp client, connection lifecycle, event handling, sending/editing/revoking/forwarding/reactions |
| `store.go` | In-memory chat/message cache with encrypted JSON persistence |
| `accounts.go` | Account registry, per-account folders, legacy migration, logout |
| `search.go` | Contact/group queries, filtered global message search, edit/delete helpers |
| `status.go` | Status/story storage and chat export |
| `crypto.go` | AES-256-GCM encryption and key management |
| `log.go` | Secret-masked file logging + whatsmeow `fileLogger` |
| `media.go` | Media validation, thumbnails, safe download, file naming |
| `image.go` | Image metadata, EXIF orientation, preview protocols (Kitty/iTerm2/Sixel/ANSI) |
| `thumb.go` | Inline media rendering for the chat |
| `preview.go` | Full image preview, viewer launch |
| `emoji.go` | Emoji picker UI |
| `demo.go` | Sample chats/status for `--demo` |
| `ui.go` | Bubble Tea model, view, chat list, conversation pane |
| `ui_modals.go` | Contact manager, global search, accounts, forward, prefetch |
| `update.go` | Release check, changelog, checksum verification, self-update |

## Dependency map (current)

Everything is `package main`, so the "dependencies" are unexported identifiers
shared through package-level globals:

```
main.go ───▶ store.go, wa.go, accounts.go, ui.go, ui_modals.go, update.go, log.go, demo.go, search.go, status.go
wa.go ───▶ store.go (global `store`), media.go (mediaThumb/rawMedia), log.go, ui.go (notify/say/tuiOn)
store.go ───▶ crypto.go, log.go, media.go (mediaDir), wa.go (onlyDigits/normalizeJID/previewText/isSupportedJID/looksLikeID/fallbackName/prettyPhone/statusRank)
accounts.go ───▶ crypto.go (keyFileName), media.go (mediaDir), store.go (writeFileAtomic)
search.go ───▶ store.go, thumb.go (describeMedia/messageDisplayText)
status.go ───▶ store.go, thumb.go (describeMedia/messageDisplayText), media.go (sanitizeFilePart), store.go (writeFileAtomic)
media.go ───▶ store.go (Chat/Msg/mediaIndices), whatsmeow, wa.go (client global), preview.go? no
thumb.go ───▶ image.go (decodeOriented), thumbCache
image.go ───▶ thumb.go (thumbLines/cacheThumb)
preview.go ───▶ media.go (downloadMedia), store.go, image.go, wa.go (client global), ui
ui.go ───▶ everything: store, wa.go (sendMedia/downloadMedia/markChatRead/sendText/...), media, preview, updater, accounts, demo
ui_modals.go ───▶ ui.go, wa.go (markChatRead/sendForward), media.go (downloadMedia), accounts.go
update.go ───▶ main.go (version, tuiOn, notify), log.go
crypto.go ───▶ (standalone)
log.go ───▶ (standalone)
```

### Cycles / cross-package couplings to break

1. `media.go` reads the global `client` from `wa.go` (download) — cross-file global.
2. `store.go` reads helpers from `wa.go` (`onlyDigits`, `normalizeJID`, `isSupportedJID`, `looksLikeID`, `fallbackName`, `prettyPhone`) and from `media.go` (`mediaDir`).
3. `status.go` reads `store` global for export.
4. `preview.go` reads `client` and `store` globals — UI-adjacent logic in the media layer.
5. `update.go` notifies the UI through `uiInbox` global and reads `version` from `main.go` — updater is entangled with the entry point and the TUI.
6. `search.go` methods live on `*Store` — query logic is mixed into the persistence layer.
7. `accounts.go` and `main.go` share `currentAccountID`/`dataPath`/`mediaDir` globals — config scattered across files.

## Runtime and data files (never committed)

`accounts.json`, `accounts/<id>/{wa.db,cache.json,media.json,cache.key,media/,exports/}`, `wa.log`, `wa.bak`, `/wa` binary.
`.gitignore` already covers most; `wa.bak` and `.wa-update-*` temp files are not yet explicitly listed.

## Risks

- **Self-update** touches the running binary: must keep `wa.bak` backup + restore, checksum validation, and `--version` check intact.
- **Encrypted cache** must never be overwritten when the key is missing/wrong (load-error path is covered by tests; must keep passing).
- **Account migration** (legacy single-account install) must move files without deleting them.
- **Updater notification flow** (startup notice, TUI refresh, `--update`, `--update --yes`) is the critical feature of the repo — it must not be lost in the split.
- **Tests are white-box** (`package main`, unexported idents); the split needs tests moved/adapted per package.
- **Platform gate**: app is Linux-only by design (`main.go` exits elsewhere, CI builds `linux/amd64` + `linux/arm64`). Windows/macOS support is intentionally out of scope.

## Planned target (see README "Project layout")

```
cmd/wa/main.go          — entry point: flags, lifecycle, composition root
internal/config/        — app constants (name, version)
internal/util/          — tiny pure helpers (bounds, truncate, digits, atomic file write)
internal/security/      — AES-256-GCM cache crypto + masked logging
internal/media/         — validation, thumbnails, downloads, preview rendering
internal/storage/       — encrypted cache, accounts registry, statuses, export
internal/search/        — contact/group queries, filtered message search
internal/updater/       — release check, checksum verification, self-update
internal/whatsapp/      — client, connection, events, messaging, media download
internal/ui/            — Bubble Tea model/view, modals, preview glue, demo data
```

## Refactoring progress (v0.7.0)

Done:

- `internal/security` — cache encryption, key management, masked logging.
- `internal/util` — shared pure helpers and atomic file writes.
- `internal/config` — application name and version.
- `internal/updater` — release check, checksum verification, self-update.
  The startup notice and TUI refresh are passed in through `updater.Hooks`.
  The update notice state stays in the app layer so the TUI reads it without
  the updater importing the UI package.
- `cmd/wa/main.go` — entry point. The root files are `package app`.
- `internal/storage` — Phase 2:
  - `store.go`: `Msg`, `Chat`, `Store`, encrypted cache load/save, JID helpers.
  - `status.go`: `Status` type and status store methods.
  - `search.go`: contacts, groups, filtered search, edit/delete helpers.
  - `media_text.go`: media placeholder classification used by search/display.
  - `accounts.go`: account registry, per-account folders, legacy migration,
    validation, logout cleanup.
  - `dataPath`/`currentMediaDir`/`currentExportsDir` and the active account ID
    stay in the app layer (`accounts_state.go`) because they describe the
    running process, not the storage format.

Still in root `package app` (next steps):

- storage-adjacent: `status.go` export helpers (`ExportChat`).
- media: `media.go`, `image.go`, `thumb.go`, `preview.go`.
- whatsapp: `wa.go` (connection, events, sending, media download).
- ui: `ui.go`, `ui_modals.go`, `emoji.go`, `demo.go`.
- Split white-box tests along with each package.

Runtime files are not committed. `.gitignore` covers `/wa`, `wa.bak`,
`.wa-update-*`, `accounts/`, `accounts.json`, session files, caches, logs,
`media/`, and `exports/`.
