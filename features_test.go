package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"wa/internal/security"

	"wa/internal/storage"

	"wa/internal/whatsapp"
)

func TestSaveSplitsMediaAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	store = storage.NewStore(path)
	jid := "628111222333@s.whatsapp.net"
	store.SetContact(jid, "Budi")
	store.AddMessage(jid, storage.Msg{ID: "m1", FromMe: true, TS: 2000, Text: "[gambar]", Raw: "RAWDATA", Status: "sent"})
	store.Save()

	cache, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cache missing: %v", err)
	}
	if strings.Contains(string(cache), "RAWDATA") || strings.Contains(string(cache), "[gambar]") {
		t.Fatal("cache must be encrypted and must not contain plaintext media or text")
	}
	if !security.IsEncrypted(cache) {
		t.Fatal("cache should use the encrypted format")
	}
	media, err := os.ReadFile(filepath.Join(dir, "media.json"))
	if err != nil || strings.Contains(string(media), "RAWDATA") || !security.IsEncrypted(media) {
		t.Fatalf("media.json should be encrypted, err=%v", err)
	}

	reloaded := storage.NewStore(path)
	reloaded.Load()
	chat := reloaded.GetChat(jid)
	if chat == nil || len(chat.Messages) != 1 || chat.Messages[0].Raw != "RAWDATA" {
		t.Fatalf("raw media not restored: %+v", chat)
	}
}

func TestUpdateStatusAndReaction(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	store.AddMessage(jid, storage.Msg{ID: "m1", FromMe: true, TS: 1000, Text: "halo", Status: "sent"})

	if !store.UpdateStatus(jid, []string{"m1"}, "delivered") {
		t.Fatal("expected status change to delivered")
	}
	if store.UpdateStatus(jid, []string{"m1"}, "sent") {
		t.Fatal("status should not downgrade")
	}
	if !store.UpdateStatus(jid, []string{"m1"}, "read") {
		t.Fatal("expected status change to read")
	}
	chat := store.GetChat(jid)
	if chat.Messages[0].Status != "read" {
		t.Fatalf("unexpected status: %q", chat.Messages[0].Status)
	}

	if !store.SetReaction(jid, "m1", "628999@s.whatsapp.net", "👍") {
		t.Fatal("expected reaction to be added")
	}
	if store.SetReaction(jid, "m1", "628999@s.whatsapp.net", "👍") {
		t.Fatal("same reaction should not count as change")
	}
	chat = store.GetChat(jid)
	if chat.Messages[0].Reactions["628999@s.whatsapp.net"] != "👍" {
		t.Fatalf("reaction missing: %+v", chat.Messages[0].Reactions)
	}
	if !store.SetReaction(jid, "m1", "628999@s.whatsapp.net", "") {
		t.Fatal("expected reaction removal")
	}
}

func TestRawMediaStripsThumbnail(t *testing.T) {
	img := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Mimetype:      proto.String("image/jpeg"),
		DirectPath:    proto.String("/d"),
		MediaKey:      []byte("0123456789abcdef"),
		JPEGThumbnail: []byte("thumb"),
		ContextInfo:   &waE2E.ContextInfo{StanzaID: proto.String("x")},
	}}
	raw := rawMedia(img)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("invalid raw media: %v", err)
	}
	var parsed waE2E.Message
	if err := proto.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(parsed.GetImageMessage().GetJPEGThumbnail()) != 0 || parsed.GetImageMessage().GetContextInfo() != nil {
		t.Fatal("thumbnail and context should be stripped")
	}
	if len(img.GetImageMessage().GetJPEGThumbnail()) == 0 {
		t.Fatal("original message should not be mutated")
	}
}

func TestTerminalPreview(t *testing.T) {
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("TERM_PROGRAM", "")
	out, ok := terminalPreview([]byte("abc"))
	if !ok || !strings.HasPrefix(out, "\x1b_Gf=100") {
		t.Fatalf("expected kitty preview, ok=%v out=%q", ok, out)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	out, ok = terminalPreview([]byte("abc"))
	if !ok || !strings.HasPrefix(out, "\x1b]1337;File=inline=1") {
		t.Fatalf("expected WezTerm preview, ok=%v out=%q", ok, out)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	if _, ok := terminalPreview([]byte("abc")); ok {
		t.Fatal("plain terminal should not support inline preview")
	}
}

func setupChatModel(t *testing.T) model {
	t.Helper()
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	store.UpsertChat(jid, "", 0, 1000)
	store.SetContact(jid, "Budi")
	store.AddMessage(jid, storage.Msg{ID: "1", Sender: jid, Name: "Budi", TS: 2000, Text: "halo bro"})
	store.AddMessage(jid, storage.Msg{ID: "2", Sender: jid, Name: "Budi", TS: 3000, Text: "[gambar]", Raw: "abc"})
	m := newModel()
	m.width, m.height, m.ready = 100, 30, true
	return m
}

func TestHelpOverlayFlow(t *testing.T) {
	m := setupChatModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = next.(model)
	if !m.showHelp || !strings.Contains(m.View(), "Bantuan") {
		t.Fatal("help overlay did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.showHelp {
		t.Fatal("help overlay did not close")
	}
}

func TestSearchFlow(t *testing.T) {
	m := setupChatModel(t)
	ani := "628444555666@s.whatsapp.net"
	store.SetContact(ani, "Ani")
	store.AddMessage(ani, storage.Msg{ID: "9", Sender: ani, Name: "Ani", TS: 4000, Text: "rapat jam lima"})
	m.reload()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(model)
	if !m.searching {
		t.Fatal("search mode did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("budi")})
	m = next.(model)
	if len(m.chats) != 1 {
		t.Fatalf("expected 1 chat, got %d", len(m.chats))
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.searching || m.query != "" || len(m.chats) != 2 {
		t.Fatal("search filter did not clear")
	}
}

func TestReplyAndReactFlow(t *testing.T) {
	m := setupChatModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.focus != focusInput {
		t.Fatal("chat did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = next.(model)
	if m.pickerMode != "reply" {
		t.Fatalf("reply picker did not open: %q", m.pickerMode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.replyTo != "2" || m.replyText != "🖼 Gambar" {
		t.Fatalf("reply target not set: %q %q", m.replyTo, m.replyText)
	}
	if !strings.Contains(m.View(), "balas:") {
		t.Fatal("reply banner missing from view")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.replyTo != "" {
		t.Fatal("esc should clear reply target")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if !m.emojiOpen || m.emojiMode != "react" || m.reactTarget.ID != "2" {
		t.Fatalf("react emoji picker did not open: open=%v mode=%q target=%q", m.emojiOpen, m.emojiMode, m.reactTarget.ID)
	}
}

func TestEmojiPickerInsertFlow(t *testing.T) {
	m := setupChatModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = next.(model)
	if !m.emojiOpen || m.emojiMode != "insert" {
		t.Fatalf("emoji picker did not open: open=%v mode=%q", m.emojiOpen, m.emojiMode)
	}
	if !strings.Contains(m.View(), "Pilih emoji") {
		t.Fatal("emoji picker view missing")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(model)
	if m.emojiIdx != 1 {
		t.Fatalf("emoji selection did not move: %d", m.emojiIdx)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.emojiOpen {
		t.Fatal("emoji picker should close after choose")
	}
	if m.input.Value() != emojiList[1] {
		t.Fatalf("emoji not inserted, got %q", m.input.Value())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.emojiOpen {
		t.Fatal("esc should close emoji picker")
	}
}

func TestInlineMediaPreview(t *testing.T) {
	thumb := demoThumb()
	if thumb == "" {
		t.Fatal("demo thumbnail is empty")
	}
	lines := renderThumb(thumb, 16, 6)
	if len(lines) == 0 || !strings.Contains(lines[0], "\x1b[38;2;") || !strings.Contains(lines[0], "▀") {
		t.Fatalf("thumbnail did not render as half blocks: %v", lines)
	}
	msg := storage.Msg{ID: "img", Sender: "x", Name: "Budi", TS: 1000, Text: "[gambar] suasana kantor", Thumb: thumb}
	out := strings.Join(renderMsg(msg, 70), "\n")
	if strings.Contains(out, "[gambar]") {
		t.Fatalf("raw placeholder should not be shown:\n%s", out)
	}
	if !strings.Contains(out, "Gambar") || !strings.Contains(out, "suasana kantor") || !strings.Contains(out, "▀") {
		t.Fatalf("media preview missing:\n%s", out)
	}
}

func TestSendMediaPromptFlow(t *testing.T) {
	m := setupChatModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m = next.(model)
	if !m.sendOpen || !strings.Contains(m.View(), "Kirim media") {
		t.Fatal("send media prompt did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.sendOpen {
		t.Fatal("send media prompt did not close")
	}
}

func TestMediaPickerFlow(t *testing.T) {
	m := setupChatModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	m = next.(model)
	if m.pickerMode != "media" || len(m.pickerIdx) != 1 || m.pickerIdx[0] != 1 {
		t.Fatalf("media picker wrong: mode=%q idx=%v", m.pickerMode, m.pickerIdx)
	}
	if !strings.Contains(m.View(), "Media di chat") {
		t.Fatal("media picker view missing")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.pickerMode != "" {
		t.Fatal("media picker did not close")
	}
}

func TestLoadingStateWhenChatListEmpty(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	oldSynced := whatsapp.HistorySynced()
	whatsapp.SetHistorySynced(false)
	defer whatsapp.SetHistorySynced(oldSynced)

	m := newModel()
	m.width, m.height, m.ready = 100, 30, true
	if !m.loading {
		t.Fatal("expected loading state when store is empty")
	}
	if m.Init() == nil {
		t.Fatal("expected spinner tick command while loading")
	}
	view := m.View()
	if !strings.Contains(view, "Memuat chat") || !strings.Contains(view, "Menyinkronkan chat") {
		t.Fatalf("loading text missing from view:\n%s", view)
	}

	whatsapp.SetHistorySynced(true)
	updated, _ := m.Update(refreshMsg{})
	after := updated.(model)
	if after.loading {
		t.Fatal("loading should stop after history sync completes")
	}
	if !strings.Contains(after.View(), "Belum ada chat") {
		t.Fatalf("empty state missing after loading:\n%s", after.View())
	}
}

func TestFooterShowsOnlineAndOffline(t *testing.T) {
	store = newDemoStore()
	whatsapp.SetOnline(false)
	defer whatsapp.SetOnline(false)
	m := newModel()
	m.width = 110
	if !strings.Contains(m.footerText(), "offline") {
		t.Fatalf("expected offline footer, got %q", m.footerText())
	}
	whatsapp.SetOnline(true)
	if !strings.Contains(m.footerText(), "online") {
		t.Fatalf("expected online footer, got %q", m.footerText())
	}
}
