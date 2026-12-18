package storage

import (
	"sort"
	"time"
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

func StatusExpiry(ts int64) int64 {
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
		st.ExpiresAt = StatusExpiry(st.TS)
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
