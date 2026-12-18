package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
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
	styUpdate = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
)

type model struct {
	width       int
	height      int
	chats       []*Chat
	cursor      int
	selected    string
	focus       focusArea
	input       textinput.Model
	scroll      int
	status      string
	ready       bool
	search      textinput.Model
	searching   bool
	query       string
	showHelp    bool
	pickerMode  string
	pickerIdx   []int
	pickerCur   int
	replyTo     string
	replyText   string
	reactTarget Msg
	emojiOpen   bool
	emojiMode   string
	emojiIdx    int
	sendOpen    bool
	sendInput   textinput.Model
	previewOpen bool
	previewText string
	previewNote string
	spin        spinner.Model
	loading     bool
}

func newModel() model {
	ti := textinput.New()
	ti.Placeholder = "ketik pesan..."
	ti.CharLimit = 4096
	si := textinput.New()
	si.Placeholder = "cari nama atau isi pesan..."
	si.Prompt = "/ "
	si.CharLimit = 100
	fi := textinput.New()
	fi.Placeholder = "path file (mis. foto.jpg)"
	fi.CharLimit = 512
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styTitle
	m := model{input: ti, search: si, sendInput: fi, spin: sp}
	m.reload()
	m.loading = !demoMode && len(m.chats) == 0 && !historySynced.Load()
	return m
}

func (m *model) openPicker(mode string, idx []int) {
	if len(idx) == 0 {
		return
	}
	m.pickerMode = mode
	m.pickerIdx = idx
	m.pickerCur = len(idx) - 1
}

func (m *model) reload() {
	current := ""
	if m.cursor < len(m.chats) {
		current = m.chats[m.cursor].ID
	}
	m.chats = filterChats(store.Rows(), m.query)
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

func (m model) Init() tea.Cmd {
	if m.loading {
		return m.spin.Tick
	}
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		listW := m.listWidth()
		m.input.Width = maxInt(10, m.width-listW-8)
		m.search.Width = maxInt(10, listW-4)
		m.sendInput.Width = maxInt(10, m.width-12)
		return m, nil
	case refreshMsg:
		m.reload()
		if len(m.chats) > 0 || historySynced.Load() {
			m.loading = false
		}
		return m, nil
	case statusMsg:
		m.status = msg.text
		return m, nil
	case previewMsg:
		m.previewOpen = true
		m.previewText = msg.content
		m.previewNote = msg.note
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		if m.previewOpen {
			m.previewOpen = false
			m.previewText = ""
			m.previewNote = ""
			return m, nil
		}
		if m.emojiOpen {
			switch key {
			case "esc":
				m.emojiOpen = false
				m.emojiMode = ""
				return m, tea.ClearScreen
			case "enter":
				if m.emojiIdx < 0 || m.emojiIdx >= len(emojiList) {
					m.emojiOpen = false
					return m, nil
				}
				emoji := emojiList[m.emojiIdx]
				mode := m.emojiMode
				m.emojiOpen = false
				m.emojiMode = ""
				if mode == "react" {
					target := m.reactTarget
					jid := m.selected
					m.status = "mengirim reaksi..."
					return m, tea.Batch(tea.ClearScreen, func() tea.Msg {
						parsed, err := types.ParseJID(jid)
						if err != nil {
							return statusMsg{text: "jid tidak valid: " + err.Error()}
						}
						if err := sendReaction(context.Background(), parsed, target, emoji); err != nil {
							return statusMsg{text: "gagal reaksi: " + err.Error()}
						}
						return refreshMsg{}
					})
				}
				m.input.SetValue(m.input.Value() + emoji)
				m.focus = focusInput
				return m, tea.Batch(tea.ClearScreen, m.input.Focus())
			default:
				if next, ok := m.moveEmoji(key); ok {
					return next, nil
				}
				return m, nil
			}
		}
		if m.pickerMode != "" {
			switch key {
			case "esc":
				m.pickerMode = ""
			case "up", "k":
				if m.pickerCur > 0 {
					m.pickerCur--
				}
			case "down", "j":
				if m.pickerCur < len(m.pickerIdx)-1 {
					m.pickerCur++
				}
			case "p":
				if m.pickerMode == "media" {
					msg, ok := m.pickedMsg()
					m.pickerMode = ""
					if !ok {
						return m, nil
					}
					m.status = "memuat pratinjau..."
					return m, func() tea.Msg {
						return runPreview(msg)
					}
				}
			case "enter":
				msg, ok := m.pickedMsg()
				mode := m.pickerMode
				if !ok {
					m.pickerMode = ""
					return m, nil
				}
				switch mode {
				case "media":
					m.pickerMode = ""
					m.status = "mengunduh media..."
					return m, func() tea.Msg {
						path, err := downloadMedia(context.Background(), msg)
						if err != nil {
							return statusMsg{text: err.Error()}
						}
						return statusMsg{text: "Media disimpan: " + path}
					}
				case "reply":
					m.pickerMode = ""
					m.replyTo = msg.ID
					m.replyText = previewText(messageDisplayText(msg))
					m.focus = focusInput
					return m, m.input.Focus()
				case "react":
					m.pickerMode = ""
					m.reactTarget = msg
					m.openEmoji("react")
					return m, tea.ClearScreen
				}
			}
			return m, nil
		}
		if m.sendOpen {
			switch key {
			case "esc":
				m.sendOpen = false
				m.sendInput.Reset()
				m.sendInput.Blur()
				return m, nil
			case "enter":
				path := strings.TrimSpace(m.sendInput.Value())
				if path == "" {
					return m, nil
				}
				jid := m.selected
				m.sendOpen = false
				m.sendInput.Reset()
				m.sendInput.Blur()
				m.status = "mengunggah media..."
				return m, func() tea.Msg {
					parsed, err := types.ParseJID(jid)
					if err != nil {
						return statusMsg{text: "jid tidak valid: " + err.Error()}
					}
					if err := sendMedia(context.Background(), parsed, path); err != nil {
						return statusMsg{text: err.Error()}
					}
					return refreshMsg{}
				}
			}
			var cmd tea.Cmd
			m.sendInput, cmd = m.sendInput.Update(msg)
			return m, cmd
		}
		if m.searching {
			switch key {
			case "esc":
				m.searching = false
				m.query = ""
				m.search.Reset()
				m.search.Blur()
				m.reload()
				return m, nil
			case "enter":
				m.searching = false
				m.search.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.query = m.search.Value()
			m.reload()
			m.cursor = 0
			return m, cmd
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
						m.replyTo = ""
						m.replyText = ""
					}
					m.selected = m.chats[m.cursor].ID
					m.scroll = 0
					m.focus = focusInput
					store.ResetUnread(m.selected)
					jid := m.selected
					markCmd := func() tea.Msg {
						markChatRead(context.Background(), jid)
						return nil
					}
					return m, tea.Batch(m.input.Focus(), markCmd)
				}
			case "tab":
				if m.selected != "" {
					m.focus = focusInput
					return m, m.input.Focus()
				}
			case "/":
				m.searching = true
				m.cursor = 0
				return m, m.search.Focus()
			case "?":
				m.showHelp = true
				return m, nil
			case "esc":
				if m.query != "" {
					m.query = ""
					m.search.Reset()
					m.reload()
				}
			case "q":
				return m, tea.Quit
			}
			return m, nil
		}
		switch key {
		case "esc":
			if m.replyTo != "" {
				m.replyTo = ""
				m.replyText = ""
				return m, nil
			}
			m.focus = focusList
			m.input.Blur()
			return m, nil
		case "enter":
			text := strings.TrimSpace(m.input.Value())
			if text == "" || m.selected == "" {
				return m, nil
			}
			jid := m.selected
			replyTo := m.replyTo
			var target *Msg
			if replyTo != "" {
				if chat := store.GetChat(jid); chat != nil {
					for i := range chat.Messages {
						if chat.Messages[i].ID == replyTo {
							t := chat.Messages[i]
							target = &t
							break
						}
					}
				}
			}
			m.input.Reset()
			m.replyTo = ""
			m.replyText = ""
			return m, func() tea.Msg {
				parsed, err := types.ParseJID(jid)
				if err != nil {
					return statusMsg{text: "jid tidak valid: " + err.Error()}
				}
				if target != nil {
					err = sendTextWithReply(context.Background(), parsed, text, target)
				} else {
					err = sendText(context.Background(), parsed, text)
				}
				if err != nil {
					return statusMsg{text: "gagal kirim: " + err.Error()}
				}
				return refreshMsg{}
			}
		case "pgup":
			m.scroll += 5
			return m, nil
		case "ctrl+d":
			if chat := store.GetChat(m.selected); chat != nil {
				if idx := mediaIndices(chat); len(idx) > 0 {
					m.openPicker("media", idx)
					return m, nil
				}
			}
			m.status = "tidak ada media di chat ini"
			return m, nil
		case "ctrl+r":
			if chat := store.GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk dibalas"
					return m, nil
				}
				m.openPicker("reply", idx)
			}
			return m, nil
		case "ctrl+g":
			if chat := store.GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk diberi reaksi"
					return m, nil
				}
				m.openPicker("react", idx)
			}
			return m, nil
		case "ctrl+e":
			m.openEmoji("insert")
			return m, tea.ClearScreen
		case "ctrl+u":
			m.sendOpen = true
			m.sendInput.Reset()
			return m, m.sendInput.Focus()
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
	conn := "○ offline"
	if online.Load() {
		conn = "● online"
	}
	hint := "↑↓ pilih  enter buka  / cari  ? bantuan  ctrl+c keluar"
	if m.focus == focusInput {
		hint = "enter kirim  ctrl+r balas  ctrl+g reaksi  ctrl+e emoji  ctrl+u media  ctrl+d unduh  esc"
	}
	return truncate(conn+"  │  "+hint, m.width-1)
}

func (m model) View() string {
	if !m.ready {
		return "memuat..."
	}
	notice := currentUpdateNotice()
	h := maxInt(5, m.height-1)
	if notice != "" {
		h = maxInt(5, m.height-2)
	}
	listW := m.listWidth()
	rightW := maxInt(10, m.width-listW-3)
	if m.showHelp {
		return centerModal(m.width, m.height, renderHelp())
	}
	if m.previewOpen {
		return centerModal(m.width, m.height, m.previewText+"\n"+styDim.Render(m.previewNote+"\nTekan tombol apa saja untuk kembali."))
	}
	if m.emojiOpen {
		return centerModal(m.width, m.height, m.renderEmojiPicker())
	}
	if m.pickerMode != "" {
		return centerModal(m.width, m.height, m.renderPicker())
	}
	if m.sendOpen {
		return centerModal(m.width, m.height, m.renderSendPrompt())
	}
	left := m.renderList(listW, h)
	right := m.renderChat(rightW, h)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " "+styDim.Render("│")+" ", right)
	footer := styStatus.Render(m.footerText())
	if notice != "" {
		banner := styUpdate.Render("⬆ " + truncate(notice, maxInt(1, m.width-3)))
		return banner + "\n" + body + "\n" + footer
	}
	return body + "\n" + footer
}

func (m model) renderList(w, h int) string {
	title := " WhatsApp "
	if u := store.TotalUnread(); u > 0 {
		title = fmt.Sprintf(" WhatsApp (%d) ", u)
	}
	lines := []string{
		styTitle.Render(title),
		styDim.Render(strings.Repeat("─", w)),
	}
	if m.searching || m.query != "" {
		lines = append(lines, m.search.View())
	}
	lines = append(lines, "")
	avail := maxInt(1, (h-len(lines))/2)
	if len(m.chats) == 0 {
		switch {
		case m.loading:
			lines = append(lines, m.spin.View()+" "+styDim.Render(truncate("Memuat chat...", maxInt(1, w-8))))
		case m.query != "":
			lines = append(lines, styDim.Render(truncate("Tidak ada chat yang cocok.", maxInt(1, w-1))))
		default:
			lines = append(lines, styDim.Render(truncate("Belum ada chat.", maxInt(1, w-1))))
		}
	}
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
			preview = messageDisplayText(last)
			if last.FromMe {
				preview = "kamu: " + preview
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
		text := "Belum ada chat dibuka.\nPilih chat di kiri, tekan enter."
		if m.loading {
			text = m.spin.View() + " Menyinkronkan chat..."
		}
		placeholder := styDim.Render(text)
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
	if m.replyTo != "" {
		avail = maxInt(1, h-3)
	}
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
	parts := []string{header, strings.Join(view, "\n")}
	if m.replyTo != "" {
		parts = append(parts, styDim.Render(truncate("↳ balas: "+m.replyText, maxInt(1, w-1))))
	}
	parts = append(parts, inputLine)
	return strings.Join(parts, "\n")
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
	displayText := messageDisplayText(msg)
	_, hasMedia := describeMedia(msg.Text)
	wrapped := wrapText(displayText, bodyW)
	out := make([]string, 0, len(wrapped)+2)
	if msg.ReplyText != "" {
		out = append(out, styDim.Render("  ↳ "+truncate(msg.ReplyText, maxInt(10, w-6))))
	}
	for i, line := range wrapped {
		if i == 0 {
			out = append(out, styTime.Render("["+t+"]")+" "+col.Render(who+":")+" "+line)
		} else {
			out = append(out, strings.Repeat(" ", prefixW)+line)
		}
	}
	if mark := statusMark(msg); mark != "" {
		out[len(out)-1] += " " + mark
	}
	if hasMedia && msg.Thumb != "" {
		cols := 28
		if w-8 < cols {
			cols = maxInt(8, w-8)
		}
		for _, line := range renderThumb(msg.Thumb, cols, 10) {
			out = append(out, "  "+line)
		}
	}
	if len(msg.Reactions) > 0 {
		seen := map[string]bool{}
		var emojis []string
		for _, e := range msg.Reactions {
			if e != "" && !seen[e] {
				seen[e] = true
				emojis = append(emojis, e)
			}
		}
		if len(emojis) > 0 {
			out = append(out, strings.Repeat(" ", prefixW)+styUnread.Render(strings.Join(emojis, " ")))
		}
	}
	return out
}

func statusMark(msg Msg) string {
	if !msg.FromMe || msg.Status == "" {
		return ""
	}
	switch msg.Status {
	case "sent":
		return styTime.Render("✓")
	case "delivered":
		return styTime.Render("✓✓")
	case "read":
		return styMe.Render("✓✓")
	}
	return ""
}

func (m model) pickedMsg() (Msg, bool) {
	if m.pickerMode == "" || len(m.pickerIdx) == 0 {
		return Msg{}, false
	}
	if m.pickerCur < 0 || m.pickerCur >= len(m.pickerIdx) {
		return Msg{}, false
	}
	chat := store.GetChat(m.selected)
	if chat == nil {
		return Msg{}, false
	}
	idx := m.pickerIdx[m.pickerCur]
	if idx < 0 || idx >= len(chat.Messages) {
		return Msg{}, false
	}
	return chat.Messages[idx], true
}

func (m model) renderPicker() string {
	title := "Media di chat"
	hint := "↑↓ pilih  enter unduh  p pratinjau  esc batal"
	switch m.pickerMode {
	case "reply":
		title = "Pilih pesan untuk dibalas"
		hint = "↑↓ pilih  enter balas  esc batal"
	case "react":
		title = "Pilih pesan untuk diberi reaksi"
		hint = "↑↓ pilih  enter pilih  esc batal"
	}
	lines := []string{styTitle.Render(title), ""}
	chat := store.GetChat(m.selected)
	if chat == nil || len(m.pickerIdx) == 0 {
		lines = append(lines, styDim.Render("Tidak ada pesan."))
	} else {
		for i, idx := range m.pickerIdx {
			if idx >= len(chat.Messages) {
				continue
			}
			msg := chat.Messages[idx]
			t := time.UnixMilli(msg.TS).Format("15:04")
			who := msg.Name
			if msg.FromMe {
				who = "kamu"
			}
			row := fmt.Sprintf("%s  %s: %s", t, who, truncate(messageDisplayText(msg), 40))
			if i == m.pickerCur {
				lines = append(lines, stySel.Render("> "+row))
			} else {
				lines = append(lines, "  "+row)
			}
		}
	}
	lines = append(lines, "", styDim.Render(hint))
	return styledBox(strings.Join(lines, "\n"))
}

func (m model) renderSendPrompt() string {
	lines := []string{
		styTitle.Render("Kirim media"),
		"",
		styDim.Render("Masukkan path file gambar, video, audio, atau dokumen."),
		"",
		m.sendInput.View(),
		"",
		styDim.Render("enter kirim  esc batal"),
	}
	return styledBox(strings.Join(lines, "\n"))
}

func styledBox(content string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("35")).
		Padding(1, 3).
		Render(content)
}

func centerModal(width, height int, content string) string {
	return lipgloss.NewStyle().Width(width).Height(height).Align(lipgloss.Center, lipgloss.Center).Render(content)
}

func filterChats(rows []*Chat, query string) []*Chat {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return rows
	}
	out := make([]*Chat, 0, len(rows))
	for _, c := range rows {
		if strings.Contains(strings.ToLower(store.NameFor(c.ID)), q) {
			out = append(out, c)
			continue
		}
		for _, msg := range c.Messages {
			if strings.Contains(strings.ToLower(msg.Text), q) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func renderHelp() string {
	lines := []string{
		styTitle.Render("Bantuan"),
		"",
		styName.Render("Daftar chat"),
		"  ↑/k, ↓/j   pilih chat",
		"  enter      buka chat dan mulai mengetik",
		"  tab        fokus ke kolom pesan",
		"  /          cari nama atau isi pesan",
		"  esc        hapus filter pencarian",
		"  ?          tampilkan bantuan ini",
		"  q          keluar",
		"",
		styName.Render("Pesan"),
		"  enter      kirim pesan",
		"  ctrl+r     balas (kutip) pesan",
		"  ctrl+g     beri reaksi (pilih emoji)",
		"  ctrl+e     pilih dan sisipkan emoji",
		"  ctrl+u     kirim media dari path file",
		"  ctrl+d     pilih dan unduh media",
		"  ctrl+d lalu p  pratinjau media",
		"  esc        kembali ke daftar chat",
		"  pgup/pgdn  gulir riwayat pesan",
		"",
		styName.Render("Umum"),
		"  ctrl+c     keluar",
		"",
		styDim.Render("Tekan tombol apa saja untuk kembali."),
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("35")).
		Padding(1, 3).
		Render(strings.Join(lines, "\n"))
	return box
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
