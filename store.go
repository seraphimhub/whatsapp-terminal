package main

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxMessages = 100

type Msg struct {
	ID     string `json:"id"`
	FromMe bool   `json:"fromMe"`
	Sender string `json:"sender"`
	Name   string `json:"name"`
	TS     int64  `json:"ts"`
	Text   string `json:"text"`
	Raw    string `json:"raw,omitempty"`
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
	for _, c := range s.chats {
		copyChat := *c
		if len(copyChat.Messages) > maxMessages {
			copyChat.Messages = copyChat.Messages[len(copyChat.Messages)-maxMessages:]
		}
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
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		s.markDirty()
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		s.markDirty()
	}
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
	for _, old := range c.Messages {
		if old.ID == m.ID && old.FromMe == m.FromMe {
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
	copyChat.Messages = append([]Msg(nil), c.Messages...)
	return &copyChat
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
