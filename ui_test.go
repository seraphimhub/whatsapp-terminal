package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wa/internal/util"

	"wa/internal/storage"
)

func TestWrapText(t *testing.T) {
	lines := wrapText("hello world ini pesan yang cukup panjang untuk dibungkus beberapa baris", 20)
	if len(lines) < 2 {
		t.Fatalf("expected multiple lines, got %v", lines)
	}
	for _, l := range lines {
		if util.RuneLen(l) > 20 {
			t.Fatalf("line too long: %q", l)
		}
	}
}

func TestViewRendersChatList(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	store.UpsertChat(jid, "", 0, 1000)
	store.SetContact(jid, "Budi")
	store.AddMessage(jid, storage.Msg{ID: "1", TS: 2000, Text: "halo bro"})

	m := newModel()
	m.width, m.height, m.ready = 100, 30, true
	out := m.View()
	if !strings.Contains(out, "Budi") {
		t.Fatalf("chat name missing from view:\n%s", out)
	}
	if !strings.Contains(out, "halo bro") {
		t.Fatalf("preview missing from view:\n%s", out)
	}
}

func TestFilterChats(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	budi := "628111222333@s.whatsapp.net"
	ani := "628444555666@s.whatsapp.net"
	store.SetContact(budi, "Budi")
	store.SetContact(ani, "Ani")
	store.AddMessage(budi, storage.Msg{ID: "1", TS: 2000, Text: "halo bro"})
	store.AddMessage(ani, storage.Msg{ID: "2", TS: 3000, Text: "rapat jam lima"})
	rows := store.Rows()
	if got := len(filterChats(rows, "budi")); got != 1 {
		t.Fatalf("expected 1 match by name, got %d", got)
	}
	if got := filterChats(rows, "rapat"); len(got) != 1 || got[0].ID != ani {
		t.Fatalf("expected match by message text, got %v", got)
	}
	if got := filterChats(rows, "zzz"); len(got) != 0 {
		t.Fatalf("expected no match, got %d", len(got))
	}
}

func TestTotalUnreadAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	store = storage.NewStore(path)
	jid := "628111222333@s.whatsapp.net"
	store.IncUnread(jid)
	store.IncUnread(jid)
	if got := store.TotalUnread(); got != 2 {
		t.Fatalf("expected 2 unread, got %d", got)
	}
	store.Save()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file should not remain, err=%v", err)
	}
}

func TestNameResolution(t *testing.T) {
	store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	lid := "130305549713624@lid"
	if got := store.NameFor(lid); got != "130305549713624" {
		t.Fatalf("unexpected fallback: %q", got)
	}
	store.SetAlias(lid, "628123456789@s.whatsapp.net")
	if got := store.NameFor(lid); got != "+628123456789" {
		t.Fatalf("alias not used: %q", got)
	}
	store.SetContact(lid, "Budi")
	if got := store.NameFor(lid); got != "Budi" {
		t.Fatalf("contact name should win: %q", got)
	}
}
