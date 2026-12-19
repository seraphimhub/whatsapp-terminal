package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wa/internal/security"
)

func TestSaveSplitsMediaAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	st := NewStore(path)
	jid := "628111222333@s.whatsapp.net"
	st.SetContact(jid, "Budi")
	st.AddMessage(jid, Msg{ID: "m1", FromMe: true, TS: 2000, Text: "[gambar]", Raw: "RAWDATA", Status: "sent"})
	st.Save()

	cache, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cache missing: %v", err)
	}
	if strings.Contains(string(cache), "RAWDATA") || strings.Contains(string(cache), "[gambar]") {
		t.Fatal("cache must be encrypted and must not contain plaintext media or text")
	}
	if !security.IsEncrypted(cache) {
		t.Fatal("cache should use the encrypted format")
	}
	media, err := os.ReadFile(filepath.Join(dir, "media.json"))
	if err != nil || strings.Contains(string(media), "RAWDATA") || !security.IsEncrypted(media) {
		t.Fatalf("media.json should be encrypted, err=%v", err)
	}

	reloaded := NewStore(path)
	reloaded.Load()
	chat := reloaded.GetChat(jid)
	if chat == nil || len(chat.Messages) != 1 || chat.Messages[0].Raw != "RAWDATA" {
		t.Fatalf("raw media not restored: %+v", chat)
	}
}

func TestUpdateStatusAndReaction(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	jid := "628111222333@s.whatsapp.net"
	st.AddMessage(jid, Msg{ID: "m1", FromMe: true, TS: 1000, Text: "halo", Status: "sent"})

	if !st.UpdateStatus(jid, []string{"m1"}, "delivered") {
		t.Fatal("expected status change to delivered")
	}
	if st.UpdateStatus(jid, []string{"m1"}, "sent") {
		t.Fatal("status should not downgrade")
	}
	if !st.UpdateStatus(jid, []string{"m1"}, "read") {
		t.Fatal("expected status change to read")
	}
	chat := st.GetChat(jid)
	if chat.Messages[0].Status != "read" {
		t.Fatalf("unexpected status: %q", chat.Messages[0].Status)
	}

	if !st.SetReaction(jid, "m1", "628999@s.whatsapp.net", "👍") {
		t.Fatal("expected reaction to be added")
	}
	if st.SetReaction(jid, "m1", "628999@s.whatsapp.net", "👍") {
		t.Fatal("same reaction should not count as change")
	}
	chat = st.GetChat(jid)
	if chat.Messages[0].Reactions["628999@s.whatsapp.net"] != "👍" {
		t.Fatalf("reaction missing: %+v", chat.Messages[0].Reactions)
	}
	if !st.SetReaction(jid, "m1", "628999@s.whatsapp.net", "") {
		t.Fatal("expected reaction removal")
	}
}

func TestSaveLoopStopsOnCancel(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "cache.json"))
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

func TestStatusStoreExpiryAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(filepath.Join(dir, "cache.json"))
	now := time.Now().UnixMilli()
	if !s.AddStatus(Status{ID: "s1", Sender: "628111@s.whatsapp.net", Name: "Budi", TS: now, Text: "[gambar] senja", Thumb: "TH", Raw: "RAW"}) {
		t.Fatal("expected new status")
	}
	if s.AddStatus(Status{ID: "s1", Sender: "628111@s.whatsapp.net", Name: "Budi", TS: now, Text: "[gambar] senja", Thumb: "TH", Raw: "RAW"}) {
		t.Fatal("duplicate status should not count as change")
	}
	s.AddStatus(Status{ID: "old", Sender: "628222@s.whatsapp.net", Name: "Lama", TS: now - int64(25*time.Hour/time.Millisecond), Text: "kedaluwarsa"})
	list := s.Statuses()
	if len(list) != 1 || list[0].ID != "s1" {
		t.Fatalf("expected 1 unexpired status, got %d", len(list))
	}
	s.Save()
	reloaded := NewStore(filepath.Join(dir, "cache.json"))
	reloaded.Load()
	got := reloaded.Statuses()
	if len(got) != 1 || got[0].Raw != "RAW" || got[0].Thumb != "TH" {
		t.Fatalf("status not persisted: %+v", got)
	}
}

func TestStatusCacheKeepsAtMostMaxStatuses(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	now := time.Now().UnixMilli()
	const total = maxStatuses + 5
	for i := 0; i < total; i++ {
		s.AddStatus(Status{ID: fmt.Sprintf("s%03d", i), Sender: "628111@s.whatsapp.net", TS: now - int64(total-i)*1000, Text: fmt.Sprintf("status %d", i)})
	}
	got := s.Statuses()
	if len(got) != maxStatuses {
		t.Fatalf("expected %d statuses, got %d", maxStatuses, len(got))
	}
	for _, st := range got {
		if st.ID == "s000" || st.ID == "s004" {
			t.Fatalf("oldest status %s should have been dropped", st.ID)
		}
	}
	if got[0].ID != fmt.Sprintf("s%03d", total-1) {
		t.Fatalf("newest status should be first, got %s", got[0].ID)
	}
}

func TestSearchMessagesFiltersAndPagination(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	chat := "628111@s.whatsapp.net"
	base := time.Now().AddDate(0, 0, -10).UnixMilli()
	for i := 0; i < 12; i++ {
		text := "rapat tim"
		if i%3 == 0 {
			text = "[gambar] rapat foto"
		}
		st.AddMessage(chat, Msg{ID: string(rune('a' + i)), Sender: chat, Name: "Budi", TS: base + int64(i)*1000, Text: text})
	}
	hits, total := st.SearchMessages(SearchFilter{Query: "rapat", Limit: 5})
	if total != 12 || len(hits) != 5 {
		t.Fatalf("pagination wrong: total=%d len=%d", total, len(hits))
	}
	if hits[0].Msg.TS < hits[1].Msg.TS {
		t.Fatal("results should be newest first")
	}
	hits, total = st.SearchMessages(SearchFilter{Query: "rapat", Kind: "gambar"})
	if total != 4 || len(hits) != 4 {
		t.Fatalf("kind filter wrong: total=%d", total)
	}
	hits, total = st.SearchMessages(SearchFilter{Query: "rapat", Since: time.Now().AddDate(0, 0, -2).UnixMilli()})
	if total != 0 {
		t.Fatalf("date filter wrong: %d", total)
	}
	hits, total = st.SearchMessages(SearchFilter{Query: "rapat", Offset: 10, Limit: 5})
	if total != 12 || len(hits) != 2 {
		t.Fatalf("offset wrong: total=%d len=%d", total, len(hits))
	}
}

func TestEditDeleteAndContacts(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	chat := "628111@s.whatsapp.net"
	st.SetContact(chat, "Budi")
	st.AddMessage(chat, Msg{ID: "m1", FromMe: true, Sender: "0@s.whatsapp.net", TS: 1000, Text: "lama"})
	st.AddMessage(chat, Msg{ID: "m2", Sender: chat, Name: "Budi", TS: 2000, Text: "halo"})
	if !st.EditMessage(chat, "m1", "baru") {
		t.Fatal("edit failed")
	}
	if st.EditMessage(chat, "m2", "x") {
		t.Fatal("incoming message should not be editable")
	}
	c := st.GetChat(chat)
	if c.Messages[0].Text != "baru" || !c.Messages[0].Edited {
		t.Fatalf("edit not stored: %+v", c.Messages[0])
	}
	if !st.DeleteMessage(chat, "m2") {
		t.Fatal("delete failed")
	}
	if len(st.GetChat(chat).Messages) != 1 {
		t.Fatal("message not removed")
	}
	contacts := st.Contacts()
	if len(contacts) != 1 || contacts[0].Name != "Budi" {
		t.Fatalf("contacts wrong: %+v", contacts)
	}
	group := "120363000000000001@g.us"
	st.UpsertChat(group, "Grup Kantor", 0, 0)
	st.AddMessage(group, Msg{ID: "g1", Sender: chat, Name: "Budi", TS: 3000, Text: "pagi"})
	groups := st.Groups()
	if len(groups) != 1 || groups[0].Name != "Grup Kantor" {
		t.Fatalf("groups wrong: %+v", groups)
	}
	if members := st.GroupMembers(group); len(members) != 1 || members[0] != "Budi" {
		t.Fatalf("members wrong: %v", members)
	}
}

func TestAddMessageUpdatesRawWhenThumbAlreadyExists(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "cache.json"))
	chat := "628111222333@s.whatsapp.net"
	st.AddMessage(chat, Msg{ID: "m1", Sender: chat, Name: "Budi", TS: 1000, Text: "[gambar]", Thumb: "THUMB-ASLI"})
	st.AddMessage(chat, Msg{ID: "m1", Sender: chat, Name: "Budi", TS: 1000, Text: "[gambar]", Thumb: "THUMB-BARU", Raw: "RAW-BARU"})
	got := st.GetChat(chat)
	if got == nil || len(got.Messages) != 1 {
		t.Fatalf("unexpected chat: %+v", got)
	}
	m := got.Messages[0]
	if m.Raw != "RAW-BARU" {
		t.Fatalf("raw payload not updated when thumb already exists: %q", m.Raw)
	}
	if m.Thumb != "THUMB-ASLI" {
		t.Fatalf("existing thumb must not be overwritten: %q", m.Thumb)
	}
}
