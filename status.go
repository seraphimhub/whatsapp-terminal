package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wa/internal/util"
)

// Status is a WhatsApp status (story) update captured from the
// status@broadcast chat. Statuses expire after 24 hours.
type Status struct {
	ID        string `json:"id"`
	Sender    string `json:"sender"`
	Name      string `json:"name"`
	TS        int64  `json:"ts"`
	Text      string `json:"text"`
	Thumb     string `json:"thumb,omitempty"`
	Raw       string `json:"raw,omitempty"`
	ExpiresAt int64  `json:"expiresAt"`
}

const (
	statusTTL      = 24 * time.Hour
	maxStatuses    = 100
	statusBroadJID = "status@broadcast"
)

func statusExpiry(ts int64) int64 {
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}
	return time.UnixMilli(ts).Add(statusTTL).UnixMilli()
}

// AddStatus stores or refreshes a status. It returns true when the stored
// data changed.
func (s *Store) AddStatus(st Status) bool {
	if st.ID == "" || st.Sender == "" {
		return false
	}
	if st.TS <= 0 {
		st.TS = time.Now().UnixMilli()
	}
	if st.ExpiresAt == 0 {
		st.ExpiresAt = statusExpiry(st.TS)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.statuses == nil {
		s.statuses = map[string]*Status{}
	}
	key := st.Sender + "/" + st.ID
	if old, ok := s.statuses[key]; ok {
		changed := false
		if old.Name == "" && st.Name != "" {
			old.Name = st.Name
			changed = true
		}
		if old.Thumb == "" && st.Thumb != "" {
			old.Thumb = st.Thumb
			changed = true
		}
		if old.Raw == "" && st.Raw != "" {
			old.Raw = st.Raw
			changed = true
		}
		if old.Text == "" && st.Text != "" {
			old.Text = st.Text
			changed = true
		}
		if changed {
			s.dirty = true
		}
		return changed
	}
	copySt := st
	s.statuses[key] = &copySt
	s.dirty = true
	return true
}

// Statuses returns unexpired statuses, newest first. Sender order is grouped
// by the most recent status so the viewer can step through a person's story.
func (s *Store) Statuses() []*Status {
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Status, 0, len(s.statuses))
	for _, st := range s.statuses {
		if st.ExpiresAt > 0 && st.ExpiresAt <= now {
			if !s.readOnly {
				delete(s.statuses, st.Sender+"/"+st.ID)
				s.dirty = true
			}
			continue
		}
		cp := *st
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TS != out[j].TS {
			return out[i].TS > out[j].TS
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) StatusCount() int {
	return len(s.Statuses())
}

// StatusMsg builds a Msg view of a status so the existing download and
// preview code can work with status media.
func statusAsMsg(st *Status) Msg {
	return Msg{
		ID:     st.ID,
		Sender: st.Sender,
		Name:   st.Name,
		TS:     st.TS,
		Text:   st.Text,
		Raw:    st.Raw,
		Thumb:  st.Thumb,
	}
}

// ExportChat writes one conversation to exports/ as TXT and JSON. It only
// includes the selected chat, never other chats or account data.
func ExportChat(chatJID, dir string) (txtPath, jsonPath string, err error) {
	chat := store.GetChat(chatJID)
	if chat == nil {
		return "", "", fmt.Errorf("chat tidak ditemukan")
	}
	if dir == "" {
		dir = "exports"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("gagal membuat folder export: %w", err)
	}
	name := store.NameFor(chatJID)
	base := sanitizeFilePart(name)
	if base == "" {
		base = "chat"
	}
	stamp := time.Now().Format("20060102-150405")
	base = stamp + "_" + base

	type exportMsg struct {
		ID        string            `json:"id"`
		Timestamp int64             `json:"timestamp"`
		Time      string            `json:"time"`
		FromMe    bool              `json:"fromMe"`
		Sender    string            `json:"sender"`
		Name      string            `json:"name"`
		Type      string            `json:"type"`
		Text      string            `json:"text"`
		Media     string            `json:"media,omitempty"`
		ReplyTo   string            `json:"replyTo,omitempty"`
		ReplyText string            `json:"replyText,omitempty"`
		Reactions map[string]string `json:"reactions,omitempty"`
		Status    string            `json:"status,omitempty"`
	}
	payload := struct {
		ChatID      string      `json:"chatId"`
		ChatName    string      `json:"chatName"`
		ExportedAt  string      `json:"exportedAt"`
		MessageList []exportMsg `json:"messages"`
	}{
		ChatID:      chatJID,
		ChatName:    name,
		ExportedAt:  time.Now().Format(time.RFC3339),
		MessageList: make([]exportMsg, 0, len(chat.Messages)),
	}

	var txt strings.Builder
	fmt.Fprintf(&txt, "Chat: %s\nID: %s\nDiekspor: %s\n\n", name, chatJID, time.Now().Format("2006-01-02 15:04:05"))
	for _, m := range chat.Messages {
		t := time.UnixMilli(m.TS).Format("2006-01-02 15:04:05")
		who := m.Name
		if who == "" {
			who = m.Sender
		}
		if m.FromMe {
			who = "kamu"
		}
		kind, media := exportMediaInfo(m)
		text := messageDisplayText(m)
		fmt.Fprintf(&txt, "[%s] %s: %s\n", t, who, text)
		if m.ReplyText != "" {
			fmt.Fprintf(&txt, "    balas: %s\n", m.ReplyText)
		}
		for _, e := range m.Reactions {
			if e != "" {
				fmt.Fprintf(&txt, "    reaksi: %s\n", e)
			}
			break
		}
		payload.MessageList = append(payload.MessageList, exportMsg{
			ID:        m.ID,
			Timestamp: m.TS,
			Time:      t,
			FromMe:    m.FromMe,
			Sender:    m.Sender,
			Name:      who,
			Type:      kind,
			Text:      text,
			Media:     media,
			ReplyTo:   m.ReplyTo,
			ReplyText: m.ReplyText,
			Reactions: m.Reactions,
			Status:    m.Status,
		})
	}

	txtPath = filepath.Join(dir, base+".txt")
	jsonPath = filepath.Join(dir, base+".json")
	if err := util.WriteFileAtomic(txtPath, []byte(txt.String())); err != nil {
		return "", "", err
	}
	jb, err := marshalIndentJSON(payload)
	if err != nil {
		return "", "", err
	}
	if err := util.WriteFileAtomic(jsonPath, jb); err != nil {
		return "", "", err
	}
	return txtPath, jsonPath, nil
}

func exportMediaInfo(m Msg) (kind, media string) {
	if info, ok := describeMedia(m.Text); ok {
		label := m.Thumb
		if m.Raw != "" {
			label = "tersedia"
		}
		if label != "" {
			media = "media"
		}
		return info.kind, media
	}
	return "text", ""
}

func marshalIndentJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
