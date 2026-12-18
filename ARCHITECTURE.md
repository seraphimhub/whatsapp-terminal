# Architecture — whatsapp-terminal

WhatsApp Terminal targets Linux terminals and keeps a linked WhatsApp device
session per account. The v0.7.0 refactoring separates the codebase into
packages with one responsibility each and a clear dependency direction.

## Package layout

```
cmd/wa/main.go          entry point; calls app.Run()
app.go                  flags, account lifecycle, wiring, TUI startup
accounts_state.go       active account ID and per-account path helpers
ui_env.go               implements ui.Env using the running services
internal/
  config/               app name and version constants
  util/                 stateless helpers and atomic file writes
  security/             AES-256-GCM cache crypto, key management, masked logging
  storage/              encrypted store, statuses, search/edit, account registry
  media/                media validation, downloads, thumbnails, image previews
  whatsapp/             whatsmeow client, connection, events, messaging
  export/               chat export to TXT and JSON
  updater/              release check, checksum verification, self-update
  ui/                   Bubble Tea model, views, modals, emoji picker, demo data
```

Search lives in `internal/storage/search.go` because `SearchMessages`,
`Contacts`, `Groups`, and the message mutation helpers are methods on
`storage.Store`; splitting them into another package would require exposing
store internals. There is no duplicate search code elsewhere.

## Dependencies

```
cmd/wa ──▶ app
app ──▶ config, security, updater, util, storage, media, whatsapp, export, ui
ui ──▶ config, media, storage, util
whatsapp ──▶ media, security, storage, util
media ──▶ storage, util
export ──▶ media, storage, util
updater ──▶ config, security
storage ──▶ security, util
security ──▶ (std + whatsmeow log interface)
config, util ──▶ none
```

The graph is acyclic. `internal/ui` does not import `app`, `whatsapp`, or
`export`. It calls them through `ui.Env`, which the app implements in
`ui_env.go`.

## State ownership

- `storage.Store` owns chats, messages, contacts, aliases, and statuses with
  its own mutex. It encrypts `cache.json`/`media.json` with a key from
  `internal/security` and never overwrites a cache it cannot decrypt.
- `internal/storage` owns `accounts.json` and account folders. The active
  account ID for the running process stays in `accounts_state.go`.
- `internal/whatsapp` owns the whatsmeow client, connection state, reconnect
  loop, and per-account event state. It is configured with the active store,
  phone number, and UI callbacks (`notify`, `say`).
- `internal/updater` owns release checks and self-update. The update notice
  value stays in the app layer and is passed to the updater via
  `updater.Hooks`. The UI reads it through `ui.Env.CurrentUpdateNotice()`, so
  the TUI refreshes the banner when the background check finishes.
- `internal/ui` owns the model, views, modals, and pending account actions. The
  app reads the pending action after the TUI exits.

## Data and compatibility

Runtime files stay in the working directory or the active account folder:

- `accounts.json`
- `accounts/<id>/wa.db*` (WhatsApp session, `0600`)
- `accounts/<id>/cache.json`, `media.json` (AES-256-GCM, `0600`)
- `accounts/<id>/cache.key` (32-byte key, `0600`)
- `accounts/<id>/media/`, `accounts/<id>/exports/` (`0700`)
- `wa.log` (secrets masked)
- `/wa`, `wa.bak`, `.wa-update-*` build output

The JSON schema for `cache.json`, `media.json`, and `accounts.json` is
unchanged from v0.6.1. Legacy single-account files are moved into
`accounts/default`; conflicting destinations keep both copies. `cache.key`
missing or wrong marks the store read-only so existing data is not overwritten.

## Update flow

1. `app.Run()` starts `updater.CheckAtStart` in the background with hooks for
   TUI state, notice storage, TUI refresh, and non-TUI printing.
2. The updater reads the public `releases/latest` redirect first, and falls
   back to the GitHub Releases API. A 403 rate limit from the API does not
   block the redirect path.
3. A newer tag stores the notice, logs it, prints it when the TUI is not
   running, and sends a refresh event when it is running.
4. `./wa --update` and `./wa --update --yes` download the Linux asset,
   validate the official URL, verify SHA-256 against `checksums.txt`, run the
   new binary with `--version`, then replace the binary and keep `wa.bak`.

## Tests

Tests live next to their packages. Network-dependent updater behavior uses
`httptest`. Storage tests cover encryption, legacy migration, missing/wrong
keys, permissions, account switching, logout, and data preservation. UI tests
use a deterministic `testEnv` implementing `ui.Env`.

## Platform

Linux only by design (`app.Run` exits on other operating systems). CI builds
`linux/amd64` and `linux/arm64` from `./cmd/wa`.
