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
- **Search and help** — search chat names and message text with `/`, open the keybinding reference with `?`.
- **Local cache** — chats and the last 100 messages per chat load from `cache.json` on startup; raw media metadata is kept in `media.json` so received media can still be downloaded after a restart.
- **Name resolution** — contacts, group subjects, and LID-to-phone-number aliases, so chats show real names instead of raw IDs.
- **Safe writes and clean exit** — atomic cache writes, graceful disconnect on `ctrl+c`/`SIGTERM`, and a `--version` flag.
- **Updates** — `./wa --update` pulls the latest commit from GitHub and rebuilds the binary. On startup, `./wa` checks for a newer commit and shows a red notice at the top of the screen when an update is available.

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

`--update` runs `git pull --ff-only` in the repository, rebuilds the binary with `go build`, and replaces the running `./wa`. Run it from your cloned repository. It needs `git` and Go.

When you run `./wa` (or `./wa --demo`), the app checks the latest commit on GitHub in the background. If a newer version exists, a red notice appears on its own line at the top of the screen, such as `⬆ Update tersedia (abc1234). Jalankan ./wa --update`, so it does not mix with the chat view. The check needs internet access and is silent when offline.

## Keybindings

### Chat list

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `enter` | Open chat and focus the message input |
| `tab` | Focus the message input of the open chat |
| `/` | Search chat names and message text |
| `esc` | Clear the search filter |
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
| `pgup` / `pgdn` | Scroll message history |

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
| `wa.db` | WhatsApp session (SQLite). Delete it to log out. |
| `cache.json` | Cached chats and the last 100 messages per chat. |
| `media.json` | Raw media metadata for download, kept out of `cache.json`. |
| `media/` | Downloaded media files. |
| `wa.log` | Connection events and errors. |

## How it works

- `wa.go` connects to WhatsApp through whatsmeow, handles events and history sync, and sends messages, reactions, media, and read receipts.
- `store.go` keeps chats and messages in memory and flushes them to `cache.json` and `media.json`.
- `ui.go` renders the Bubble Tea interface. `wa.go` sends refresh events to it when new data arrives.
- `media.go` stores raw media protobufs, downloads media, and builds media file names.
- `preview.go` renders inline image previews for supported terminals.
- `log.go` writes application and whatsmeow logs to `wa.log`.

## Limitations

- Inline media in chat uses Unicode half blocks and needs a terminal with 24-bit color support. Messages without an embedded thumbnail (for example old cached media) show a labelled card instead.
- The full-screen image preview from the media picker depends on the terminal (Kitty or iTerm2 image protocol). Other terminals show the saved file path after download.
- No presence or typing indicators beyond the connection status, no message editing or deleting, no status updates, and no calls.
- Local data (`cache.json`, `media/`) is stored as plain files in the working directory.
- The update check compares the git commit embedded at build time with the latest commit on GitHub. A binary built outside a git checkout cannot detect updates.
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
| `media.go` | Media metadata, thumbnails, download, and file naming |
| `thumb.go` | Inline media rendering for the chat |
| `emoji.go` | Emoji picker |
| `preview.go` | Terminal image preview |
| `log.go` | File logging |
| `update.go` | Update check and `--update` rebuild |
| `demo.go` | Sample data for `--demo` |
| `ui.go` | Bubble Tea TUI |
| `*_test.go` | Unit tests for helpers and UI flows |
| `docs/screenshots/` | Screenshots used in this README |
