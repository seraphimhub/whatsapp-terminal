package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestStoryViewerFlow(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	e.online = false
	m := newModel()
	m.width, m.height, m.ready = 110, 34, true
	if len(m.stories) == 0 {
		t.Fatal("demo store should have statuses")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = next.(model)
	if !m.storiesOpen {
		t.Fatal("story viewer did not open")
	}
	view := m.View()
	if !strings.Contains(view, "Status / Story") || !strings.Contains(view, "▀") {
		t.Fatalf("story view missing title or inline image:\n%s", view)
	}
	first := m.stories[0].ID
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(model)
	if m.storyIdx != 1 || m.stories[m.storyIdx].ID == first {
		t.Fatalf("story did not advance: idx=%d", m.storyIdx)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.storiesOpen {
		t.Fatal("esc should close the story viewer")
	}
}

func TestChatListShowsStoryCountBadge(t *testing.T) {
	e := setupUI(t)
	e.store = NewDemoStore()
	e.online = true
	m := newModel()
	m.width, m.height, m.ready = 110, 34, true
	m.status = ""
	view := m.View()
	if !strings.Contains(view, "story") {
		t.Fatalf("story badge missing from top bar:\n%s", view)
	}
	if !strings.Contains(view, "online") {
		t.Fatalf("online indicator missing:\n%s", view)
	}
}
