# whatsapp-terminal

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

WhatsApp Web in your terminal. Link a device with a QR code or a phone pairing code, browse chats, read and send messages, reply, react, and download media — all without leaving the shell.

Built in Go with [whatsmeow](https://github.com/tulir/whatsmeow) and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

![whatsapp-terminal main view](docs/screenshots/main.png)

| Help overlay | Chat search |
| --- | --- |
| ![Help overlay](docs/screenshots/help.png) | ![Chat search](docs/screenshots/search.png) |

> Screenshots come from `./wa --demo`, which runs the interface with sample conversations.

## Features

- **Device linking** — log in with a QR code or a phone pairing code. The session is saved in a local SQLite database, so you only link once.
- **Two-pane interface** — chat list with names, last-message previews, timestamps, unread badges, and a total unread counter; message pane on the right.
- **History sync** — messages are pulled from your phone on first login.
- **Messaging** — send and receive text in direct chats and groups.
- **Replies and reactions** — quote a message or react with an emoji from the emoji picker. Incoming and outgoing reactions are shown under the message.
- **Emoji picker** — press `ctrl+e` in the message input to pick an emoji and insert it into the message.
- **Media in chat** — images, videos, stickers, and document thumbnails are drawn inline in the conversation using the thumbnail embedded in the message. Audio and documents show a labelled card with the file name.
- **Media download and send** — download photos, videos, audio, documents, and stickers to `media/`; send media from a local file path.
- **Terminal image preview** — preview downloaded images inline on Kitty and iTerm2-compatible terminals.
- **Delivery status** — outgoing messages show `✓` (sent), `✓✓` (delivered), or green `✓✓` (read). Opening a chat sends read receipts.
- **Connection status** — online/offline indicator in the footer, a loading spinner while chats sync after login, and logs written to `wa.log`.
- **Status / story viewer** — press `s` to open statuses received from your contacts. Stories show an inline color image card (or a styled placeholder for text/video), caption, sender, time, expiry, and progress across contacts. Press `enter` to download status media or `o` for a full terminal preview.
- **Polished interface** — rounded panels, colored avatars, message bubbles, unread badges, a top bar with online status, story count and unread total, and a clean status footer.
- **Search and help** — search chat names and message text with `/`, open the keybinding reference with `?`.
- **Chat export** — press `e` in the chat list to export the selected chat to `exports/` as TXT and JSON (timestamp, sender, text, type, media info, replies, reactions). Only that chat is exported.
- **Encrypted local cache** — chats, statuses, and the last 100 messages per chat are stored in `cache.json`, and raw media metadata in `media.json`, encrypted with AES-256-GCM. The 256-bit key is kept in a separate owner-only file `cache.key`. Old plain-text caches are migrated automatically.
- **Safe session files** — `wa.db` and cache files are created with owner-only permissions (`0600`). Use `./wa --logout` to remove the session and local cache safely.
- **Media safety** — uploads are checked for size (default 64 MB, set with `WA_MAX_MEDIA_MB`), real MIME type, symlinks, and executable types. Downloads never overwrite an existing file and stay inside `media/`.
- **Name resolution** — contacts, group subjects, and LID-to-phone-number aliases, so chats show real names instead of raw IDs.
- **Reliable connection** — automatic reconnect with capped exponential backoff and jitter, a single reconnect loop, coalesced UI refresh events, and a stoppable background saver.
- **Safe writes and clean exit** — atomic cache writes, graceful disconnect on `ctrl+c`/`SIGTERM`, and a `--version` flag.
- **Updates** — `./wa --update` downloads the latest GitHub Release binary for your OS and CPU, verifies its SHA-256 checksum against `checksums.txt`, and replaces the binary atomically. The previous binary is kept as `wa.bak` so you can roll back. On startup, `./wa` checks the latest release and shows a red notice at the top of the screen when a newer version is available.

## Requirements

- Go 1.27 or newer
- A UTF-8 terminal (Kitty, ghostty, WezTerm, iTerm2, or mintty for inline image preview)
- A WhatsApp account on your phone (needed for linking; not needed for `--demo`)

## Build

```sh
git clone https://github.com/seraphimhub/whatsapp-terminal.git
cd whatsapp-terminal
go build -o wa .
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

`--demo` opens the TUI with sample chats and messages. It does not connect to WhatsApp and does not read or write local cache files.

### Show the version

```sh
./wa --version
```

### Update to the latest version

```sh
./wa --update
```

`--update` downloads the release binary for your OS and architecture from GitHub Releases, checks its SHA-256 against the release's `checksums.txt`, and replaces the running `./wa`. It does not use `git pull` and does not need Git or Go. The old binary is kept as `wa.bak`.

When you run `./wa` (or `./wa --demo`), the app checks the latest release tag on GitHub in the background. If a newer version exists, a red notice appears on its own line at the top of the screen, such as `⬆ Update tersedia (v0.5.1). Jalankan ./wa --update`, so it does not mix with the chat view. The check needs internet access and is silent when offline.

## Keybindings

### Chat list

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Open chat and focus the message input |
| `tab` | Focus the message input of the open chat |
| `/` | Search chat names and message text |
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
| `esc` | Clear reply; press again to return to the chat list |
| `pgup` / `pgdn`, `ctrl+↑` / `ctrl+↓`, mouse wheel | Scroll message history |

### Status / story viewer

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` (or `n` / `p`) | Previous / next status |
| `enter` | Download the status media to `media/` |
| `o` | Full terminal preview (Kitty / iTerm2 compatible) |
| `esc` | Close the viewer |

### Pickers and prompts

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Confirm the selection |
| `p` | Preview the selected image (media picker only) |
| `esc` | Cancel |

### Global

| Key | Action |
| --- | --- |
| `ctrl+c` | Quit |

## Local data

These files are created in the working directory and are git-ignored:

| File | Contents |
| --- | --- |
| `wa.db` | WhatsApp session (SQLite, owner-only). |
| `cache.json` | Encrypted cached chats, statuses, and the last 100 messages per chat. |
| `media.json` | Encrypted raw media metadata for download, kept out of `cache.json`. |
| `cache.key` | 256-bit encryption key for `cache.json` and `media.json` (owner-only). |
| `media/` | Downloaded media files (owner-only directory). |
| `exports/` | Chat exports from the `e` key. |
| `wa.log` | Connection events and errors (phone numbers and secrets are masked). |

Run `./wa --logout` to delete `wa.db*`, `cache.json`, `media.json`, and `cache.key` safely. Downloaded files in `media/` and `exports/` are not deleted.

## How it works

- `wa.go` connects to WhatsApp through whatsmeow, handles events and history sync, and sends messages, reactions, media, and read receipts.
- `store.go` keeps chats and messages in memory and flushes them to `cache.json` and `media.json`.
- `ui.go` renders the Bubble Tea interface. `wa.go` sends refresh events to it when new data arrives.
- `media.go` stores raw media protobufs, downloads media, and builds media file names.
- `preview.go` renders inline image previews for supported terminals.
- `log.go` writes application and whatsmeow logs to `wa.log`.

## Security

- Cache files are encrypted with AES-256-GCM. The key is generated locally and kept in `cache.key` next to the cache, not in the source code and not inside the encrypted files.
- If `cache.key` is missing or wrong, the app refuses to overwrite the encrypted cache and reports the problem, so the old data is not lost.
- WhatsApp session data in `wa.db` is **not** encrypted by the app — it relies on file permissions (`0600`). Protect your user account and disk.
- Logs in `wa.log` mask long phone numbers, pairing codes, and key/token values. Private message text is never written to the log.
- See [SECURITY.md](SECURITY.md) for how to report a vulnerability.

## Limitations

- **Statuses are received, not fetched.** WhatsApp only delivers a contact's status while you are connected and when their privacy settings allow it. The client cannot load older statuses, view statuses hidden by privacy settings, or post new statuses. Statuses expire after 24 hours.
- Inline media and story cards use Unicode half blocks and need a terminal with 24-bit color support. Messages without an embedded thumbnail show a labelled card instead.
- The full-screen image preview depends on the terminal (Kitty or iTerm2 image protocol). Other terminals show the saved file path after download.
- No presence or typing indicators beyond the connection status, no message editing or deleting, and no calls.
- The update check only sees published GitHub Releases. Pushing a tag like `v0.5.1` triggers the CI release job; users on older versions get the notice the next time they start `./wa`. Local changes in a git clone are not overwritten by `--update`.
- `--update` needs a published release with an asset for your OS and CPU (`wa-<os>-<arch>` with `.exe` on Windows) and `checksums.txt`.
- This is an unofficial client. It is not affiliated with WhatsApp or Meta, and WhatsApp does not officially support third-party clients — use it at your own risk.

## License

MIT License. See [LICENSE](LICENSE).

## Development

```sh
go test ./...
go vet ./...
go build -o wa .
```

### Project layout

| File | Purpose |
| --- | --- |
| `main.go` | Entrypoint: flags, lifecycle, TUI startup |
| `wa.go` | WhatsApp client, event handling, sending |
| `store.go` | Chat/message cache with JSON persistence |
| `media.go` | Media validation, thumbnails, safe download, and file naming |
| `status.go` | Status/story storage and chat export |
| `crypto.go` | AES-256-GCM cache encryption and key management |
| `thumb.go` | Inline media rendering for the chat |
| `emoji.go` | Emoji picker |
| `preview.go` | Terminal image preview |
| `log.go` | File logging with secret masking |
| `update.go` | Release check and checksum-verified `--update` |
| `demo.go` | Sample data for `--demo` |
| `ui.go` | Bubble Tea TUI |
| `*_test.go` | Unit tests for helpers and UI flows |
| `docs/screenshots/` | Screenshots used in this README |
