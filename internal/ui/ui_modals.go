package ui

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/types"

	"wa/internal/security"
	"wa/internal/util"

	"wa/internal/storage"
)

var prefetching sync.Map

// openChat selects a chat, focuses the composer, marks it read, and starts
// downloading original images in the background.
func (m *model) openChat(jid string) tea.Cmd {
	if jid == "" {
		return nil
	}
	if m.selected != jid {
		m.input.Reset()
		m.replyTo = ""
		m.replyText = ""
		m.editingID = ""
	}
	m.selected = jid
	m.scroll = 0
	m.focus = focusInput
	env.Store().ResetUnread(jid)
	markCmd := func() tea.Msg {
		env.MarkChatRead(context.Background(), jid)
		return nil
	}
	return tea.Batch(m.input.Focus(), markCmd, prefetchChatMedia(jid))
}

// prefetchChatMedia downloads original images for the newest messages of a
// chat so the inline preview uses the original file, not the small thumbnail.
func prefetchChatMedia(jid string) tea.Cmd {
	return func() tea.Msg {
		if !env.ClientReady() || env.DemoMode() {
			return nil
		}
		chat := env.Store().GetChat(jid)
		if chat == nil {
			return nil
		}
		start := util.MaxInt(0, len(chat.Messages)-12)
		changed := false
		for _, msg := range chat.Messages[start:] {
			if msg.Raw == "" || msg.MediaPath != "" {
				continue
			}
			if !strings.HasPrefix(msg.Text, "[gambar]") && !strings.HasPrefix(msg.Text, "[stiker]") {
				continue
			}
			key := jid + "/" + msg.ID
			if _, loaded := prefetching.LoadOrStore(key, true); loaded {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			path, err := env.DownloadMedia(ctx, msg)
			cancel()
			prefetching.Delete(key)
			if err != nil {
				security.LogWarn("prefetch media gagal: %v", err)
				continue
			}
			if env.Store().SetMediaPathByID(msg.ID, path) {
				changed = true
			}
		}
		if changed {
			env.NotifyRefresh()
		}
		return nil
	}
}

// copyToClipboard sends an OSC 52 sequence to the controlling terminal.
func copyToClipboard(text string) error {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("terminal tidak mendukung clipboard")
	}
	defer tty.Close()
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	_, err = tty.WriteString("\x1b]52;c;" + enc + "\x07")
	if err != nil {
		return err
	}
	return nil
}

func (m *model) openAccounts() {
	reg, err := storage.LoadAccounts()
	if err != nil {
		m.status = err.Error()
		return
	}
	m.accounts = reg.Accounts
	m.accountActiveID = reg.Active
	m.accountIdx = 0
	for i, a := range m.accounts {
		if a.ID == reg.Active {
			m.accountIdx = i
		}
	}
	m.accountConfirm = false
	m.accountsOpen = true
}

func (m model) handleAccountKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.accountsOpen = false
		m.accountConfirm = false
		return m, nil
	case "up", "k":
		if m.accountIdx > 0 {
			m.accountIdx--
		}
		m.accountConfirm = false
	case "down", "j":
		if m.accountIdx < len(m.accounts)-1 {
			m.accountIdx++
		}
		m.accountConfirm = false
	case "enter":
		if m.accountIdx >= 0 && m.accountIdx < len(m.accounts) {
			id := m.accounts[m.accountIdx].ID
			m.accountsOpen = false
			env.PendingAccountAction("switch:" + id)
			return m, tea.Quit
		}
	case "n":
		m.accountsOpen = false
		env.PendingAccountAction("add")
		return m, tea.Quit
	case "r":
		if m.accountIdx >= 0 && m.accountIdx < len(m.accounts) {
			id := m.accounts[m.accountIdx].ID
			m.accountsOpen = false
			env.PendingAccountAction("reconnect:" + id)
			return m, tea.Quit
		}
	case "l":
		if !m.accountConfirm {
			m.accountConfirm = true
			return m, nil
		}
		if m.accountIdx >= 0 && m.accountIdx < len(m.accounts) {
			id := m.accounts[m.accountIdx].ID
			m.accountsOpen = false
			env.PendingAccountAction("logout:" + id)
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) renderAccounts() string {
	lines := []string{styTitle.Render("Akun WhatsApp"), ""}
	if len(m.accounts) == 0 {
		lines = append(lines, styDim.Render("Belum ada akun."))
	}
	activeID := env.CurrentAccountID()
	if activeID == "" {
		activeID = m.accountActiveID
	}
	for i, a := range m.accounts {
		mark := "  "
		if a.ID == activeID {
			mark = styGood.Render("● ")
		}
		session := styDim.Render("belum login")
		if storage.AccountHasSession(a.ID) {
			session = styGood.Render("sesi ada")
		}
		row := fmt.Sprintf("%s%s  %s  %s", mark, a.ID, a.Name, session)
		if i == m.accountIdx {
			row = lipglossSel("▌" + row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "")
	if m.accountConfirm {
		lines = append(lines, styErr.Render("Tekan l lagi untuk logout akun terpilih. Sesi dan cache akun ini dihapus."))
	} else {
		lines = append(lines, styDim.Render("enter pilih/switch  n tambah akun  r reconnect  l logout  esc tutup"))
	}
	return styledBox(strings.Join(lines, "\n"))
}

func lipglossSel(s string) string {
	return lipglossStyleSel().Render(s)
}

func (m *model) openContacts() {
	m.contactIdx = 0
	m.contactTab = 0
	m.contactFilter = ""
	m.contactSearch.Reset()
	m.contactsOpen = true
	m.contactSearching = true
	m.contactSearch.Focus()
}

func (m model) filteredContacts() []storage.ContactInfo {
	var rows []storage.ContactInfo
	if m.contactTab == 0 {
		rows = env.Store().Contacts()
	} else {
		rows = env.Store().Groups()
	}
	q := strings.ToLower(strings.TrimSpace(m.contactFilter))
	if q == "" {
		return rows
	}
	out := make([]storage.ContactInfo, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Name), q) || strings.Contains(strings.ToLower(r.JID), q) {
			out = append(out, r)
		}
	}
	return out
}

func (m model) handleContactKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	rows := m.filteredContacts()
	switch key {
	case "esc":
		m.contactsOpen = false
		m.contactSearch.Blur()
		return m, nil
	case "tab":
		if m.contactTab == 0 {
			m.contactTab = 1
		} else {
			m.contactTab = 0
		}
		m.contactIdx = 0
		return m, nil
	case "up":
		if m.contactIdx > 0 {
			m.contactIdx--
		}
		return m, nil
	case "down":
		if m.contactIdx < len(rows)-1 {
			m.contactIdx++
		}
		return m, nil
	case "enter":
		if m.contactIdx >= 0 && m.contactIdx < len(rows) {
			jid := rows[m.contactIdx].JID
			m.contactsOpen = false
			m.contactSearch.Blur()
			return m, m.openChat(jid)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.contactSearch, cmd = m.contactSearch.Update(msg)
	m.contactFilter = m.contactSearch.Value()
	m.contactIdx = 0
	return m, cmd
}

func (m model) renderContacts() string {
	rows := m.filteredContacts()
	title := "Kontak"
	if m.contactTab == 1 {
		title = "Grup"
	}
	lines := []string{
		styTitle.Render("Kontak & Grup") + "  " + styDim.Render("tab: "+title),
		m.contactSearch.View(),
		styDim.Render(strings.Repeat("─", util.MaxInt(20, util.MinInt(72, m.width-14)))),
	}
	if len(rows) == 0 {
		lines = append(lines, styDim.Render("Tidak ada data."))
	}
	limit := util.MaxInt(4, util.MinInt(12, m.height-14))
	start := 0
	if m.contactIdx >= limit {
		start = m.contactIdx - limit + 1
	}
	for i := start; i < len(rows) && i < start+limit; i++ {
		r := rows[i]
		icon := "👤"
		if r.IsGroup {
			icon = "👥"
		}
		row := fmt.Sprintf("%s %s", icon, r.Name)
		if i == m.contactIdx {
			row = lipglossSel("▌" + row)
		} else {
			row = " " + row
		}
		lines = append(lines, row)
	}
	if m.contactIdx >= 0 && m.contactIdx < len(rows) {
		sel := rows[m.contactIdx]
		lines = append(lines, "", styDim.Render(strings.Repeat("─", util.MaxInt(20, util.MinInt(72, m.width-14)))))
		lines = append(lines, styName.Render(sel.Name))
		lines = append(lines, styDim.Render("ID: "+sel.JID))
		if sel.IsGroup {
			lines = append(lines, styDim.Render(fmt.Sprintf("Pesan tersimpan: %d", sel.Count)))
			if members := env.Store().GroupMembers(sel.JID); len(members) > 0 {
				lines = append(lines, styDim.Render("Pengirim terlihat: "+strings.Join(members, ", ")))
			}
		}
	}
	lines = append(lines, "", styDim.Render("↑↓ pilih  enter buka chat  tab kontak/grup  ketik cari  esc tutup"))
	return styledBox(strings.Join(lines, "\n"))
}

var searchKinds = []string{"", "text", "gambar", "video", "audio", "dokumen", "stiker"}
var searchKindLabels = []string{"semua", "teks", "gambar", "video", "audio", "dokumen", "stiker"}
var searchRanges = []string{"semua", "hari ini", "7 hari", "30 hari"}

func (m *model) openSearch() {
	m.searchInput.Reset()
	m.searchKind = 0
	m.searchRange = 0
	m.searchOffset = 0
	m.searchCur = 0
	m.searchOpen = true
	m.runSearch()
}

func (m *model) runSearch() {
	f := storage.SearchFilter{
		Query:  m.searchInput.Value(),
		Kind:   searchKinds[m.searchKind],
		Offset: m.searchOffset,
		Limit:  8,
	}
	now := time.Now()
	switch m.searchRange {
	case 1:
		f.Since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	case 2:
		f.Since = now.AddDate(0, 0, -7).UnixMilli()
	case 3:
		f.Since = now.AddDate(0, 0, -30).UnixMilli()
	}
	hits, total := env.Store().SearchMessages(f)
	m.searchHits = hits
	m.searchTotal = total
	if m.searchCur >= len(hits) {
		m.searchCur = util.MaxInt(0, len(hits)-1)
	}
}

func (m model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.searchOpen = false
		m.searchInput.Blur()
		return m, nil
	case "up":
		if m.searchCur > 0 {
			m.searchCur--
		}
		return m, nil
	case "down":
		if m.searchCur < len(m.searchHits)-1 {
			m.searchCur++
		}
		return m, nil
	case "pgup":
		if m.searchOffset >= 8 {
			m.searchOffset -= 8
			m.searchCur = 0
			m.runSearch()
		}
		return m, nil
	case "pgdown":
		if m.searchOffset+8 < m.searchTotal {
			m.searchOffset += 8
			m.searchCur = 0
			m.runSearch()
		}
		return m, nil
	case "tab":
		m.searchKind = (m.searchKind + 1) % len(searchKinds)
		m.searchOffset = 0
		m.searchCur = 0
		m.runSearch()
		return m, nil
	case "ctrl+d":
		m.searchRange = (m.searchRange + 1) % len(searchRanges)
		m.searchOffset = 0
		m.searchCur = 0
		m.runSearch()
		return m, nil
	case "enter":
		if m.searchCur >= 0 && m.searchCur < len(m.searchHits) {
			hit := m.searchHits[m.searchCur]
			m.searchOpen = false
			m.searchInput.Blur()
			return m, m.openChat(hit.ChatID)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.searchOffset = 0
	m.searchCur = 0
	m.runSearch()
	return m, cmd
}

func (m model) renderSearch() string {
	page := m.searchOffset/8 + 1
	pages := util.MaxInt(1, (m.searchTotal+7)/8)
	lines := []string{
		styTitle.Render("Cari pesan"),
		m.searchInput.View(),
		styDim.Render(fmt.Sprintf("tipe: %s (tab)  ·  waktu: %s (ctrl+d)  ·  %d hasil  ·  hal %d/%d",
			searchKindLabels[m.searchKind], searchRanges[m.searchRange], m.searchTotal, page, pages)),
		styDim.Render(strings.Repeat("─", util.MaxInt(20, util.MinInt(78, m.width-14)))),
	}
	if len(m.searchHits) == 0 {
		lines = append(lines, styDim.Render("Tidak ada pesan yang cocok."))
	}
	for i, h := range m.searchHits {
		t := time.UnixMilli(h.Msg.TS).Format("02/01 15:04")
		who := h.Msg.Name
		if h.Msg.FromMe {
			who = "kamu"
		}
		row := fmt.Sprintf("%s  %s · %s: %s", t, util.Truncate(h.ChatName, 18), util.Truncate(who, 12), util.Truncate(messageDisplayText(h.Msg), 44))
		if i == m.searchCur {
			row = lipglossSel("▌" + row)
		} else {
			row = " " + row
		}
		lines = append(lines, row)
	}
	lines = append(lines, "", styDim.Render("↑↓ pilih  enter buka chat  pgup/pgdn halaman  tab tipe  ctrl+d waktu  esc tutup"))
	return styledBox(strings.Join(lines, "\n"))
}

func (m model) handleForwardKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.forwardOpen = false
		return m, nil
	case "up", "k":
		if m.forwardCur > 0 {
			m.forwardCur--
		}
	case "down", "j":
		if m.forwardCur < len(m.chats)-1 {
			m.forwardCur++
		}
	case "enter":
		if m.forwardCur < 0 || m.forwardCur >= len(m.chats) {
			return m, nil
		}
		target := m.chats[m.forwardCur].ID
		msg := m.forwardMsg
		m.forwardOpen = false
		m.status = "meneruskan pesan..."
		return m, func() tea.Msg {
			parsed, err := types.ParseJID(target)
			if err != nil {
				return StatusMsg{Text: "jid tidak valid: " + err.Error()}
			}
			if err := env.SendForward(context.Background(), parsed, msg, m.selected); err != nil {
				return StatusMsg{Text: "gagal teruskan: " + err.Error()}
			}
			return RefreshMsg{}
		}
	}
	return m, nil
}

func (m model) renderForwardPicker() string {
	lines := []string{styTitle.Render("Teruskan pesan ke chat"), ""}
	if len(m.chats) == 0 {
		lines = append(lines, styDim.Render("Belum ada chat tujuan."))
	}
	for i, c := range m.chats {
		name := env.Store().NameFor(c.ID)
		row := " " + util.Truncate(name, 40)
		if i == m.forwardCur {
			row = lipglossSel("▌" + util.Truncate(name, 40))
		}
		lines = append(lines, row)
	}
	lines = append(lines, "", styDim.Render("↑↓ pilih  enter teruskan  esc batal"))
	return styledBox(strings.Join(lines, "\n"))
}
