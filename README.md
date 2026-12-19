# whatsapp-terminal

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

WhatsApp Web in your Linux terminal. Link a device with a QR code or a phone pairing code, browse chats, read and send messages, reply, react, and download media — all without leaving the shell.

Built in Go with [whatsmeow](https://github.com/tulir/whatsmeow) and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

![whatsapp-terminal main view](docs/screenshots/main-interface.png)

| Conversation view | Image preview |
| --- | --- |
| ![Conversation view](docs/screenshots/conversation-view.png) | ![Image preview](docs/screenshots/image-preview.png) |
| **Contact manager** | **Global message search** |
| ![Contact manager](docs/screenshots/contact-manager.png) | ![Global message search](docs/screenshots/search-interface.png) |
| **Story viewer** | **Account selector** |
| ![Story viewer](docs/screenshots/story-viewer.png) | ![Account selector](docs/screenshots/account-selector.png) |

More screenshots: [image received](docs/screenshots/image-received.png), [message bubbles](docs/screenshots/message-bubbles.png), [help overlay](docs/screenshots/help-modal.png).

> Screenshots are captured from the real `./wa --demo` terminal output (tmux capture rendered in xterm.js). The demo runs sample chats, contacts, groups, stories, and a real local JPEG image without connecting to WhatsApp.

## Features

- **Device linking** — log in with a QR code or a phone pairing code. The session is saved in a local SQLite database, so you only link once.
- **Multi-account** — keep several WhatsApp accounts side by side. Each account has its own folder with session, encrypted cache, media, and exports. Press `a` in the chat list to switch, add, reconnect, or log out an account, or use the account flags below. An old single-account install is migrated to `accounts/default` automatically.
- **Two-pane interface** — chat list with names, last-message previews, timestamps, unread badges, and a total unread counter; message pane on the right.
- **History sync** — messages are pulled from your phone on first login.
- **Messaging** — send and receive text in direct chats and groups.
- **Rich message actions** — reply, react, forward (`ctrl+t`), edit your own text messages (`ctrl+x`), delete for everyone (`ctrl+k`), and copy a message to the terminal clipboard with OSC 52 (`y` in a picker). Edited messages show an edited marker.
- **Replies and reactions** — quote a message or react with an emoji from the emoji picker. Incoming and outgoing reactions are shown under the message.
- **Emoji picker** — press `ctrl+e` in the message input to pick an emoji and insert it into the message.
- **Contacts and groups** — press `c` to open the contact manager. It lists contacts and groups (press `tab` to switch), searches by name or ID, shows the visible senders for a group, and opens the selected chat.
- **Media in chat** — images, videos, stickers, and document thumbnails are drawn inline in the conversation using the thumbnail embedded in the message. Audio and documents show a labelled card with the file name.
- **Media download and send** — download photos, videos, audio, documents, and stickers to `media/`; send media from a local file path.
- **Advanced search** — press `ctrl+f` to search message text across all chats. Filter by message type (all, text, image, video, audio, document, sticker) with `tab`, and by time (all, today, 7 days, 30 days) with `ctrl+d`. Results show the chat, sender, date, and time; press `enter` to open that chat.
- **Terminal image preview** — open the full preview of an image from the media picker with `p`, or from a story with `o`. The app picks the best available protocol: Kitty graphics, iTerm2-compatible inline images (WezTerm), Sixel, or ANSI half blocks as fallback. JPEG EXIF orientation is applied before rendering. A preview shows the format, original dimensions, file size, and path; press `e` to open the saved file with `xdg-open`.
- **Delivery status** — outgoing messages show `✓` (sent), `✓✓` (delivered), or green `✓✓` (read). Opening a chat sends read receipts.
- **Connection status** — online/offline indicator in the footer, a loading spinner while chats sync after login, and logs written to `wa.log`.
- **Status / story viewer** — press `s` to open statuses received from your contacts. Stories show an inline color image card (or a styled placeholder for text/video), caption, sender, time, expiry, and progress across contacts. Press `enter` to download status media or `o` for a full terminal preview.
- **Polished interface** — rounded panels, colored avatars, message bubbles, unread badges, a top bar with online status, story count and unread total, and a clean status footer.
- **Search and help** — search chat names and message text with `/`, open the keybinding reference with `?`.
- **Chat export** — press `e` in the chat list to export the selected chat to that account's `exports/` folder as TXT and JSON (timestamp, sender, text, type, media info, replies, all reactions). Only that chat is exported.
- **Encrypted local cache** — chats, statuses (up to 100, oldest dropped), and the last 100 messages per chat are stored in `cache.json`, and raw media metadata in `media.json`, encrypted with AES-256-GCM. The 256-bit key is kept in a separate owner-only file `cache.key`. Old plain-text caches are migrated automatically.
- **Safe session files** — `wa.db` and cache files are created with owner-only permissions (`0600`). Use `./wa --logout` to remove the session and local cache safely.
- **Media safety** — uploads are checked for size (default 64 MB, set with `WA_MAX_MEDIA_MB`), real MIME type, symlinks, and executable types. Downloads never overwrite an existing file and stay inside `media/`.
- **Name resolution** — contacts, group subjects, and LID-to-phone-number aliases, so chats show real names instead of raw IDs.
- **Reliable connection** — automatic reconnect with capped exponential backoff and jitter, a single reconnect loop, coalesced UI refresh events, and a stoppable background saver.
- **Safe writes and clean exit** — atomic cache writes, graceful disconnect on `ctrl+c`/`SIGTERM`, and a `--version` flag.
- **Updates** — `./wa --update` shows the release changelog and asks for confirmation, downloads the latest Linux release binary for your CPU (amd64 or arm64) from an official GitHub host, verifies its SHA-256 checksum against `checksums.txt`, checks the new binary's `--version`, and replaces the binary atomically. The previous binary is kept as `wa.bak` so you can roll back. On startup, `./wa` checks the latest release and shows a red notice at the top of the screen when a newer version is available.

## Requirements

- Linux on x86_64 (`amd64`) or `arm64`
- Go 1.27 or newer (to build from source)
- A UTF-8 Linux terminal with 24-bit color (Kitty, ghostty, WezTerm, foot, mlterm, or contour for native image protocols; other terminals use ANSI half blocks)
- `xdg-open` from `xdg-utils` to open saved media in the desktop viewer
- A WhatsApp account on your phone (needed for linking; not needed for `--demo`)

## Build

```sh
git clone https://github.com/seraphimhub/whatsapp-terminal.git
cd whatsapp-terminal
go build -o wa ./cmd/wa
```

## Usage

### Link with a QR code

```sh
./wa
```

On your phone, open **WhatsApp → Linked devices → Link a device**, then scan the QR code in the terminal.

### Link with a pairing code

```sh
./wa --phone 628123456789
```

Use your number with country code, digits only. Enter the printed code under **WhatsApp → Linked devices → Link with phone number**.

After linking, the TUI opens and the session is stored locally. Later runs go straight to the chat list.

### Try it without WhatsApp

```sh
./wa --demo
```

`--demo` opens the TUI with sample chats, groups, contacts, stories, long multiline messages, replies, reactions, media cards, and a real local JPEG image. It does not connect to WhatsApp and does not read or write local cache files. The demo covers every screen shown in the screenshots above.

### Multi-account

```sh
./wa --accounts                 # list accounts
./wa --add-account Kerja        # create an account, then log in
./wa --account acc-xxxxxxxx     # run with a specific account
./wa --remove-account acc-xxxx  # remove a non-active account
./wa --logout --account acc-xxx # remove that account's session and cache
```

You can also press `a` in the chat list to open the account selector. From there press `enter` to switch account, `n` to add a new account, `r` to reconnect the selected account, or `l` to log out the selected account (then confirm). Each account stores its own `wa.db`, cache, media, and exports under `accounts/<id>/`. The active account is recorded in `accounts.json`. An existing single-account install (files in the working directory) is moved automatically to `accounts/default` on first start with the new version.

### Show the version

```sh
./wa --version
```

### Update to the latest version

```sh
./wa --update
```

`--update` downloads the release binary for Linux (`wa-linux-amd64` or `wa-linux-arm64`) from GitHub Releases, shows the release changelog, and asks for confirmation before downloading. Use `./wa --update --yes` to skip the question. It accepts asset URLs only from official GitHub release hosts, checks the binary's SHA-256 against the release's `checksums.txt`, and runs the new binary with `--version` to confirm it matches the release tag before replacing the running `./wa`. It does not use `git pull` and does not need Git or Go. The old binary is kept as `wa.bak`.

When you run `./wa` (or `./wa --demo`), the app checks the latest release tag on GitHub in the background through the public `releases/latest` redirect, with the GitHub API as fallback. This avoids the 60 requests/hour limit of the unauthenticated API. If a newer version exists, a red notice appears on its own line at the top of the screen, such as `⬆ Update tersedia (v0.6.1). Jalankan ./wa --update`, so it does not mix with the chat view. The check needs internet access and logs failures to `wa.log` without showing a notice.

## Keybindings

### Chat list

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Open chat and focus the message input |
| `tab` | Focus the message input of the open chat |
| `/` | Search chat names and message text |
| `ctrl+f` | Search messages across all chats (type and time filters) |
| `c` | Open the contact and group manager |
| `a` | Open the account selector |
| `esc` | Clear the search filter |
| `s` | Open the status / story viewer |
| `e` | Export the selected chat to TXT and JSON |
| `?` | Show the help overlay |
| `q` | Quit |

### Message input

| Key | Action |
| --- | --- |
| `enter` | Send message |
| `ctrl+r` | Pick a message to reply to |
| `ctrl+g` | Pick a message to react to, then pick an emoji |
| `ctrl+e` | Pick an emoji and insert it into the message |
| `ctrl+u` | Send media from a file path |
| `ctrl+d` | Pick and download media |
| `ctrl+x` | Pick and edit one of your own text messages |
| `ctrl+k` | Pick and delete a message for everyone |
| `ctrl+t` | Pick and forward a message to another chat |
| `esc` | Clear reply/edit; press again to return to the chat list |
| `pgup` / `pgdn`, `ctrl+↑` / `ctrl+↓`, mouse wheel | Scroll message history |

When editing a message, `enter` saves the edit and `esc` cancels it.

### Contact manager

| Key | Action |
| --- | --- |
| `↑` / `↓` | Move selection |
| `tab` | Switch between contacts and groups |
| typing | Filter contacts, groups, or visible senders by name or ID |
| `enter` | Open the chat for the selected contact or group |
| `esc` | Close the manager |

### Global message search

| Key | Action |
| --- | --- |
| typing | Search message text across all chats |
| `tab` | Cycle message type filter (all, text, image, video, audio, document, sticker) |
| `ctrl+d` | Cycle time filter (all, today, 7 days, 30 days) |
| `↑` / `↓`, `pgup` / `pgdn` | Move through results and pages |
| `enter` | Open the chat for the selected result |
| `esc` | Close search |

### Account selector

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Switch to the selected account |
| `n` | Add a new account and log in |
| `r` | Reconnect the selected account |
| `l` | Log out the selected account (press again to confirm) |
| `esc` | Close the selector |

### Status / story viewer

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` (or `n` / `p`) | Previous / next status |
| `enter` | Download the status media to `media/` |
| `o` | Full preview (Kitty / WezTerm / Sixel / ANSI fallback; `e` opens the saved file with `xdg-open`) |
| `esc` | Close the viewer |

### Pickers and prompts

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Confirm the selection |
| `p` | Preview the selected image (media picker only) |
| `y` | Copy the selected message to the terminal clipboard (message picker only) |
| `esc` | Cancel |

### Global

| Key | Action |
| --- | --- |
| `ctrl+c` | Quit |

## Local data

The app keeps a small registry in the working directory and one private folder per account:

| Path | Contents |
| --- | --- |
| `accounts.json` | Account registry: account IDs, names, and the active account. |
| `accounts/<id>/wa.db` | WhatsApp session for that account (SQLite, owner-only). |
| `accounts/<id>/cache.json` | Encrypted cached chats, statuses (up to 100, oldest dropped), and the last 100 messages per chat. |
| `accounts/<id>/media.json` | Encrypted raw media metadata for download, kept out of `cache.json`. |
| `accounts/<id>/cache.key` | 256-bit encryption key for that account's `cache.json` and `media.json` (owner-only). |
| `accounts/<id>/media/` | Downloaded media files for that account (owner-only directory). |
| `accounts/<id>/exports/` | Chat exports from the `e` key. |
| `wa.log` | Connection events and errors (phone numbers and secrets are masked). |

An older single-account install stored these files directly in the working directory. On first start it is migrated to `accounts/default` (existing files are moved, not deleted). Run `./wa --logout` (or `./wa --logout --account <id>`) to delete that account's `wa.db*`, `cache.json`, `media.json`, `media.json.bak`, and `cache.key` safely. Downloaded files in `media/` and `exports/` are not deleted.

## How it works

- `cmd/wa/main.go` calls `app.Run()`; the root `package app` wires the services together (`app.go`, `ui_env.go`, `accounts_state.go`).
- `internal/storage` manages the account registry, per-account folders, legacy migration, encrypted `cache.json`/`media.json`, contacts, groups, filtered message search, statuses, and edit/delete helpers.
- `internal/whatsapp` connects to WhatsApp through whatsmeow, handles events and history sync, reconnects, and sends messages, reactions, edits, revocations, forwards, media, and read receipts.
- `internal/media` validates uploads, stores raw media protobufs, downloads media safely, reads image metadata and EXIF orientation, and renders thumbnails/previews with Kitty, iTerm2-compatible (WezTerm), Sixel, or ANSI half blocks.
- `internal/export` writes selected chats to TXT and JSON.
- `internal/updater` checks the latest GitHub release, verifies checksums, and performs self-update.
- `internal/security` handles AES-256-GCM encryption, key management, and masked logging.
- `internal/ui` renders the Bubble Tea interface and modals (contacts, global search, accounts, forward, pickers, story viewer, preview). It talks to the rest of the app through the `ui.Env` interface.
- `internal/config` holds the version constant and `internal/util` holds small stateless helpers.

## Security

- Cache files are encrypted with AES-256-GCM. The key is generated locally and kept in `cache.key` next to the cache, not in the source code and not inside the encrypted files.
- If `cache.key` is missing or wrong, the app refuses to overwrite the encrypted cache and reports the problem, so the old data is not lost.
- WhatsApp session data in `wa.db` is **not** encrypted by the app — it relies on file permissions (`0600`). Protect your user account and disk.
- Logs in `wa.log` mask long phone numbers, pairing codes, and key/token values. Private message text is never written to the log.
- See [SECURITY.md](SECURITY.md) for how to report a vulnerability.

## Limitations

- **Statuses are received, not fetched.** WhatsApp only delivers a contact's status while you are connected and when their privacy settings allow it. The client cannot load older statuses, view statuses hidden by privacy settings, or post new statuses. Statuses expire after 24 hours, and the cache keeps at most 100 statuses, dropping the oldest ones.
- Inline media and story cards use Unicode half blocks and need a terminal with 24-bit color support. Messages without an embedded thumbnail show a labelled card instead.
- Full image preview picks the protocol from environment variables (`TERM`, `TERM_PROGRAM`): Kitty/ghostty, WezTerm, or Sixel/foot/mlterm/contour. Other Linux terminals use ANSI half blocks. Kitty, WezTerm, and Sixel output is unit-tested for structure, but was not exercised in a real terminal in this environment; ANSI half blocks are the fallback used by `--demo` screenshots.
- WhatsApp session data in `wa.db` is **not** encrypted by the app — it relies on file permissions (`0600`). The SQLite driver uses pure Go, which does not support SQLCipher here.
- No presence or typing indicators beyond the connection status, and no calls.
- The update check only sees published GitHub Releases. Pushing a tag like `v0.6.1` triggers the CI release job; users on older versions get the notice the next time they start `./wa`. Local changes in a git clone are not overwritten by `--update`.
- `--update` needs a published release with a Linux asset for your CPU (`wa-linux-amd64` or `wa-linux-arm64`) and `checksums.txt`.
- This app is made for Linux terminals only. Windows and macOS are not supported; the binary exits on other operating systems.
- This is an unofficial client. It is not affiliated with WhatsApp or Meta, and WhatsApp does not officially support third-party clients — use it at your own risk.

## License

MIT License. See [LICENSE](LICENSE).

## Development

```sh
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
go build -o wa ./cmd/wa
```

### Project layout

The v0.7.0 refactoring separates the application into focused packages. The
root directory keeps only the application orchestration layer.

| Path | Purpose |
| --- | --- |
| `cmd/wa/main.go` | Entrypoint |
| `app.go` | Flags, account lifecycle, TUI startup (`app.Run`) |
| `ui_env.go` | Adapter that implements `ui.Env` for the TUI |
| `accounts_state.go` | Active account state and per-account paths for the process |
| `internal/config/` | Version constant |
| `internal/security/` | AES-256-GCM cache encryption, key management, masked logging |
| `internal/util/` | Small stateless helpers (bounds, truncate, digits, atomic file write) |
| `internal/storage/` | Encrypted store, search/edit helpers, statuses, account registry, migration |
| `internal/media/` | Media validation, downloads, thumbnails, image previews |
| `internal/whatsapp/` | WhatsApp client, connection lifecycle, events, messaging |
| `internal/export/` | Chat export to TXT and JSON |
| `internal/ui/` | Bubble Tea model, views, modals, emoji picker, demo data, preview glue |
| `internal/updater/` | Release check, confirmation/changelog, checksum and version verification |
| `*_test.go` | Package tests using the same package for white-box coverage |
| `docs/screenshots/` | Screenshots used in this README |
