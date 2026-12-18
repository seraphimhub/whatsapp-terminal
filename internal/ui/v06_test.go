package ui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/storage"
)

func TestDemoModeRichData(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	if len(env.Store().Contacts()) < 3 {
		t.Fatalf("demo contacts too few: %d", len(env.Store().Contacts()))
	}
	if len(env.Store().Groups()) == 0 {
		t.Fatal("demo group missing")
	}
	if len(env.Store().Statuses()) == 0 {
		t.Fatal("demo status missing")
	}
	hits, _ := env.Store().SearchMessages(storage.SearchFilter{Query: "rapat"})
	if len(hits) == 0 {
		t.Fatal("demo search should find messages")
	}
	chat := env.Store().GetChat("6281234567890@s.whatsapp.net")
	if chat == nil {
		t.Fatal("demo chat missing")
	}
	foundImage := false
	for _, m := range chat.Messages {
		if m.MediaPath != "" {
			foundImage = true
			if _, err := os.Stat(m.MediaPath); err != nil {
				t.Fatalf("demo image file missing: %v", err)
			}
		}
	}
	if !foundImage {
		t.Fatal("demo image file path missing")
	}
}

func TestResponsiveLayoutSizes(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 40}, {160, 50}} {
		m := newModel()
		m.width, m.height, m.ready = size[0], size[1], true
		view := m.View()
		if !strings.Contains(view, "Budi Santoso") {
			t.Fatalf("%dx%d: chat list missing", size[0], size[1])
		}
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = next.(model)
		view = m.View()
		if !strings.Contains(view, "Budi Santoso") || !strings.Contains(view, "ketik") && !strings.Contains(view, "›") {
			t.Fatalf("%dx%d: conversation view incomplete", size[0], size[1])
		}
	}
}

func TestContactAccountAndSearchModals(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := storage.EnsureAccounts(); err != nil {
		t.Fatal(err)
	}
	e := setupUI(t)
	e.store = NewDemoStore()
	m := newModel()
	m.width, m.height, m.ready = 120, 40, true

	// Contacts modal.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	m = next.(model)
	if !m.contactsOpen || !strings.Contains(m.View(), "Kontak & Grup") {
		t.Fatal("contacts modal did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(model)
	if m.contactTab != 1 || !strings.Contains(m.View(), "Grup Kantor") {
		t.Fatal("group tab missing")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.contactsOpen || m.selected == "" {
		t.Fatal("enter on group should open chat")
	}

	// Global search modal.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	m = next.(model)
	if !m.searchOpen {
		t.Fatal("search modal did not open")
	}
	for _, r := range "rapat" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(model)
	}
	if len(m.searchHits) == 0 {
		t.Fatal("search found no hits")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(model)
	if m.searchKind != 1 {
		t.Fatalf("kind filter did not cycle: %d", m.searchKind)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.searchOpen {
		t.Fatal("search modal did not close")
	}

	// Account modal (from chat list).
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = next.(model)
	if !m.accountsOpen || !strings.Contains(m.View(), "Akun WhatsApp") {
		t.Fatal("account modal did not open")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.accountsOpen {
		t.Fatal("account modal did not close")
	}
}

func TestAdvancedMessagingPickers(t *testing.T) {
	m := setupChatModel(t)
	jid := "628111222333@s.whatsapp.net"
	env.Store().AddMessage(jid, storage.Msg{ID: "3", FromMe: true, Sender: "0@s.whatsapp.net", TS: 4000, Text: "pesan saya"})
	m.reload()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	// Edit picker opens and selects the own message.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = next.(model)
	if m.pickerMode != "edit" {
		t.Fatalf("edit picker did not open: %q", m.pickerMode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.editingID == "" {
		t.Fatal("edit target not set")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.editingID != "" {
		t.Fatal("esc should cancel edit")
	}
	// Delete picker.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = next.(model)
	if m.pickerMode != "delete" {
		t.Fatalf("delete picker did not open: %q", m.pickerMode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	// Forward picker -> target chat picker.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	m = next.(model)
	if m.pickerMode != "forward" {
		t.Fatalf("forward picker did not open: %q", m.pickerMode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if !m.forwardOpen || !strings.Contains(m.View(), "Teruskan pesan") {
		t.Fatal("forward target picker did not open")
	}
}
