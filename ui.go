package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"go.mau.fi/whatsmeow/types"
)

type refreshMsg struct{}

type statusMsg struct{ text string }

type focusArea int

const (
	focusList focusArea = iota
	focusInput
)

var (
	styTitle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("35"))
	styDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	stySel    = lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	styName   = lipgloss.NewStyle().Bold(true)
	styUnread = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	styTime   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styMe     = lipgloss.NewStyle().Foreground(lipgloss.Color("35"))
	styOther  = lipgloss.NewStyle().Foreground(lipgloss.Color("36"))
	styHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("236"))
	styStatus = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

type model struct {
	width    int
	height   int
	chats    []*Chat
	cursor   int
	selected string
	focus    focusArea
	input    textinput.Model
	scroll   int
	status   string
	ready    bool
}

func newModel() model {
	ti := textinput.New()
	ti.Placeholder = "ketik pesan..."
	ti.CharLimit = 4096
	m := model{input: ti}
	m.reload()
	return m
}

func (m *model) reload() {
	current := ""
	if m.cursor < len(m.chats) {
		current = m.chats[m.cursor].ID
	}
	m.chats = store.Rows()
	if current != "" {
		for i, c := range m.chats {
			if c.ID == current {
				m.cursor = i
				break
			}
		}
	}
	if m.cursor >= len(m.chats) {
		m.cursor = maxInt(0, len(m.chats)-1)
	}
	if m.selected != "" {
		store.ResetUnread(m.selected)
	}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		listW := m.listWidth()
		m.input.Width = maxInt(10, m.width-listW-8)
		return m, nil
	case refreshMsg:
		m.reload()
		return m, nil
	case statusMsg:
		m.status = msg.text
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.focus == focusList {
			switch key {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.chats)-1 {
					m.cursor++
				}
			case "enter":
				if len(m.chats) > 0 {
					if m.selected != m.chats[m.cursor].ID {
						m.input.Reset()
					}
					m.selected = m.chats[m.cursor].ID
					m.scroll = 0
					m.focus = focusInput
					store.ResetUnread(m.selected)
					return m, m.input.Focus()
				}
			case "tab":
				if m.selected != "" {
					m.focus = focusInput
					return m, m.input.Focus()
				}
			case "q":
				return m, tea.Quit
			}
			return m, nil
		}
		switch key {
		case "esc":
			m.focus = focusList
			m.input.Blur()
			return m, nil
		case "enter":
			text := strings.TrimSpace(m.input.Value())
			if text == "" || m.selected == "" {
				return m, nil
			}
			jid := m.selected
			m.input.Reset()
			return m, func() tea.Msg {
				parsed, err := types.ParseJID(jid)
				if err != nil {
					return statusMsg{text: "jid tidak valid: " + err.Error()}
				}
				if err := sendText(context.Background(), parsed, text); err != nil {
					return statusMsg{text: "gagal kirim: " + err.Error()}
				}
				return refreshMsg{}
			}
		case "pgup":
			m.scroll += 5
			return m, nil
		case "pgdown":
			m.scroll = maxInt(0, m.scroll-5)
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) listWidth() int {
	w := m.width * 2 / 5
	if w < 26 {
		w = 26
	}
	if w > m.width-24 {
		w = m.width - 24
	}
	if w < 10 {
		w = maxInt(10, m.width/3)
	}
	return w
}

func (m model) footerText() string {
	if m.status != "" {
		return truncate(m.status, m.width-1)
	}
	hint := "↑↓ pilih  enter buka  tab/esc  pgup/pgdn scroll  ctrl+c keluar"
	if m.focus == focusInput {
		hint = "enter kirim  pgup/pgdn scroll  esc kembali ke daftar  ctrl+c keluar"
	}
	return truncate(hint, m.width-1)
}

func (m model) View() string {
	if !m.ready {
		return "memuat..."
	}
	h := maxInt(5, m.height-1)
	listW := m.listWidth()
	rightW := maxInt(10, m.width-listW-3)
	left := m.renderList(listW, h)
	right := m.renderChat(rightW, h)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " "+styDim.Render("│")+" ", right)
	footer := styStatus.Render(m.footerText())
	return body + "\n" + footer
}

func (m model) renderList(w, h int) string {
	lines := []string{
		styTitle.Render(" WhatsApp "),
		styDim.Render(strings.Repeat("─", w)),
		"",
	}
	avail := maxInt(1, (h-len(lines))/2)
	start := 0
	if m.cursor >= avail {
		start = m.cursor - avail + 1
	}
	for i := start; i < len(m.chats) && i < start+avail; i++ {
		c := m.chats[i]
		name := store.NameFor(c.ID)
		timeStr := fmtTime(c.Timestamp)
		right := timeStr
		if c.Unread > 0 {
			right = fmt.Sprintf("(%d) ", c.Unread) + timeStr
		}
		space := w - runeLen(name) - runeLen(right) - 1
		if space < 1 {
			name = truncate(name, maxInt(1, w-runeLen(right)-2))
			space = maxInt(1, w-runeLen(name)-runeLen(right)-1)
		}
		head := name + strings.Repeat(" ", space) + right
		preview := ""
		if n := len(c.Messages); n > 0 {
			last := c.Messages[n-1]
			if last.FromMe {
				preview = "kamu: " + last.Text
			} else {
				preview = last.Text
			}
		}
		preview = truncate(strings.Join(strings.Fields(preview), " "), maxInt(1, w-1))
		if i == m.cursor {
			lines = append(lines, stySel.Width(w).Render(head))
			lines = append(lines, stySel.Width(w).Render(preview))
		} else {
			mark := ""
			if c.Unread > 0 {
				mark = styUnread.Render("• ")
			}
			lines = append(lines, styName.Render(head))
			lines = append(lines, styDim.Render(mark+preview))
		}
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (m model) renderChat(w, h int) string {
	if m.selected == "" {
		placeholder := styDim.Render("Belum ada chat dibuka.\nPilih chat di kiri, tekan enter.")
		return lipgloss.NewStyle().Width(w).Height(h).Align(lipgloss.Center, lipgloss.Center).Render(placeholder)
	}
	header := styHeader.Width(w).Render(" " + truncate(store.NameFor(m.selected), w-2))
	var lines []string
	if chat := store.GetChat(m.selected); chat != nil {
		for _, msg := range chat.Messages {
			lines = append(lines, renderMsg(msg, w)...)
		}
	}
	avail := maxInt(1, h-2)
	maxScroll := maxInt(0, len(lines)-avail)
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	end := len(lines) - m.scroll
	start := maxInt(0, end-avail)
	var view []string
	if end > start {
		view = append(view, lines[start:end]...)
	}
	for len(view) < avail {
		view = append(view, "")
	}
	inputLine := m.input.View()
	if m.focus != focusInput {
		inputLine = styDim.Render("enter untuk mulai mengetik...")
	}
	return header + "\n" + strings.Join(view, "\n") + "\n" + inputLine
}

func renderMsg(msg Msg, w int) []string {
	t := time.UnixMilli(msg.TS).Format("15:04")
	who := msg.Name
	col := styOther
	if msg.FromMe {
		who = "kamu"
		col = styMe
	}
	prefix := fmt.Sprintf("[%s] %s: ", t, who)
	prefixW := runeLen(prefix)
	bodyW := maxInt(10, w-prefixW)
	wrapped := wrapText(msg.Text, bodyW)
	out := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			out = append(out, styTime.Render("["+t+"]")+" "+col.Render(who+":")+" "+line)
		} else {
			out = append(out, strings.Repeat(" ", prefixW)+line)
		}
	}
	return out
}

func wrapText(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case runeLen(line)+1+runeLen(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func fmtTime(ts int64) string {
	if ts == 0 {
		return "     "
	}
	t := time.UnixMilli(ts)
	if t.Format("2006-01-02") == time.Now().Format("2006-01-02") {
		return t.Format("15:04")
	}
	return t.Format("02/01")
}

func runeLen(s string) int {
	return len([]rune(s))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
