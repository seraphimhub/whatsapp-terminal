package storage

import (
	"sort"
	"strings"
)

// ContactInfo is a row in the contact/group manager.
type ContactInfo struct {
	JID     string
	Name    string
	IsGroup bool
	Count   int // messages for groups, 0 for contacts
}

// Contacts returns direct contacts sorted by display name, including contacts
// seen in chats and history sync.
func (s *Store) Contacts() []ContactInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]ContactInfo{}
	for jid, name := range s.contacts {
		if !strings.HasSuffix(jid, "@s.whatsapp.net") && !strings.HasSuffix(jid, "@lid") {
			continue
		}
		seen[jid] = ContactInfo{JID: jid, Name: name}
	}
	for jid, c := range s.chats {
		if strings.HasSuffix(jid, "@g.us") || !IsSupportedJID(jid) {
			continue
		}
		name := c.Name
		if name == "" {
			name = s.contacts[jid]
		}
		if name == "" {
			continue
		}
		seen[jid] = ContactInfo{JID: jid, Name: name}
	}
	out := make([]ContactInfo, 0, len(seen))
	for _, c := range seen {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// Groups returns group chats sorted by name.
func (s *Store) Groups() []ContactInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ContactInfo
	for jid, c := range s.chats {
		if !strings.HasSuffix(jid, "@g.us") {
			continue
		}
		name := c.Name
		if name == "" {
			name = fallbackName(jid)
		}
		out = append(out, ContactInfo{JID: jid, Name: name, IsGroup: true, Count: len(c.Messages)})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// GroupMembers returns unique sender names in a group chat.
func (s *Store) GroupMembers(jid string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[jid]
	if c == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range c.Messages {
		name := m.Name
		if name == "" {
			name = s.contacts[m.Sender]
		}
		if name == "" || seen[name] || m.FromMe {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// messageKind classifies a message for search filters.
func messageKind(m Msg) string {
	if info, ok := DescribeMedia(m.Text); ok {
		return info.Kind
	}
	return "text"
}

// SearchFilter narrows a message search. Zero values mean "no filter".
type SearchFilter struct {
	Query  string
	Kind   string // "", "text", "gambar", "video", "audio", "dokumen", "stiker"
	Since  int64  // unix milliseconds, inclusive
	Until  int64  // unix milliseconds, inclusive
	ChatID string
	Offset int
	Limit  int
}

// SearchHit is one matching message.
type SearchHit struct {
	ChatID   string
	ChatName string
	Msg      Msg
}

func (f SearchFilter) match(m Msg) bool {
	if f.Kind != "" && messageKind(m) != f.Kind {
		return false
	}
	if f.Since > 0 && m.TS < f.Since {
		return false
	}
	if f.Until > 0 && m.TS > f.Until {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(m.Text), q) {
		return true
	}
	if strings.Contains(strings.ToLower(MessageDisplayText(m)), q) {
		return true
	}
	if strings.Contains(strings.ToLower(m.Name), q) {
		return true
	}
	return false
}

// SearchMessages searches cached chats. Results are newest first and paginated.
func (s *Store) SearchMessages(f SearchFilter) (hits []SearchHit, total int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for chatID, c := range s.chats {
		if f.ChatID != "" && chatID != f.ChatID {
			continue
		}
		chatName := c.Name
		if chatName == "" {
			chatName = s.contacts[chatID]
		}
		if chatName == "" {
			chatName = fallbackName(chatID)
		}
		for _, m := range c.Messages {
			if !f.match(m) {
				continue
			}
			hits = append(hits, SearchHit{ChatID: chatID, ChatName: chatName, Msg: m})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Msg.TS != hits[j].Msg.TS {
			return hits[i].Msg.TS > hits[j].Msg.TS
		}
		return hits[i].Msg.ID < hits[j].Msg.ID
	})
	total = len(hits)
	if f.Offset > 0 {
		if f.Offset >= len(hits) {
			return nil, total
		}
		hits = hits[f.Offset:]
	}
	if f.Limit > 0 && len(hits) > f.Limit {
		hits = hits[:f.Limit]
	}
	return hits, total
}

// EditMessage updates the cached text after a successful edit.
func (s *Store) EditMessage(chatID, msgID, text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[chatID]
	if c == nil {
		return false
	}
	for i := range c.Messages {
		m := &c.Messages[i]
		if m.ID == msgID && !m.FromMe {
			return false
		}
		if m.ID != msgID {
			continue
		}
		if _, isMedia := DescribeMedia(m.Text); isMedia {
			return false
		}
		m.Text = text
		m.Edited = true
		s.dirty = true
		return true
	}
	return false
}

// SetMediaPathByID records the saved original media file for a message.
func (s *Store) SetMediaPathByID(msgID, path string) bool {
	if msgID == "" || path == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.chats {
		for i := range c.Messages {
			if c.Messages[i].ID == msgID {
				if c.Messages[i].MediaPath == path {
					return false
				}
				c.Messages[i].MediaPath = path
				s.dirty = true
				return true
			}
		}
	}
	return false
}

// DeleteMessage removes a message from the cache after a successful revoke.
func (s *Store) DeleteMessage(chatID, msgID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chats[chatID]
	if c == nil {
		return false
	}
	for i := range c.Messages {
		if c.Messages[i].ID == msgID {
			c.Messages = append(c.Messages[:i], c.Messages[i+1:]...)
			s.dirty = true
			return true
		}
	}
	return false
}
