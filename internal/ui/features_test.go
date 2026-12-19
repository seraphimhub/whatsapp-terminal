package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/media"
	"wa/internal/storage"
)

func setupChatModel(t *testing.T) model {
	t.Helper()
	e := setupUI(t)
	e.store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	env.Store().UpsertChat(jid, "", 0, 1000)
	env.Store().SetContact(jid, "Budi")
	env.Store().AddMessage(jid, storage.Msg{ID: "1", Sender: jid, Name: "Budi", TS: 2000, Text: "halo bro"})
	env.Store().AddMessage(jid, storage.Msg{ID: "2", Sender: jid, Name: "Budi", TS: 3000, Text: "[gambar]", Raw: "abc"})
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
	env.Store().SetContact(ani, "Ani")
	env.Store().AddMessage(ani, storage.Msg{ID: "9", Sender: ani, Name: "Ani", TS: 4000, Text: "rapat jam lima"})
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

func renderMsg(msg storage.Msg, w int) []string {
	return renderMsgGrouped(msg, w, true)
}

func TestInlineMediaPreview(t *testing.T) {
	thumb := demoThumb()
	if thumb == "" {
		t.Fatal("demo thumbnail is empty")
	}
	lines := media.RenderThumb(thumb, 16, 6)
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
	e := setupUI(t)
	e.store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	e.synced = false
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

	e.synced = true
	updated, _ := m.Update(RefreshMsg{})
	after := updated.(model)
	if after.loading {
		t.Fatal("loading should stop after history sync completes")
	}
	if !strings.Contains(after.View(), "Belum ada chat") {
		t.Fatalf("empty state missing after loading:\n%s", after.View())
	}
}

func TestFooterStaysVisibleWhenTooWideAndStatusEmpty(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	e.online = true
	m := newModel()
	m.width, m.height, m.ready = 30, 30, true
	m.status = ""
	view := m.View()
	lines := strings.Split(view, "\n")
	footer := lines[len(lines)-1]
	if strings.TrimSpace(footer) == "" {
		t.Fatal("footer should not be empty when it is wider than the screen")
	}
	if !strings.Contains(footer, "online") {
		t.Fatalf("truncated footer should keep the connection label, got %q", footer)
	}
}

func TestFooterShowsOnlineAndOffline(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	e.online = false
	m := newModel()
	m.width = 110
	if !strings.Contains(m.footerText(), "offline") {
		t.Fatalf("expected offline footer, got %q", m.footerText())
	}
	e.online = true
	if !strings.Contains(m.footerText(), "online") {
		t.Fatalf("expected online footer, got %q", m.footerText())
	}
}
