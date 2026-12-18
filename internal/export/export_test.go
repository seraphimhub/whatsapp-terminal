package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wa/internal/storage"
)

func TestExportChatOnlySelected(t *testing.T) {
	oldWD, _ := os.Getwd()
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	st := storage.NewStore(filepath.Join(dir, "cache.json"))
	budi := "628111@s.whatsapp.net"
	ani := "628222@s.whatsapp.net"
	st.SetContact(budi, "Budi")
	st.SetContact(ani, "Ani")
	st.AddMessage(budi, storage.Msg{ID: "m1", Sender: budi, Name: "Budi", TS: 1700000000000, Text: "halo budi"})
	st.AddMessage(budi, storage.Msg{ID: "m2", FromMe: true, TS: 1700000001000, Text: "[gambar] foto", Thumb: "x"})
	st.AddMessage(ani, storage.Msg{ID: "m3", Sender: ani, Name: "Ani", TS: 1700000002000, Text: "rahasia ani"})

	txt, js, err := ExportChat(st, budi, "exports")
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
