package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWrapText(t *testing.T) {
	lines := wrapText("hello world ini pesan yang cukup panjang untuk dibungkus beberapa baris", 20)
	if len(lines) < 2 {
		t.Fatalf("expected multiple lines, got %v", lines)
	}
	for _, l := range lines {
		if runeLen(l) > 20 {
			t.Fatalf("line too long: %q", l)
		}
	}
}

func TestViewRendersChatList(t *testing.T) {
	store = NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	store.UpsertChat(jid, "", 0, 1000)
	store.SetContact(jid, "Budi")
	store.AddMessage(jid, Msg{ID: "1", TS: 2000, Text: "halo bro"})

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

func TestNameResolution(t *testing.T) {
	store = NewStore(filepath.Join(t.TempDir(), "cache.json"))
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
