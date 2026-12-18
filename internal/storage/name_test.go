package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTotalUnreadAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	st := NewStore(path)
	jid := "628111222333@s.whatsapp.net"
	st.IncUnread(jid)
	st.IncUnread(jid)
	if got := st.TotalUnread(); got != 2 {
		t.Fatalf("expected 2 unread, got %d", got)
	}
	st.Save()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file should not remain, err=%v", err)
	}
}

func TestNameResolution(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	lid := "130305549713624@lid"
	if got := st.NameFor(lid); got != "130305549713624" {
		t.Fatalf("unexpected fallback: %q", got)
	}
	st.SetAlias(lid, "628123456789@s.whatsapp.net")
	if got := st.NameFor(lid); got != "+628123456789" {
		t.Fatalf("alias not used: %q", got)
	}
	st.SetContact(lid, "Budi")
	if got := st.NameFor(lid); got != "Budi" {
		t.Fatalf("contact name should win: %q", got)
	}
}
