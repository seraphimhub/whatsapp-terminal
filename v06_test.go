package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/updater"

	"wa/internal/storage"
)

func TestAccountMigrationAndIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	// Legacy single-account files in the working directory.
	if err := os.WriteFile("cache.json", []byte(`{"chats":[{"id":"628111@s.whatsapp.net","name":"Budi","messages":[{"id":"1","ts":1000,"text":"halo lama"}]}],"contacts":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("wa.db", []byte("legacy-session"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.EnsureAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Accounts) != 1 || reg.Accounts[0].ID != "default" || reg.Active != "default" {
		t.Fatalf("unexpected registry: %+v", reg)
	}
	if _, err := os.Stat(filepath.Join("accounts", "default", "cache.json")); err != nil {
		t.Fatalf("legacy cache not migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join("accounts", "default", "wa.db")); err != nil {
		t.Fatalf("legacy session not migrated: %v", err)
	}
	if _, err := os.Stat("cache.json"); !os.IsNotExist(err) {
		t.Fatal("legacy cache should be moved, not copied")
	}
	// Old data still readable from the migrated account.
	currentAccountID = "default"
	s := storage.NewStore(dataPath("cache.json"))
	s.Load()
	if chat := s.GetChat("628111@s.whatsapp.net"); chat == nil || chat.Messages[0].Text != "halo lama" {
		t.Fatalf("migrated data lost: %+v", chat)
	}

	// Second account is isolated.
	acc, err := storage.CreateAccount("Kerja")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ID == "default" || !storage.ValidateAccountID(acc.ID) {
		t.Fatalf("bad account id: %q", acc.ID)
	}
	currentAccountID = acc.ID
	other := storage.NewStore(dataPath("cache.json"))
	other.Load()
	if chat := other.GetChat("628111@s.whatsapp.net"); chat != nil {
		t.Fatal("chat leaked between accounts")
	}
	if err := selectAccount("default"); err != nil {
		t.Fatal(err)
	}
	if currentAccountID != "default" {
		t.Fatal("selectAccount did not switch")
	}
	if err := storage.RemoveAccount("default"); err == nil {
		t.Fatal("active account should not be removable")
	}
	if err := selectAccount(acc.ID); err != nil {
		t.Fatal(err)
	}
	if err := storage.RemoveAccount("default"); err != nil {
		t.Fatalf("remove inactive account failed: %v", err)
	}
}

func TestSearchMessagesFiltersAndPagination(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	chat := "628111@s.whatsapp.net"
	base := time.Now().AddDate(0, 0, -10).UnixMilli()
	for i := 0; i < 12; i++ {
		text := "rapat tim"
		if i%3 == 0 {
			text = "[gambar] rapat foto"
		}
		store.AddMessage(chat, storage.Msg{ID: string(rune('a' + i)), Sender: chat, Name: "Budi", TS: base + int64(i)*1000, Text: text})
	}
	hits, total := store.SearchMessages(storage.SearchFilter{Query: "rapat", Limit: 5})
	if total != 12 || len(hits) != 5 {
		t.Fatalf("pagination wrong: total=%d len=%d", total, len(hits))
	}
	if hits[0].Msg.TS < hits[1].Msg.TS {
		t.Fatal("results should be newest first")
	}
	hits, total = store.SearchMessages(storage.SearchFilter{Query: "rapat", Kind: "gambar"})
	if total != 4 || len(hits) != 4 {
		t.Fatalf("kind filter wrong: total=%d", total)
	}
	hits, total = store.SearchMessages(storage.SearchFilter{Query: "rapat", Since: time.Now().AddDate(0, 0, -2).UnixMilli()})
	if total != 0 {
		t.Fatalf("date filter wrong: %d", total)
	}
	hits, total = store.SearchMessages(storage.SearchFilter{Query: "rapat", Offset: 10, Limit: 5})
	if total != 12 || len(hits) != 2 {
		t.Fatalf("offset wrong: total=%d len=%d", total, len(hits))
	}
}

func TestEditDeleteAndContacts(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	chat := "628111@s.whatsapp.net"
	store.SetContact(chat, "Budi")
	store.AddMessage(chat, storage.Msg{ID: "m1", FromMe: true, Sender: "0@s.whatsapp.net", TS: 1000, Text: "lama"})
	store.AddMessage(chat, storage.Msg{ID: "m2", Sender: chat, Name: "Budi", TS: 2000, Text: "halo"})
	if !store.EditMessage(chat, "m1", "baru") {
		t.Fatal("edit failed")
	}
	if store.EditMessage(chat, "m2", "x") {
		t.Fatal("incoming message should not be editable")
	}
	c := store.GetChat(chat)
	if c.Messages[0].Text != "baru" || !c.Messages[0].Edited {
		t.Fatalf("edit not stored: %+v", c.Messages[0])
	}
	if !store.DeleteMessage(chat, "m2") {
		t.Fatal("delete failed")
	}
	if len(store.GetChat(chat).Messages) != 1 {
		t.Fatal("message not removed")
	}
	contacts := store.Contacts()
	if len(contacts) != 1 || contacts[0].Name != "Budi" {
		t.Fatalf("contacts wrong: %+v", contacts)
	}
	group := "120363000000000001@g.us"
	store.UpsertChat(group, "Grup Kantor", 0, 0)
	store.AddMessage(group, storage.Msg{ID: "g1", Sender: chat, Name: "Budi", TS: 3000, Text: "pagi"})
	groups := store.Groups()
	if len(groups) != 1 || groups[0].Name != "Grup Kantor" {
		t.Fatalf("groups wrong: %+v", groups)
	}
	if members := store.GroupMembers(group); len(members) != 1 || members[0] != "Budi" {
		t.Fatalf("members wrong: %v", members)
	}
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageOrientationAndPreviewFallback(t *testing.T) {
	data := testJPEG(t, 40, 20)
	if got := jpegOrientation(data); got != 1 {
		t.Fatalf("orientation without EXIF = %d", got)
	}
	// EXIF orientation 6 rotates 90 degrees, swapping width and height.
	img, err := decodeOriented(data)
	if err != nil {
		t.Fatal(err)
	}
	rot := applyOrientation(img, 6)
	if rot.Bounds().Dx() != 20 || rot.Bounds().Dy() != 40 {
		t.Fatalf("rotation did not swap dimensions: %v", rot.Bounds())
	}
	meta := imageInfo(data)
	if meta.Format != "jpeg" || meta.Width != 40 || meta.Height != 20 || meta.Size == 0 {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	content, mode, ok := previewImage(data, 40, 20)
	if !ok || mode != "ansi" || !strings.Contains(content, "▀") {
		t.Fatalf("ansi fallback failed: ok=%v mode=%q", ok, mode)
	}
	lines := strings.Split(content, "\n")
	if len(lines) > 20 {
		t.Fatalf("preview exceeded row limit: %d", len(lines))
	}

	t.Setenv("TERM", "xterm-kitty")
	content, mode, ok = previewImage(data, 40, 20)
	if !ok || mode != "kitty" || !strings.HasPrefix(content, "\x1b_Gf=100") {
		t.Fatalf("kitty preview failed: ok=%v mode=%q", ok, mode)
	}

	t.Setenv("TERM", "foot")
	t.Setenv("TERM_PROGRAM", "foot")
	content, mode, ok = previewImage(data, 40, 20)
	if !ok || mode != "sixel" || !strings.HasPrefix(content, "\x1bPq") {
		t.Fatalf("sixel preview failed: ok=%v mode=%q", ok, mode)
	}

	if _, _, ok := previewImage([]byte("not an image"), 40, 20); ok {
		t.Fatal("corrupted image should not preview")
	}
}

func TestPreviewImageFileAndAspect(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wide.jpg")
	if err := os.WriteFile(path, testJPEG(t, 200, 50), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := renderImageFile(path, 30, 10)
	if len(lines) == 0 || len(lines) > 10 {
		t.Fatalf("unexpected line count: %d", len(lines))
	}
	// Wide image should use full width but fewer rows, preserving aspect.
	if len(lines) >= 10 {
		t.Fatalf("wide image should not fill all rows: %d", len(lines))
	}
}

func TestDemoModeRichData(t *testing.T) {
	store = newDemoStore()
	if len(store.Contacts()) < 3 {
		t.Fatalf("demo contacts too few: %d", len(store.Contacts()))
	}
	if len(store.Groups()) == 0 {
		t.Fatal("demo group missing")
	}
	if len(store.Statuses()) == 0 {
		t.Fatal("demo status missing")
	}
	hits, _ := store.SearchMessages(storage.SearchFilter{Query: "rapat"})
	if len(hits) == 0 {
		t.Fatal("demo search should find messages")
	}
	chat := store.GetChat("6281234567890@s.whatsapp.net")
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
	store = newDemoStore()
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
	store = newDemoStore()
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
	store.AddMessage(jid, storage.Msg{ID: "3", FromMe: true, Sender: "0@s.whatsapp.net", TS: 4000, Text: "pesan saya"})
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

func TestUpdateURLRestriction(t *testing.T) {
	good := []string{
		"https://github.com/seraphimhub/whatsapp-terminal/releases/download/v0.6.0/wa-linux-amd64",
		"https://objects.githubusercontent.com/foo",
		"http://127.0.0.1:1234/download",
	}
	for _, u := range good {
		if !updater.ValidReleaseURL(u) {
			t.Errorf("expected valid: %s", u)
		}
	}
	bad := []string{
		"http://github.com/seraphimhub/whatsapp-terminal/releases/download/x",
		"https://evil.example.com/wa-linux-amd64",
		"https://github.com/other/repo/releases/download/x",
		"file:///etc/passwd",
	}
	for _, u := range bad {
		if updater.ValidReleaseURL(u) {
			t.Errorf("expected invalid: %s", u)
		}
	}
}
