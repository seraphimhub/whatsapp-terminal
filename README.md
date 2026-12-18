# whatsapp-terminal

WhatsApp Web in your terminal: link a device with a QR code or a pairing code, browse chats, and send/receive text messages without leaving the shell. Built in Go on top of [whatsmeow](https://github.com/tulir/whatsmeow) with a [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI.

```
┌ WhatsApp ──────────────┬────────────────────────────────────────────┐
│ Budi            12:30  │ Budi                                        │
│ halo bro               │ [12:30] Budi: halo bro                      │
│ (3) Grup Kantor 11:02  │ [12:31] kamu: apa kabar?                    │
│ [gambar] rapat         │                                             │
│                        │ > ketik pesan...                            │
└────────────────────────┴────────────────────────────────────────────┘
```

## Features

- Login as a linked device via QR code or phone pairing code
- Session persisted locally in SQLite, so you only link once
- Two-pane TUI: chat list with names, last-message previews, timestamps and unread badges; message pane on the right
- Message history synchronized from your phone on first login
- Send and receive text messages in direct chats and groups
- Download received media (photos, videos, audio, documents, stickers) to a local `media/` folder, with inline preview on Kitty and iTerm2-compatible terminals
- Reply to (quote) messages and send emoji reactions
- Send media from a local file path (images, videos, audio, documents)
- Read receipts and delivery status (sent, delivered, read) on outgoing messages
- Online/offline indicator in the footer and logs written to `wa.log`
- Contact, group subject and LID-to-phone-number resolution, so chats show real names instead of raw IDs
- Local chat cache so the list is available immediately on the next start
- Chat search that matches chat names and message text
- Built-in help overlay, unread counter, atomic cache writes, and a `--version` flag

## Requirements

- Go 1.27 or newer
- A terminal with UTF-8 support
- A WhatsApp account on your phone (linking requires it)

## Build

```sh
git clone https://github.com/seraphimhub/whatsapp-terminal.git
cd whatsapp-terminal
go build -o wa .
```

## Usage

Link via QR code:

```sh
./wa
```

WhatsApp on your phone: **Linked devices → Link a device**, then scan the QR code printed in the terminal.

Or link with a pairing code (no QR scanning):

```sh
./wa --phone 628123456789
```

Show the version:

```sh
./wa --version
```

Enter the printed code under **Linked devices → Link with phone number** (the number must include the country code, digits only).

Once linked, the TUI opens and the session is stored locally. Later runs go straight to the chat list.

### Keybindings

| Context    | Key                | Action                          |
| ---------- | ------------------ | ------------------------------- |
| Global     | `ctrl+c`           | Quit                            |
| Chat list  | `↑` / `k`          | Move up                         |
| Chat list  | `↓` / `j`          | Move down                       |
| Chat list  | `enter`            | Open chat and start typing      |
| Chat list  | `tab`              | Focus the message input         |
| Chat list  | `/`                | Search chat name or message text |
| Chat list  | `esc`              | Clear the search filter         |
| Chat list  | `?`                | Show the help overlay           |
| Chat list  | `q`                | Quit                            |
| Message    | `enter`            | Send message                    |
| Message    | `ctrl+r`           | Pick a message to reply to      |
| Message    | `ctrl+g`           | Pick a message to react to      |
| Message    | `ctrl+u`           | Send media from a file path     |
| Message    | `ctrl+d`           | Pick and download media         |
| Media list | `p`                | Preview selected image          |
| Message    | `esc`              | Back to chat list               |
| Message    | `pgup` / `pgdn`    | Scroll message history          |

## Local data

Both files are created in the working directory and are git-ignored:

| File         | Contents                                            |
| ------------ | --------------------------------------------------- |
| `wa.db`      | WhatsApp session (SQLite). Delete it to log out.     |
| `cache.json` | Cached chats and the last 100 messages per chat.     |
| `media.json` | Raw media metadata for download, kept out of `cache.json`. |
| `media/`     | Downloaded media files.                              |
| `wa.log`     | Log file for connection events and errors.           |

## How it works

- `wa.go` connects to WhatsApp through whatsmeow, handles incoming messages and history-sync blobs, and sends outgoing text.
- `store.go` keeps an in-memory chat/message store that is periodically flushed to `cache.json`; raw media metadata is kept separately in `media.json`.
- `ui.go` renders the Bubble Tea interface; `wa.go` pushes refresh events into it whenever new data arrives.
- Media messages are listed as placeholders (`[gambar]`, `[audio]`, `[dokumen: ...]`).
- Inline image preview depends on the terminal (Kitty or iTerm2 image protocol); other terminals show the saved file path.
- Not supported yet: presence/typing indicators, message editing/deleting, status, or calls.

## Limitations

- Text messages only: no media download/upload, replies/quotes, reactions, presence, status or calls.
- This is an unofficial client. It is not affiliated with WhatsApp or Meta, and WhatsApp does not officially support third-party clients - use it at your own risk.

## Development

```sh
go test ./...
go vet ./...
```

## Project layout

```
main.go    entrypoint: flags, lifecycle, TUI startup
wa.go      WhatsApp client, event handling, sending
store.go   chat/message cache with JSON persistence
ui.go      Bubble Tea TUI
ui_test.go tests for text wrapping, rendering, name resolution
```
