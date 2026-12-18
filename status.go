package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wa/internal/storage"
	"wa/internal/util"
)

// StatusMsg builds a Msg view of a status so the existing download and
// preview code can work with status media.
func statusAsMsg(st *storage.Status) storage.Msg {
	return storage.Msg{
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

func exportMediaInfo(m storage.Msg) (kind, media string) {
	if info, ok := describeMedia(m.Text); ok {
		label := m.Thumb
		if m.Raw != "" {
			label = "tersedia"
		}
		if label != "" {
			media = "media"
		}
		return info.Kind, media
	}
	return "text", ""
}

func marshalIndentJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
