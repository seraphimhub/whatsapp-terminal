package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxMessages = 100

type Msg struct {
	ID        string            `json:"id"`
	FromMe    bool              `json:"fromMe"`
	Sender    string            `json:"sender"`
	Name      string            `json:"name"`
	TS        int64             `json:"ts"`
	Text      string            `json:"text"`
	Raw       string            `json:"raw,omitempty"`
	Thumb     string            `json:"thumb,omitempty"`
	ReplyTo   string            `json:"replyTo,omitempty"`
	ReplyText string            `json:"replyText,omitempty"`
	Reactions map[string]string `json:"reactions,omitempty"`
	Status    string            `json:"status,omitempty"`
}

type Chat struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unread    int    `json:"unread"`
	Timestamp int64  `json:"timestamp"`
	Messages  []Msg  `json:"messages"`
}

type Store struct {
	mu       sync.Mutex
	path     string
	chats    map[string]*Chat
	contacts map[string]string
	aliases  map[string]string
	dirty    bool
}

func NewStore(path string) *Store {
	return &Store{
		path:     path,
		chats:    map[string]*Chat{},
		contacts: map[string]string{},
		aliases:  map[string]string{},
	}
}

func (s *Store) Load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var raw struct {
		Chats    []*Chat           `json:"chats"`
		Contacts map[string]string `json:"contacts"`
		Aliases  map[string]string `json:"aliases"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range raw.Chats {
		if c != nil && c.ID != "" {
			s.chats[c.ID] = c
		}
	}
	for k, v := range raw.Contacts {
		s.contacts[k] = v
	}
	for k, v := range raw.Aliases {
		s.aliases[k] = v
	}
	var media map[string]string
	if mdata, err := os.ReadFile(s.mediaPath()); err == nil {
		if json.Unmarshal(mdata, &media) == nil {
			for key, rawMsg := range media {
				chatID, msgID, ok := strings.Cut(key, "/")
				if !ok {
					continue
				}
				c := s.chats[chatID]
				if c == nil {
					continue
				}
				for i := range c.Messages {
					if c.Messages[i].ID == msgID && c.Messages[i].Raw == "" {
						c.Messages[i].Raw = rawMsg
					}
				}
			}
		}
	}
}

func (s *Store) mediaPath() string {
	return filepath.Join(filepath.Dir(s.path), "media.json")
}

func (s *Store) SaveLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	for range ticker.C {
		s.Save()
	}
}

func (s *Store) Save() {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	s.dirty = false
	chats := make([]*Chat, 0, len(s.chats))
	media := map[string]string{}
	for _, c := range s.chats {
		copyChat := *c
		if len(copyChat.Messages) > maxMessages {
			copyChat.Messages = copyChat.Messages[len(copyChat.Messages)-maxMessages:]
		}
		msgs := make([]Msg, len(copyChat.Messages))
		for i, msg := range copyChat.Messages {
			if msg.Raw != "" {
				media[c.ID+"/"+msg.ID] = msg.Raw
				msg.Raw = ""
			}
			if len(msg.Reactions) > 0 {
				r := make(map[string]string, len(msg.Reactions))
				for k, v := range msg.Reactions {
					r[k] = v
				}
				msg.Reactions = r
			}
			msgs[i] = msg
		}
		copyChat.Messages = msgs
		chats = append(chats, &copyChat)
	}
	contacts := make(map[string]string, len(s.contacts))
	for k, v := range s.contacts {
		contacts[k] = v
	}
	aliases := make(map[string]string, len(s.aliases))
	for k, v := range s.aliases {
		aliases[k] = v
	}
	s.mu.Unlock()
	data, err := json.Marshal(struct {
		Chats    []*Chat           `json:"chats"`
		Contacts map[string]string `json:"contacts"`
		Aliases  map[string]string `json:"aliases"`
	}{chats, contacts, aliases})
	if err != nil {
		s.markDirty()
		return
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		s.markDirty()
		return
	}
	if mdata, err := json.Marshal(media); err == nil {
		if err := writeFileAtomic(s.mediaPath(), mdata); err != nil {
			s.markDirty()
		}
	}
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) markDirty() {
	s.mu.Lock()
	s.dirty = true
	s.mu.Unlock()
}

func (s *Store) chatLocked(jid string) *Chat {
	c := s.chats[jid]
	if c == nil {
		c = &Chat{ID: jid}
		s.chats[jid] = c
	}
	return c
}

func (s *Store) UpsertChat(jid, name string, unread int, ts int64) {
	if !isSupportedJID(jid) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chatLocked(jid)
	if name != "" && !looksLikeID(name, jid) {
		c.Name = name
	}
	if unread >= 0 {
		c.Unread = unread
	}
	if ts > c.Timestamp {
		c.Timestamp = ts
	}
	s.dirty = true
}

func (s *Store) SetContact(jid, name string) {
	if jid == "" || name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.contacts[jid] == name {
		return
	}
	s.contacts[jid] = name
	s.dirty = true
}

func (s *Store) SetAlias(lid, pn string) {
	if lid == "" || pn == "" || lid == pn {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.aliases[lid] == pn {
		return
	}
	s.aliases[lid] = pn
	s.dirty = true
}

func (s *Store) HasAlias(jid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aliases[jid] != ""
}

func (s *Store) AddMessage(jid string, m Msg) bool {
	if !isSupportedJID(jid) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chatLocked(jid)
	for i, old := range c.Messages {
		if old.ID == m.ID && old.FromMe == m.FromMe {
			if old.Thumb == "" && m.Thumb != "" {
				c.Messages[i].Thumb = m.Thumb
				if old.Raw == "" && m.Raw != "" {
					c.Messages[i].Raw = m.Raw
				}
				s.dirty = true
			}
			return false
		}
	}
	c.Messages = append(c.Messages, m)
	if len(c.Messages) > maxMessages {
		c.Messages = c.Messages[len(c.Messages)-maxMessages:]
	}
	if m.TS > c.Timestamp {
		c.Timestamp = m.TS
	}
	s.dirty = true
	return true
}

func (s *Store) IncUnread(jid string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chatLocked(jid)
	c.Unread++
	s.dirty = true
	return c.Unread
}

func (s *Store) ResetUnread(jid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.chats[jid]; c != nil && c.Unread != 0 {
		c.Unread = 0
		s.dirty = true
	}
}

func (s *Store) NameFor(jid string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.chats[jid]; c != nil && c.Name != "" {
		return c.Name
	}
	if n := s.contacts[jid]; n != "" {
		return n
	}
	if pn := s.aliases[jid]; pn != "" {
		if n := s.contacts[pn]; n != "" {
			return n
		}
		if c := s.chats[pn]; c != nil && c.Name != "" {
			return c.Name
		}
		return prettyPhone(pn)
	}
	return fallbackName(jid)
}

func (s *Store) GetChat(jid string) *Chat {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[jid]
	if c == nil {
		return nil
	}
	copyChat := *c
	copyChat.Messages = make([]Msg, len(c.Messages))
	for i, msg := range c.Messages {
		if len(msg.Reactions) > 0 {
			r := make(map[string]string, len(msg.Reactions))
			for k, v := range msg.Reactions {
				r[k] = v
			}
			msg.Reactions = r
		}
		copyChat.Messages[i] = msg
	}
	return &copyChat
}

func (s *Store) SetReaction(chatID, msgID, sender, emoji string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[chatID]
	if c == nil {
		return false
	}
	for i := range c.Messages {
		m := &c.Messages[i]
		if m.ID != msgID {
			continue
		}
		if emoji == "" {
			if _, ok := m.Reactions[sender]; !ok {
				return false
			}
			delete(m.Reactions, sender)
			s.dirty = true
			return true
		}
		if m.Reactions == nil {
			m.Reactions = map[string]string{}
		}
		if m.Reactions[sender] == emoji {
			return false
		}
		m.Reactions[sender] = emoji
		s.dirty = true
		return true
	}
	return false
}

func (s *Store) UpdateStatus(chatID string, ids []string, status string) bool {
	if len(ids) == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[chatID]
	if c == nil {
		return false
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	changed := false
	for i := range c.Messages {
		m := &c.Messages[i]
		if !m.FromMe || !set[m.ID] {
			continue
		}
		if statusRank(status) > statusRank(m.Status) {
			m.Status = status
			changed = true
		}
	}
	if changed {
		s.dirty = true
	}
	return changed
}

func statusRank(status string) int {
	switch status {
	case "sent":
		return 1
	case "delivered":
		return 2
	case "read":
		return 3
	}
	return 0
}

func (s *Store) TotalUnread() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, c := range s.chats {
		total += c.Unread
	}
	return total
}

func (s *Store) Rows() []*Chat {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := make([]*Chat, 0, len(s.chats))
	for _, c := range s.chats {
		if len(c.Messages) == 0 && c.Timestamp == 0 && c.Unread == 0 && c.Name == "" {
			continue
		}
		copyChat := *c
		rows = append(rows, &copyChat)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp > rows[j].Timestamp })
	return rows
}

func isSupportedJID(jid string) bool {
	return strings.HasSuffix(jid, "@s.whatsapp.net") ||
		strings.HasSuffix(jid, "@g.us") ||
		strings.HasSuffix(jid, "@lid")
}

func looksLikeID(name, jid string) bool {
	user, _, _ := strings.Cut(jid, "@")
	if name == user {
		return true
	}
	digits := onlyDigits(name)
	return digits == name && len(digits) >= 6
}

func prettyPhone(jid string) string {
	user, _, _ := strings.Cut(jid, "@")
	return "+" + user
}

func fallbackName(jid string) string {
	user, server, _ := strings.Cut(jid, "@")
	switch server {
	case "g.us":
		return "Grup " + user
	case "s.whatsapp.net":
		return "+" + user
	}
	return user
}
