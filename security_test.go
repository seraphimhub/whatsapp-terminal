package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/security"

	"wa/internal/storage"
)

func TestCacheEncryptedWithSeparateKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	s := storage.NewStore(path)
	s.SetContact("628111@s.whatsapp.net", "Budi")
	s.AddMessage("628111@s.whatsapp.net", storage.Msg{ID: "1", Text: "pesan rahasia", Raw: "SECRETRAW"})
	s.Save()

	cache, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(cache, []byte("pesan rahasia")) || bytes.Contains(cache, []byte("SECRETRAW")) {
		t.Fatal("cache.json contains plaintext")
	}
	key, err := os.ReadFile(filepath.Join(dir, "cache.key"))
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 32 {
		t.Fatalf("key length = %d, want 32", len(key))
	}
	if bytes.Contains(cache, key) {
		t.Fatal("key must not be stored inside the encrypted file")
	}
	info, err := os.Stat(filepath.Join(dir, "cache.key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key permissions = %o, want 600", info.Mode().Perm())
	}
	cinfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if cinfo.Mode().Perm() != 0o600 {
		t.Fatalf("cache permissions = %o, want 600", cinfo.Mode().Perm())
	}
}

func TestLegacyCacheMigratesToEncrypted(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	legacy := `{"chats":[{"id":"628111@s.whatsapp.net","name":"Budi","messages":[{"id":"1","ts":1000,"text":"halo lama"}]}],"contacts":{"628111@s.whatsapp.net":"Budi"},"aliases":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s := storage.NewStore(path)
	s.Load()
	if err := s.LoadError(); err != nil {
		t.Fatalf("load error: %v", err)
	}
	if chat := s.GetChat("628111@s.whatsapp.net"); chat == nil || len(chat.Messages) != 1 || chat.Messages[0].Text != "halo lama" {
		t.Fatalf("legacy data lost: %+v", chat)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !security.IsEncrypted(data) || bytes.Contains(data, []byte("halo lama")) {
		t.Fatal("legacy cache was not migrated to encrypted format")
	}
	reloaded := storage.NewStore(path)
	reloaded.Load()
	if chat := reloaded.GetChat("628111@s.whatsapp.net"); chat == nil || chat.Messages[0].Text != "halo lama" {
		t.Fatalf("migrated cache not readable: %+v", chat)
	}
}

func TestMissingKeyDoesNotOverwriteCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	s := storage.NewStore(path)
	s.AddMessage("628111@s.whatsapp.net", storage.Msg{ID: "1", Text: "penting"})
	s.Save()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "cache.key")); err != nil {
		t.Fatal(err)
	}
	broken := storage.NewStore(path)
	broken.Load()
	if broken.LoadError() == nil {
		t.Fatal("expected load error when key is missing")
	}
	broken.AddMessage("628111@s.whatsapp.net", storage.Msg{ID: "2", Text: "baru"})
	broken.Save()
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("encrypted cache must not be overwritten when it cannot be decrypted")
	}
}

func TestWrongKeyDoesNotOverwriteCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	s := storage.NewStore(path)
	s.AddMessage("628111@s.whatsapp.net", storage.Msg{ID: "1", Text: "penting"})
	s.Save()
	before, _ := os.ReadFile(path)
	other := make([]byte, 32)
	if err := os.WriteFile(filepath.Join(dir, "cache.key"), other, 0o600); err != nil {
		t.Fatal(err)
	}
	broken := storage.NewStore(path)
	broken.Load()
	if broken.LoadError() == nil {
		t.Fatal("expected decrypt error with wrong key")
	}
	broken.Save()
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("cache should stay untouched after a decrypt failure")
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := []byte("halo dunia")
	enc, err := security.EncryptData(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, plain) {
		t.Fatal("ciphertext contains plaintext")
	}
	dec, err := security.DecryptData(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("got %q", dec)
	}
	// Tampered ciphertext must fail authentication.
	enc[len(enc)-1] ^= 0xff
	if _, err := security.DecryptData(key, enc); err == nil {
		t.Fatal("tampered ciphertext should not decrypt")
	}
}

func TestStatusStoreExpiryAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s := storage.NewStore(filepath.Join(dir, "cache.json"))
	now := time.Now().UnixMilli()
	if !s.AddStatus(storage.Status{ID: "s1", Sender: "628111@s.whatsapp.net", Name: "Budi", TS: now, Text: "[gambar] senja", Thumb: "TH", Raw: "RAW"}) {
		t.Fatal("expected new status")
	}
	if s.AddStatus(storage.Status{ID: "s1", Sender: "628111@s.whatsapp.net", Name: "Budi", TS: now, Text: "[gambar] senja", Thumb: "TH", Raw: "RAW"}) {
		t.Fatal("duplicate status should not count as change")
	}
	s.AddStatus(storage.Status{ID: "old", Sender: "628222@s.whatsapp.net", Name: "Lama", TS: now - int64(25*time.Hour/time.Millisecond), Text: "kedaluwarsa"})
	list := s.Statuses()
	if len(list) != 1 || list[0].ID != "s1" {
		t.Fatalf("expected 1 unexpired status, got %d", len(list))
	}
	s.Save()
	reloaded := storage.NewStore(filepath.Join(dir, "cache.json"))
	reloaded.Load()
	got := reloaded.Statuses()
	if len(got) != 1 || got[0].Raw != "RAW" || got[0].Thumb != "TH" {
		t.Fatalf("status not persisted: %+v", got)
	}
}

func TestExportChatOnlySelected(t *testing.T) {
	oldWD, _ := os.Getwd()
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	store = storage.NewStore(filepath.Join(dir, "cache.json"))
	budi := "628111@s.whatsapp.net"
	ani := "628222@s.whatsapp.net"
	store.SetContact(budi, "Budi")
	store.SetContact(ani, "Ani")
	store.AddMessage(budi, storage.Msg{ID: "m1", Sender: budi, Name: "Budi", TS: 1700000000000, Text: "halo budi"})
	store.AddMessage(budi, storage.Msg{ID: "m2", FromMe: true, TS: 1700000001000, Text: "[gambar] foto", Thumb: "x"})
	store.AddMessage(ani, storage.Msg{ID: "m3", Sender: ani, Name: "Ani", TS: 1700000002000, Text: "rahasia ani"})

	txt, js, err := ExportChat(budi, "exports")
	if err != nil {
		t.Fatal(err)
	}
	tb, err := os.ReadFile(txt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tb), "halo budi") || !strings.Contains(string(tb), "kamu:") {
		t.Fatalf("txt export missing messages:\n%s", tb)
	}
	if strings.Contains(string(tb), "rahasia ani") {
		t.Fatal("export leaked another chat")
	}
	jb, err := os.ReadFile(js)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		ChatID      string `json:"chatId"`
		MessageList []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(jb, &parsed); err != nil {
		t.Fatalf("invalid json export: %v", err)
	}
	if parsed.ChatID != budi || len(parsed.MessageList) != 2 {
		t.Fatalf("unexpected json export: %+v", parsed)
	}
	if parsed.MessageList[1].Type != "gambar" {
		t.Fatalf("media type not exported: %+v", parsed.MessageList[1])
	}
}

func TestPrepareOutgoingFileValidation(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "foto.txt")
	if err := os.WriteFile(good, []byte("halo dunia ini file teks"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, mime, name, err := prepareOutgoingFile(good)
	if err != nil || len(data) == 0 || name != "foto.txt" || !strings.HasPrefix(mime, "text/") {
		t.Fatalf("unexpected result: mime=%q name=%q err=%v", mime, name, err)
	}
	empty := filepath.Join(dir, "kosong.txt")
	_ = os.WriteFile(empty, nil, 0o600)
	if _, _, _, err := prepareOutgoingFile(empty); err == nil {
		t.Fatal("empty file should be rejected")
	}
	exe := filepath.Join(dir, "virus.exe")
	_ = os.WriteFile(exe, []byte("MZ data"), 0o600)
	if _, _, _, err := prepareOutgoingFile(exe); err == nil {
		t.Fatal("executable extension should be rejected")
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(good, link); err == nil {
		if _, _, _, err := prepareOutgoingFile(link); err == nil {
			t.Fatal("symlink should be rejected")
		}
	}
	t.Setenv("WA_MAX_MEDIA_MB", "1")
	big := filepath.Join(dir, "besar.bin")
	_ = os.WriteFile(big, bytes.Repeat([]byte{1}, 2<<20), 0o600)
	if _, _, _, err := prepareOutgoingFile(big); err == nil {
		t.Fatal("oversized file should be rejected")
	}
}

func TestResolveMimeDoesNotTrustExtension(t *testing.T) {
	data := []byte("%PDF-1.4 fake pdf content")
	if got := resolveMime("foto.jpg", data); got == "image/jpeg" {
		t.Fatalf("extension must not make non-image data an image, got %q", got)
	}
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0}
	if got := resolveMime("file.bin", png); got != "image/png" {
		t.Fatalf("sniffed mime = %q, want image/png", got)
	}
}

func TestSaveMediaFileNeverOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media")
	p1, err := saveMediaFile(dir, "foto.jpg", []byte("satu"))
	if err != nil {
		t.Fatal(err)
	}
	p2, err := saveMediaFile(dir, "foto.jpg", []byte("dua"))
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatal("second save must not overwrite the first file")
	}
	b1, _ := os.ReadFile(p1)
	if string(b1) != "satu" {
		t.Fatalf("first file changed: %q", b1)
	}
	info, err := os.Stat(p2)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("media permissions = %o, want 600", info.Mode().Perm())
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("media dir permissions = %o, want 700", info.Mode().Perm())
	}
}

func TestRedactLogLine(t *testing.T) {
	line := security.RedactLine("pairing code: ABC12345 nomor 6281234567890 token=rahasia")
	if strings.Contains(line, "6281234567890") {
		t.Fatalf("phone number leaked: %q", line)
	}
	if strings.Contains(line, "rahasia") || strings.Contains(line, "ABC12345") {
		t.Fatalf("secret leaked: %q", line)
	}
}

func TestEventQueueCoalescesRefresh(t *testing.T) {
	q := newEventQueue()
	for i := 0; i < 100; i++ {
		q.notify(refreshMsg{})
	}
	if len(q.refresh) != 1 {
		t.Fatalf("refresh channel should hold one coalesced token, got %d", len(q.refresh))
	}
	if len(q.critical) != 0 {
		t.Fatal("refresh must not use the critical queue")
	}
}

func TestEventQueueDropsAreCounted(t *testing.T) {
	q := &eventQueue{critical: make(chan any, 2), refresh: make(chan struct{}, 1)}
	for i := 0; i < 5; i++ {
		q.notify(statusMsg{text: "x"})
	}
	if len(q.critical) != 2 {
		t.Fatalf("critical queue length = %d, want 2", len(q.critical))
	}
	if q.dropped.Load() != 3 {
		t.Fatalf("dropped = %d, want 3", q.dropped.Load())
	}
}

func TestReconnectDelayBounds(t *testing.T) {
	prev := time.Duration(0)
	for attempt := 1; attempt <= 10; attempt++ {
		d := reconnectDelay(attempt)
		if d < time.Second || d > 80*time.Second {
			t.Fatalf("attempt %d delay out of range: %v", attempt, d)
		}
		if attempt > 1 && d < prev/2 {
			t.Fatalf("delay should grow with attempts: %v then %v", prev, d)
		}
		prev = d
	}
}

func TestStoryViewerFlow(t *testing.T) {
	store = newDemoStore()
	online.Store(false)
	m := newModel()
	m.width, m.height, m.ready = 110, 34, true
	if len(m.stories) == 0 {
		t.Fatal("demo store should have statuses")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = next.(model)
	if !m.storiesOpen {
		t.Fatal("story viewer did not open")
	}
	view := m.View()
	if !strings.Contains(view, "Status / Story") || !strings.Contains(view, "▀") {
		t.Fatalf("story view missing title or inline image:\n%s", view)
	}
	first := m.stories[0].ID
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(model)
	if m.storyIdx != 1 || m.stories[m.storyIdx].ID == first {
		t.Fatalf("story did not advance: idx=%d", m.storyIdx)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.storiesOpen {
		t.Fatal("esc should close the story viewer")
	}
}

func TestChatListShowsStoryCountBadge(t *testing.T) {
	store = newDemoStore()
	online.Store(true)
	m := newModel()
	m.width, m.height, m.ready = 110, 34, true
	m.status = ""
	view := m.View()
	if !strings.Contains(view, "story") {
		t.Fatalf("story badge missing from top bar:\n%s", view)
	}
	if !strings.Contains(view, "online") {
		t.Fatalf("online indicator missing:\n%s", view)
	}
}

func TestSaveLoopStopsOnCancel(t *testing.T) {
	s := storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.SaveLoop(ctx, time.Millisecond)
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("SaveLoop did not stop after cancel")
	}
}

func FuzzSanitizeFilePart(f *testing.F) {
	f.Add("laporan.pdf")
	f.Add("../../etc/passwd")
	f.Add("nama dengan spasi & unicode ✨.txt")
	f.Add("\x00\x01..\\..\\evil")
	f.Fuzz(func(t *testing.T, s string) {
		out := sanitizeFilePart(s)
		if strings.ContainsAny(out, "/\\\x00") {
			t.Fatalf("unsafe output %q for input %q", out, s)
		}
		if out == "." || out == ".." {
			t.Fatalf("dot output for input %q", s)
		}
	})
}

func FuzzRedactLine(f *testing.F) {
	f.Add("connected 6281234567890")
	f.Add("key=abc123 token:xyz")
	f.Fuzz(func(t *testing.T, s string) {
		out := security.RedactLine(s)
		for _, run := range strings.Fields(out) {
			if len(run) >= 8 && isAllDigits(run) {
				t.Fatalf("digit run leaked: %q", out)
			}
		}
	})
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
