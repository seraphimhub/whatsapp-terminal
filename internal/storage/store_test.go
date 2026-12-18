package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"wa/internal/security"
)

func TestStoreReloadsEncryptedCacheAndMedia(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	store := NewStore(path)
	jid := "628111222333@s.whatsapp.net"
	store.SetContact(jid, "Budi")
	store.AddMessage(jid, Msg{ID: "m1", FromMe: true, TS: 2000, Text: "halo", Raw: "RAWDATA"})
	store.Save()

	cache, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !security.IsEncrypted(cache) || bytes.Contains(cache, []byte("halo")) || bytes.Contains(cache, []byte("RAWDATA")) {
		t.Fatal("cache must be encrypted and must not contain plaintext")
	}
	media, err := os.ReadFile(filepath.Join(dir, "media.json"))
	if err != nil || !security.IsEncrypted(media) || bytes.Contains(media, []byte("RAWDATA")) {
		t.Fatalf("media.json must be encrypted separately, err=%v", err)
	}
	key, err := os.ReadFile(filepath.Join(dir, "cache.key"))
	if err != nil || len(key) != 32 {
		t.Fatalf("cache.key missing or wrong length, err=%v", err)
	}
	for _, p := range []string{path, filepath.Join(dir, "media.json"), filepath.Join(dir, "cache.key")} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s permissions = %o, want 600", p, info.Mode().Perm())
		}
	}

	reloaded := NewStore(path)
	reloaded.Load()
	if err := reloaded.LoadError(); err != nil {
		t.Fatalf("load error: %v", err)
	}
	chat := reloaded.GetChat(jid)
	if chat == nil || len(chat.Messages) != 1 || chat.Messages[0].Raw != "RAWDATA" {
		t.Fatalf("cache not restored: %+v", chat)
	}
}

func TestPlaintextCacheMigratesWithoutLosingData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	legacy := `{"chats":[{"id":"628111@s.whatsapp.net","name":"Budi","messages":[{"id":"1","ts":1000,"text":"halo lama"}]}],"contacts":{"628111@s.whatsapp.net":"Budi"},"aliases":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	s.Load()
	if err := s.LoadError(); err != nil {
		t.Fatalf("load error: %v", err)
	}
	chat := s.GetChat("628111@s.whatsapp.net")
	if chat == nil || len(chat.Messages) != 1 || chat.Messages[0].Text != "halo lama" {
		t.Fatalf("legacy data lost: %+v", chat)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !security.IsEncrypted(data) || bytes.Contains(data, []byte("halo lama")) {
		t.Fatal("legacy cache was not migrated in place")
	}
}

func TestMissingKeyPreservesEncryptedCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	s := NewStore(path)
	s.AddMessage("628111@s.whatsapp.net", Msg{ID: "1", Text: "penting"})
	s.Save()
	before, _ := os.ReadFile(path)
	if err := os.Remove(filepath.Join(dir, "cache.key")); err != nil {
		t.Fatal(err)
	}
	broken := NewStore(path)
	broken.Load()
	if broken.LoadError() == nil {
		t.Fatal("expected load error when key is missing")
	}
	broken.AddMessage("628111@s.whatsapp.net", Msg{ID: "2", Text: "baru"})
	broken.Save()
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("cache must not be overwritten when the key is missing")
	}
}

func TestInvalidKeyPreservesEncryptedCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	s := NewStore(path)
	s.AddMessage("628111@s.whatsapp.net", Msg{ID: "1", Text: "penting"})
	s.Save()
	before, _ := os.ReadFile(path)
	if err := os.WriteFile(filepath.Join(dir, "cache.key"), bytes.Repeat([]byte{3}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := NewStore(path)
	broken.Load()
	if broken.LoadError() == nil {
		t.Fatal("expected decrypt error with wrong key")
	}
	broken.Save()
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("cache must not be overwritten with a wrong key")
	}
}

func TestCorruptCacheIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	original := []byte("not-json")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	s.Load()
	if s.LoadError() == nil {
		t.Fatal("expected load error for corrupt cache")
	}
	s.AddMessage("628111@s.whatsapp.net", Msg{ID: "1", Text: "baru"})
	s.Save()
	after, _ := os.ReadFile(path)
	if !bytes.Equal(original, after) {
		t.Fatal("corrupt cache should stay untouched")
	}
}

func TestOldCacheSchemaFieldsRemainCompatible(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	legacy := `{"chats":[{"id":"628111@s.whatsapp.net","name":"Budi","unread":2,"timestamp":3000,"messages":[{"id":"m1","fromMe":false,"sender":"628111@s.whatsapp.net","name":"Budi","ts":3000,"text":"halo","thumb":"TH","replyTo":"m0","replyText":"pagi","reactions":{"628111@s.whatsapp.net":"👍"},"status":"sent","edited":true,"mediaPath":"media/foto.jpg"}]}],"contacts":{"628111@s.whatsapp.net":"Budi"},"aliases":{},"statuses":[{"id":"s1","sender":"628111@s.whatsapp.net","name":"Budi","ts":3000,"text":"story","expiresAt":9999999999999}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path)
	s.Load()
	if err := s.LoadError(); err != nil {
		t.Fatalf("old schema failed to load: %v", err)
	}
	chat := s.GetChat("628111@s.whatsapp.net")
	if chat == nil || len(chat.Messages) != 1 {
		t.Fatalf("chat missing: %+v", chat)
	}
	m := chat.Messages[0]
	if m.Thumb != "TH" || m.ReplyTo != "m0" || m.Reactions["628111@s.whatsapp.net"] != "👍" || !m.Edited || m.MediaPath != "media/foto.jpg" {
		t.Fatalf("message fields changed: %+v", m)
	}
	if got := s.Statuses(); len(got) != 1 || got[0].Text != "story" {
		t.Fatalf("statuses changed: %+v", got)
	}
}
