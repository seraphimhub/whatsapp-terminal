package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"wa/internal/storage"
	"wa/internal/util"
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
	setupUI(t).store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	env.Store().UpsertChat(jid, "", 0, 1000)
	env.Store().SetContact(jid, "Budi")
	env.Store().AddMessage(jid, storage.Msg{ID: "1", TS: 2000, Text: "halo bro"})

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
	setupUI(t).store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	budi := "628111222333@s.whatsapp.net"
	ani := "628444555666@s.whatsapp.net"
	env.Store().SetContact(budi, "Budi")
	env.Store().SetContact(ani, "Ani")
	env.Store().AddMessage(budi, storage.Msg{ID: "1", TS: 2000, Text: "halo bro"})
	env.Store().AddMessage(ani, storage.Msg{ID: "2", TS: 3000, Text: "rapat jam lima"})
	rows := env.Store().Rows()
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
