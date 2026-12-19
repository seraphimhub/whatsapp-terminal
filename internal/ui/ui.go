package ui

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"go.mau.fi/whatsmeow/types"

	"wa/internal/util"

	"wa/internal/config"
	"wa/internal/media"
	"wa/internal/storage"
)

type RefreshMsg struct{}

type StatusMsg struct{ Text string }

// Env connects the terminal UI to the application services. The app layer
// implements this interface, so the UI package does not depend on it.
type Env interface {
	Store() *storage.Store
	DemoMode() bool
	CurrentUpdateNotice() string
	CurrentAccountID() string
	CurrentExportsDir() string
	Online() bool
	HistorySynced() bool
	ClientReady() bool
	PendingAccountAction(action string)
	NotifyRefresh()
	SendText(ctx context.Context, to types.JID, text string) error
	SendTextWithReply(ctx context.Context, to types.JID, text string, reply *storage.Msg) error
	SendEdit(ctx context.Context, to types.JID, target storage.Msg, newText string) error
	SendRevoke(ctx context.Context, to types.JID, target storage.Msg) error
	SendForward(ctx context.Context, to types.JID, target storage.Msg, fromJID string) error
	SendReaction(ctx context.Context, to types.JID, target storage.Msg, emoji string) error
	SendMedia(ctx context.Context, to types.JID, path string) error
	MarkChatRead(ctx context.Context, chatJID string)
	DownloadMedia(ctx context.Context, msg storage.Msg) (string, error)
	ExportChat(chatJID, dir string) (string, string, error)
}

var env Env

// Configure sets the application environment used by the UI. It must be called
// before NewModel.
func Configure(e Env) { env = e }

// NewModel creates the root Bubble Tea model.
func NewModel() tea.Model { return newModel() }

func describeMedia(text string) (storage.MediaInfo, bool) { return storage.DescribeMedia(text) }

func messageDisplayText(msg storage.Msg) string { return storage.MessageDisplayText(msg) }

func previewText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "[media]"
	}
	return util.Truncate(s, 80)
}

type focusArea int

const (
	focusList focusArea = iota
	focusInput
)

var (
	colAccent    = lipgloss.Color("#25D366")
	colAccentDim = lipgloss.Color("#128C7E")
	colText      = lipgloss.Color("#E5E7EB")
	colMuted     = lipgloss.Color("#7C8594")
	colBorder    = lipgloss.Color("#2D3748")
	colSel       = lipgloss.Color("#1F2937")
	colOwn       = lipgloss.Color("#0B3D2E")
	colOther     = lipgloss.Color("#1F2937")
	colCyan      = lipgloss.Color("#67E8F9")
	colWarn      = lipgloss.Color("#F87171")
	colBadge     = lipgloss.Color("#22C55E")
)

var (
	styTitle  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styDim    = lipgloss.NewStyle().Foreground(colMuted)
	stySel    = lipgloss.NewStyle().Background(colSel).Bold(true).Foreground(colText)
	styName   = lipgloss.NewStyle().Bold(true).Foreground(colText)
	styUnread = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styTime   = lipgloss.NewStyle().Foreground(colMuted)
	styMe     = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styOther  = lipgloss.NewStyle().Foreground(colCyan).Bold(true)
	styHeader = lipgloss.NewStyle().Bold(true).Foreground(colText)
	styStatus = lipgloss.NewStyle().Foreground(colMuted)
	styUpdate = lipgloss.NewStyle().Bold(true).Foreground(colWarn)
	styKey    = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styGood   = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styErr    = lipgloss.NewStyle().Foreground(colWarn)
)

var avatarPalette = []string{"#0E7490", "#7C3AED", "#B45309", "#BE123C", "#15803D", "#1D4ED8", "#9333EA", "#0F766E"}

type model struct {
	width       int
	height      int
	chats       []*storage.Chat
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
	reactTarget storage.Msg
	emojiOpen   bool
	emojiMode   string
	emojiIdx    int
	sendOpen    bool
	sendInput   textinput.Model
	previewOpen bool
	previewText string
	previewNote string
	previewPath string
	spin        spinner.Model
	loading     bool
	stories     []*storage.Status
	storiesOpen bool
	storyIdx    int

	editingID string

	accountsOpen    bool
	accountIdx      int
	accounts        []storage.Account
	accountActiveID string
	accountConfirm  bool

	contactsOpen     bool
	contactIdx       int
	contactTab       int // 0 contacts, 1 groups
	contactSearch    textinput.Model
	contactFilter    string
	contactSearching bool

	searchOpen   bool
	searchInput  textinput.Model
	searchKind   int
	searchRange  int
	searchHits   []storage.SearchHit
	searchTotal  int
	searchOffset int
	searchCur    int

	forwardOpen bool
	forwardMsg  storage.Msg
	forwardCur  int
}

func newModel() model {
	ti := textinput.New()
	ti.Placeholder = "ketik pesan..."
	ti.Prompt = "› "
	ti.PromptStyle = styGood
	ti.TextStyle = lipgloss.NewStyle().Foreground(colText)
	ti.PlaceholderStyle = styDim
	ti.CharLimit = 4096
	si := textinput.New()
	si.Placeholder = "cari nama atau isi pesan..."
	si.Prompt = "⌕ "
	si.PromptStyle = styGood
	si.CharLimit = 100
	fi := textinput.New()
	fi.Placeholder = "path file (mis. foto.jpg)"
	fi.Prompt = "› "
	fi.CharLimit = 512
	ci := textinput.New()
	ci.Placeholder = "cari kontak atau grup..."
	ci.Prompt = "⌕ "
	ci.PromptStyle = styGood
	ci.CharLimit = 100
	gi := textinput.New()
	gi.Placeholder = "cari pesan di semua chat..."
	gi.Prompt = "⌕ "
	gi.PromptStyle = styGood
	gi.CharLimit = 200
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styTitle
	m := model{input: ti, search: si, sendInput: fi, contactSearch: ci, searchInput: gi, spin: sp}
	m.reload()
	m.loading = !env.DemoMode() && len(m.chats) == 0 && !env.HistorySynced()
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
	if m.cursor >= 0 && m.cursor < len(m.chats) {
		current = m.chats[m.cursor].ID
	}
	m.chats = filterChats(env.Store().Rows(), m.query)
	if current != "" {
		for i, c := range m.chats {
			if c.ID == current {
				m.cursor = i
				break
			}
		}
	}
	if m.cursor >= len(m.chats) {
		m.cursor = util.MaxInt(0, len(m.chats)-1)
	}
	if m.selected != "" {
		env.Store().ResetUnread(m.selected)
	}
	m.stories = env.Store().Statuses()
	if m.storyIdx >= len(m.stories) {
		m.storyIdx = util.MaxInt(0, len(m.stories)-1)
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
		m.input.Width = util.MaxInt(8, m.width-listW-10)
		m.search.Width = util.MaxInt(8, listW-6)
		m.sendInput.Width = util.MaxInt(10, m.width-16)
		return m, nil
	case RefreshMsg:
		m.reload()
		if len(m.chats) > 0 || env.HistorySynced() {
			m.loading = false
		}
		if m.storiesOpen && len(m.stories) == 0 {
			m.storiesOpen = false
		}
		return m, nil
	case StatusMsg:
		m.status = msg.Text
		return m, nil
	case previewMsg:
		m.previewOpen = true
		m.previewText = msg.content
		m.previewNote = msg.note
		m.previewPath = msg.path
		return m, nil
	case tea.MouseMsg:
		if m.selected != "" && !m.showHelp && !m.previewOpen && !m.emojiOpen && m.pickerMode == "" && !m.sendOpen && !m.storiesOpen && !m.searching {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.scrollChat(3)
				return m, nil
			case tea.MouseButtonWheelDown:
				m.scrollChat(-3)
				return m, nil
			}
		}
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
			if key == "e" && m.previewPath != "" {
				if err := openExternal(m.previewPath); err != nil {
					m.status = err.Error()
				} else {
					m.status = "Membuka di viewer eksternal: " + m.previewPath
				}
				return m, nil
			}
			m.previewOpen = false
			m.previewText = ""
			m.previewNote = ""
			m.previewPath = ""
			return m, nil
		}
		if m.accountsOpen {
			return m.handleAccountKey(key)
		}
		if m.contactsOpen {
			return m.handleContactKey(msg)
		}
		if m.searchOpen {
			return m.handleSearchKey(msg)
		}
		if m.forwardOpen {
			return m.handleForwardKey(key)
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
							return StatusMsg{Text: "jid tidak valid: " + err.Error()}
						}
						if err := env.SendReaction(context.Background(), parsed, target, emoji); err != nil {
							return StatusMsg{Text: "gagal reaksi: " + err.Error()}
						}
						return RefreshMsg{}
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
					w, h := m.width, m.height
					return m, func() tea.Msg {
						return runPreview(msg, w, h)
					}
				}
			case "y":
				if msg, ok := m.pickedMsg(); ok {
					if err := copyToClipboard(messageDisplayText(msg)); err != nil {
						m.status = "gagal menyalin: " + err.Error()
					} else {
						m.status = "Pesan disalin ke clipboard terminal"
					}
				}
				return m, nil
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
						path, err := env.DownloadMedia(context.Background(), msg)
						if err != nil {
							return StatusMsg{Text: err.Error()}
						}
						return StatusMsg{Text: "Media disimpan: " + path}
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
				case "edit":
					m.pickerMode = ""
					if !msg.FromMe {
						m.status = "hanya pesan sendiri yang bisa diedit"
						return m, nil
					}
					if _, isMedia := describeMedia(msg.Text); isMedia {
						m.status = "media tidak bisa diedit"
						return m, nil
					}
					m.editingID = msg.ID
					m.input.SetValue(msg.Text)
					m.focus = focusInput
					m.status = "Edit pesan: enter simpan, esc batal"
					return m, m.input.Focus()
				case "delete":
					m.pickerMode = ""
					jid := m.selected
					m.status = "menghapus pesan..."
					return m, func() tea.Msg {
						parsed, err := types.ParseJID(jid)
						if err != nil {
							return StatusMsg{Text: "jid tidak valid: " + err.Error()}
						}
						if err := env.SendRevoke(context.Background(), parsed, msg); err != nil {
							return StatusMsg{Text: "gagal hapus: " + err.Error()}
						}
						return RefreshMsg{}
					}
				case "forward":
					m.pickerMode = ""
					m.forwardOpen = true
					m.forwardMsg = msg
					m.forwardCur = 0
					m.reload()
					return m, nil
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
						return StatusMsg{Text: "jid tidak valid: " + err.Error()}
					}
					if err := env.SendMedia(context.Background(), parsed, path); err != nil {
						return StatusMsg{Text: err.Error()}
					}
					return RefreshMsg{}
				}
			}
			var cmd tea.Cmd
			m.sendInput, cmd = m.sendInput.Update(msg)
			return m, cmd
		}
		if m.storiesOpen {
			return m.handleStoryKey(key)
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
					return m, m.openChat(m.chats[m.cursor].ID)
				}
			case "a":
				m.openAccounts()
				return m, nil
			case "c":
				m.openContacts()
				return m, nil
			case "ctrl+f":
				m.openSearch()
				return m, m.searchInput.Focus()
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
			case "s":
				m.stories = env.Store().Statuses()
				if len(m.stories) == 0 {
					m.status = "belum ada status/story"
					return m, nil
				}
				m.storiesOpen = true
				m.storyIdx = 0
				return m, nil
			case "e":
				if len(m.chats) == 0 {
					return m, nil
				}
				jid := m.chats[m.cursor].ID
				m.status = "mengekspor chat..."
				return m, func() tea.Msg {
					txt, js, err := env.ExportChat(jid, env.CurrentExportsDir())
					if err != nil {
						return StatusMsg{Text: "export gagal: " + err.Error()}
					}
					return StatusMsg{Text: "Chat diekspor: " + txt + "  " + js}
				}
			case "esc":
				if m.query != "" {
					m.query = ""
					m.search.Reset()
					m.reload()
				}
			case "q":
				return m, tea.Quit
			case "pgup", "ctrl+up":
				m.scrollChat(m.scrollStep())
				return m, nil
			case "pgdown", "ctrl+down":
				m.scrollChat(-m.scrollStep())
				return m, nil
			}
			return m, nil
		}
		switch key {
		case "esc":
			if m.editingID != "" {
				m.editingID = ""
				m.input.Reset()
				m.status = "Edit dibatalkan"
				return m, nil
			}
			if m.replyTo != "" {
				m.replyTo = ""
				m.replyText = ""
				return m, nil
			}
			m.focus = focusList
			m.input.Blur()
			return m, nil
		case "ctrl+x":
			if chat := env.Store().GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk diedit"
					return m, nil
				}
				m.openPicker("edit", idx)
			}
			return m, nil
		case "ctrl+k":
			if chat := env.Store().GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk dihapus"
					return m, nil
				}
				m.openPicker("delete", idx)
			}
			return m, nil
		case "ctrl+t":
			if chat := env.Store().GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk diteruskan"
					return m, nil
				}
				m.openPicker("forward", idx)
			}
			return m, nil
		case "ctrl+f":
			m.openSearch()
			return m, m.searchInput.Focus()
		case "enter":
			text := strings.TrimSpace(m.input.Value())
			if text == "" || m.selected == "" {
				return m, nil
			}
			jid := m.selected
			if m.editingID != "" {
				editID := m.editingID
				m.editingID = ""
				m.input.Reset()
				return m, func() tea.Msg {
					parsed, err := types.ParseJID(jid)
					if err != nil {
						return StatusMsg{Text: "jid tidak valid: " + err.Error()}
					}
					chat := env.Store().GetChat(jid)
					if chat == nil {
						return StatusMsg{Text: "chat tidak ditemukan"}
					}
					var target storage.Msg
					for _, mm := range chat.Messages {
						if mm.ID == editID {
							target = mm
							break
						}
					}
					if err := env.SendEdit(context.Background(), parsed, target, text); err != nil {
						return StatusMsg{Text: "gagal edit: " + err.Error()}
					}
					return RefreshMsg{}
				}
			}
			replyTo := m.replyTo
			var target *storage.Msg
			if replyTo != "" {
				if chat := env.Store().GetChat(jid); chat != nil {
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
					return StatusMsg{Text: "jid tidak valid: " + err.Error()}
				}
				if target != nil {
					err = env.SendTextWithReply(context.Background(), parsed, text, target)
				} else {
					err = env.SendText(context.Background(), parsed, text)
				}
				if err != nil {
					return StatusMsg{Text: "gagal kirim: " + err.Error()}
				}
				return RefreshMsg{}
			}
		case "pgup", "ctrl+up", "shift+up":
			m.scrollChat(m.scrollStep())
			return m, nil
		case "ctrl+d":
			if chat := env.Store().GetChat(m.selected); chat != nil {
				if idx := media.MediaIndices(chat); len(idx) > 0 {
					m.openPicker("media", idx)
					return m, nil
				}
			}
			m.status = "tidak ada media di chat ini"
			return m, nil
		case "ctrl+r":
			if chat := env.Store().GetChat(m.selected); chat != nil {
				idx := allMessageIndices(chat)
				if len(idx) == 0 {
					m.status = "belum ada pesan untuk dibalas"
					return m, nil
				}
				m.openPicker("reply", idx)
			}
			return m, nil
		case "ctrl+g":
			if chat := env.Store().GetChat(m.selected); chat != nil {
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
		case "pgdown", "ctrl+down", "shift+down":
			m.scrollChat(-m.scrollStep())
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) handleStoryKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.storiesOpen = false
		return m, nil
	case "up", "k", "p", "left":
		if m.storyIdx > 0 {
			m.storyIdx--
		}
		return m, nil
	case "down", "j", "n", "right":
		if m.storyIdx < len(m.stories)-1 {
			m.storyIdx++
		}
		return m, nil
	case "enter":
		st := m.currentStory()
		if st == nil {
			return m, nil
		}
		if st.Raw == "" {
			m.status = "status ini tidak memiliki media"
			return m, nil
		}
		msg := statusAsMsg(st)
		m.status = "mengunduh media status..."
		return m, func() tea.Msg {
			path, err := env.DownloadMedia(context.Background(), msg)
			if err != nil {
				return StatusMsg{Text: err.Error()}
			}
			return StatusMsg{Text: "Media status disimpan: " + path}
		}
	case "o":
		st := m.currentStory()
		if st == nil {
			return m, nil
		}
		if st.Raw == "" && st.Thumb == "" {
			m.status = "status ini tidak memiliki media"
			return m, nil
		}
		msg := statusAsMsg(st)
		m.status = "memuat pratinjau..."
		w, h := m.width, m.height
		return m, func() tea.Msg {
			return runPreview(msg, w, h)
		}
	}
	return m, nil
}

func (m model) currentStory() *storage.Status {
	if m.storyIdx < 0 || m.storyIdx >= len(m.stories) {
		return nil
	}
	return m.stories[m.storyIdx]
}

func (m model) listWidth() int {
	w := m.width * 34 / 100
	if w < 30 {
		w = 30
	}
	if w > 44 {
		w = 44
	}
	if w > m.width-32 {
		w = m.width - 32
	}
	if w < 22 {
		w = util.MaxInt(18, m.width/3)
	}
	return w
}

func (m model) scrollStep() int {
	return util.MaxInt(3, util.MinInt(10, m.height/3))
}

// chatMaxScroll returns how many lines of the open chat can be scrolled up.
func (m model) chatMaxScroll() int {
	if m.selected == "" {
		return 0
	}
	chat := env.Store().GetChat(m.selected)
	if chat == nil {
		return 0
	}
	bodyH := m.height - 2
	if env.CurrentUpdateNotice() != "" {
		bodyH--
	}
	bodyH = util.MaxInt(5, bodyH)
	rightW := util.MaxInt(20, m.width-m.listWidth()-1)
	innerW := util.MaxInt(4, rightW-2)
	innerH := util.MaxInt(2, bodyH-2)
	msgAreaW := util.MaxInt(20, innerW-2)
	lines := len(buildChatLines(chat, msgAreaW))
	replyH := 0
	if m.replyTo != "" {
		replyH = 1
	}
	avail := util.MaxInt(1, innerH-2-3-replyH)
	return util.MaxInt(0, lines-avail)
}

// scrollChat scrolls the open chat. Positive delta shows older messages.
func (m *model) scrollChat(delta int) {
	if m.selected == "" {
		return
	}
	m.scroll = util.MaxInt(0, util.MinInt(m.chatMaxScroll(), m.scroll+delta))
}

func (m model) connLabel() string {
	if env.Online() {
		return "● online"
	}
	return "○ offline"
}

func (m model) footerHintText() string {
	hintText := "↑↓ pilih  enter buka  / cari  ctrl+f cari pesan  c kontak  a akun  s story  ? bantuan"
	if m.width < 100 {
		hintText = "↑↓ enter  / cari  c kontak  a akun  ? bantuan"
	}
	if m.focus == focusInput {
		hintText = "enter kirim  pgup/pgdn gulir  ctrl+r balas  ctrl+g reaksi  ctrl+e emoji  ctrl+u media  ctrl+d unduh  esc"
		if m.width < 100 {
			hintText = "enter kirim  pgup/pgdn gulir  ctrl+r balas  ctrl+u media  esc"
		}
	}
	return hintText
}

func (m model) footerText() string {
	if m.status != "" {
		return util.Truncate(m.status, m.width-1)
	}
	conn := m.connLabel()
	if env.Online() {
		conn = styGood.Render("● online")
	} else {
		conn = styErr.Render("○ offline")
	}
	sep := styDim.Render("  │  ")
	return conn + sep + styDim.Render(m.footerHintText())
}

func (m model) footerPlainText() string {
	if m.status != "" {
		return m.status
	}
	return m.connLabel() + "  │  " + m.footerHintText()
}

func (m model) View() string {
	if !m.ready {
		return "memuat..."
	}
	notice := env.CurrentUpdateNotice()
	if m.showHelp {
		return centerModal(m.width, m.height, renderHelp())
	}
	if m.previewOpen {
		return centerModal(m.width, m.height, m.previewText+"\n"+styDim.Render(m.previewNote+"\nTekan tombol apa saja untuk kembali."))
	}
	if m.accountsOpen {
		return centerModal(m.width, m.height, m.renderAccounts())
	}
	if m.contactsOpen {
		return centerModal(m.width, m.height, m.renderContacts())
	}
	if m.searchOpen {
		return centerModal(m.width, m.height, m.renderSearch())
	}
	if m.forwardOpen {
		return centerModal(m.width, m.height, m.renderForwardPicker())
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
	if m.storiesOpen {
		return m.renderStories()
	}
	header := m.renderTopBar()
	bodyH := m.height - 2
	if notice != "" {
		header = styUpdate.Render("⬆ "+util.Truncate(notice, util.MaxInt(1, m.width-3))) + "\n" + header
		bodyH = m.height - 3
	}
	bodyH = util.MaxInt(5, bodyH)
	listW := m.listWidth()
	rightW := util.MaxInt(20, m.width-listW-1)
	left := m.renderList(listW, bodyH)
	right := m.renderChat(rightW, bodyH)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	footer := m.footerText()
	if lipgloss.Width(footer) > m.width-1 {
		footer = util.Truncate(m.footerPlainText(), m.width-1)
	}
	return header + "\n" + body + "\n" + footer
}

func (m model) renderTopBar() string {
	left := styTitle.Render("● WhatsApp") + styDim.Render("  terminal  ") + styDim.Render("v"+config.Version)
	if env.DemoMode() {
		left += styDim.Render("  ·  DEMO")
	} else if env.CurrentAccountID() != "" {
		if reg, err := storage.LoadAccounts(); err == nil {
			if acc, ok := storage.FindAccount(reg, env.CurrentAccountID()); ok {
				left += styDim.Render("  ·  " + util.Truncate(acc.Name, 18))
			}
		}
	}
	rightParts := []string{}
	if env.Online() {
		rightParts = append(rightParts, styGood.Render("● online"))
	} else {
		rightParts = append(rightParts, styErr.Render("○ offline"))
	}
	if n := env.Store().StatusCount(); n > 0 {
		rightParts = append(rightParts, styUnread.Render(fmt.Sprintf("◉ %d story", n)))
	}
	if u := env.Store().TotalUnread(); u > 0 {
		rightParts = append(rightParts, badgeCell(fmt.Sprintf("%d", u))+" "+styDim.Render("unread"))
	}
	right := strings.Join(rightParts, styDim.Render("  ·  "))
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 1
	if gap < 1 {
		gap = 1
	}
	bar := left + strings.Repeat(" ", gap) + right
	return lipgloss.NewStyle().MaxWidth(m.width).Render(bar)
}

func avatarColor(seed string) lipgloss.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return lipgloss.Color(avatarPalette[int(h.Sum32())%len(avatarPalette)])
}

func initialOf(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "?"
}

func avatarCell(name, seed string) string {
	return lipgloss.NewStyle().
		Background(avatarColor(seed)).
		Foreground(lipgloss.Color("#FFFFFF")).
		Bold(true).
		Render(" " + initialOf(name) + " ")
}

func badgeCell(text string) string {
	return lipgloss.NewStyle().Background(colBadge).Foreground(lipgloss.Color("#052E16")).Bold(true).Render(" " + text + " ")
}

func panelBox(title, body string, w, h int, focused, accent bool) string {
	innerW := util.MaxInt(4, w-2)
	innerH := util.MaxInt(2, h-2)
	if title != "" {
		body = styTitle.Render(title) + "\n" + body
	}
	border := colBorder
	if accent {
		border = colAccent
	} else if focused {
		border = colAccentDim
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Width(innerW).
		Height(innerH).
		MaxWidth(w).
		MaxHeight(h).
		Render(body)
}

func (m model) renderList(w, h int) string {
	innerW := util.MaxInt(4, w-2)
	innerH := util.MaxInt(2, h-2)
	title := "Chats"
	if u := env.Store().TotalUnread(); u > 0 {
		title = fmt.Sprintf("Chats  (%d baru)", u)
	}
	lines := []string{styTitle.Render(" " + title), styDim.Render(strings.Repeat("─", innerW))}
	if m.searching || m.query != "" {
		lines = append(lines, m.search.View())
	}
	availLines := innerH - len(lines)
	if availLines < 1 {
		availLines = 1
	}
	avail := util.MaxInt(1, availLines/2)
	if len(m.chats) == 0 {
		var msg string
		switch {
		case m.loading:
			msg = m.spin.View() + " " + styDim.Render("Memuat chat...")
		case m.query != "":
			msg = styDim.Render("Tidak ada chat yang cocok.")
		default:
			msg = styDim.Render("Belum ada chat.")
		}
		lines = append(lines, "", msg)
	} else {
		start := 0
		if m.cursor >= avail {
			start = m.cursor - avail + 1
		}
		selBar := lipgloss.NewStyle().Background(colSel).Foreground(colAccent).Bold(true)
		selText := lipgloss.NewStyle().Background(colSel).Foreground(colText)
		selBold := lipgloss.NewStyle().Background(colSel).Foreground(lipgloss.Color("#FFFFFF")).Bold(true)
		selPad := lipgloss.NewStyle().Background(colSel)
		for i := start; i < len(m.chats) && i < start+avail; i++ {
			c := m.chats[i]
			name := env.Store().NameFor(c.ID)
			timeStr := fmtTime(c.Timestamp)
			selected := i == m.cursor
			avatar := avatarCell(name, c.ID)
			avW := lipgloss.Width(avatar)
			leftW := avW + 2
			badge := ""
			rightW := lipgloss.Width(timeStr)
			if c.Unread > 0 {
				badge = " " + badgeCell(fmt.Sprintf("%d", c.Unread))
				rightW += lipgloss.Width(badge)
			}
			nameMax := util.MaxInt(1, innerW-leftW-rightW-2)
			shownName := name
			if lipgloss.Width(shownName) > nameMax {
				shownName = util.Truncate(shownName, nameMax)
			}
			pad := util.MaxInt(1, innerW-leftW-lipgloss.Width(shownName)-rightW-1)
			preview := ""
			if n := len(c.Messages); n > 0 {
				last := c.Messages[n-1]
				preview = messageDisplayText(last)
				if last.FromMe {
					preview = "kamu: " + preview
				}
			}
			preview = strings.Join(strings.Fields(preview), " ")
			preview = util.Truncate(preview, util.MaxInt(1, innerW-leftW))

			if selected {
				line1 := selBar.Render("▌") + avatar + selText.Render(" ") + selBold.Render(shownName) +
					selPad.Render(strings.Repeat(" ", pad)) + styTime.Render(timeStr) + badge
				if wv := lipgloss.Width(line1); wv < innerW {
					line1 += selPad.Render(strings.Repeat(" ", innerW-wv))
				}
				line2 := selText.Render(" " + strings.Repeat(" ", avW) + preview)
				if wv := lipgloss.Width(line2); wv < innerW {
					line2 += selPad.Render(strings.Repeat(" ", innerW-wv))
				}
				lines = append(lines, line1, line2)
				continue
			}
			line1 := " " + avatar + " " + styName.Render(shownName) + strings.Repeat(" ", pad) + styTime.Render(timeStr) + badge
			line2 := "   " + styDim.Render(preview)
			if c.Unread > 0 {
				line2 = "   " + styUnread.Render("● ") + styDim.Render(preview)
			}
			lines = append(lines, line1, line2)
		}
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return panelBox("", strings.Join(lines, "\n"), w, h, m.focus == focusList, false)
}

func (m model) renderChat(w, h int) string {
	innerW := util.MaxInt(4, w-2)
	innerH := util.MaxInt(2, h-2)
	if m.selected == "" {
		text := "Belum ada chat dibuka.\nPilih chat di kiri, tekan enter."
		if m.loading {
			text = m.spin.View() + " Menyinkronkan chat..."
		}
		placeholder := styDim.Render(text)
		return panelBox("", lipgloss.NewStyle().Width(innerW).Height(innerH).Align(lipgloss.Center, lipgloss.Center).Render(placeholder), w, h, m.focus == focusInput, false)
	}
	name := env.Store().NameFor(m.selected)
	sub := ""
	if chat := env.Store().GetChat(m.selected); chat != nil {
		sub = fmt.Sprintf("%d pesan", len(chat.Messages))
		if strings.HasSuffix(m.selected, "@g.us") {
			sub = "Grup · " + sub
		}
	}
	header := styHeader.Render(" " + util.Truncate(name, util.MaxInt(4, innerW-len(sub)-5)))
	if m.scroll > 0 {
		sub += fmt.Sprintf(" · ↑%d", m.scroll)
	}
	if sub != "" {
		header = header + styDim.Render("  · "+sub)
	}
	lines := []string{header, styDim.Render(strings.Repeat("─", innerW))}
	msgAreaW := util.MaxInt(20, innerW-2)
	var msgLines []string
	if chat := env.Store().GetChat(m.selected); chat != nil {
		msgLines = buildChatLines(chat, msgAreaW)
	}
	inputBoxH := 3
	replyH := 0
	if m.replyTo != "" {
		replyH = 1
	}
	avail := util.MaxInt(1, innerH-2-inputBoxH-replyH)
	maxScroll := util.MaxInt(0, len(msgLines)-avail)
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	end := len(msgLines) - m.scroll
	start := util.MaxInt(0, end-avail)
	var view []string
	if end > start {
		view = append(view, msgLines[start:end]...)
	}
	view = view[:util.MinInt(len(view), avail)]
	for len(view) < avail {
		view = append(view, "")
	}
	parts := []string{strings.Join(lines, "\n"), strings.Join(view, "\n")}
	if m.replyTo != "" {
		parts = append(parts, styDim.Render("  ↳ balas: "+util.Truncate(m.replyText, util.MaxInt(4, innerW-12))))
	}
	inputLine := m.input.View()
	inputBorder := colBorder
	if m.focus != focusInput {
		inputLine = styDim.Render("enter untuk mulai mengetik...")
	} else {
		inputBorder = colAccent
	}
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(inputBorder).
		Width(util.MaxInt(4, innerW-2)).
		MaxWidth(innerW).
		Render(inputLine)
	parts = append(parts, inputBox)
	body := strings.Join(parts, "\n")
	return panelBox("", body, w, h, m.focus == focusInput, m.focus == focusInput)
}

// buildChatLines renders a chat with date separators and grouped consecutive
// messages from the same sender.
func buildChatLines(chat *storage.Chat, w int) []string {
	if chat == nil {
		return nil
	}
	var lines []string
	prevDay := ""
	prevSender := ""
	prevFromMe := false
	prevTS := int64(0)
	for i, msg := range chat.Messages {
		day := time.UnixMilli(msg.TS).Format("2006-01-02")
		if i == 0 || day != prevDay {
			lines = append(lines, dateSeparator(msg.TS, w))
			prevSender = ""
		}
		grouped := prevSender == msg.Sender && prevFromMe == msg.FromMe && day == prevDay && msg.TS-prevTS < 5*60*1000
		lines = append(lines, renderMsgGrouped(msg, w, !grouped)...)
		lines = append(lines, "")
		prevDay = day
		prevSender = msg.Sender
		prevFromMe = msg.FromMe
		prevTS = msg.TS
	}
	return lines
}

func dateSeparator(ts int64, w int) string {
	label := "Hari ini"
	if ts > 0 {
		t := time.UnixMilli(ts)
		now := time.Now()
		yesterday := now.AddDate(0, 0, -1)
		switch {
		case t.Format("2006-01-02") == now.Format("2006-01-02"):
			label = "Hari ini"
		case t.Format("2006-01-02") == yesterday.Format("2006-01-02"):
			label = "Kemarin"
		default:
			label = t.Format("02 Jan 2006")
		}
	}
	inner := util.MaxInt(4, w-2)
	text := " " + label + " "
	remain := util.MaxInt(0, inner-util.RuneLen(text))
	left := remain / 2
	right := remain - left
	return " " + styDim.Render(strings.Repeat("─", left)+text+strings.Repeat("─", right))
}

func renderMsg(msg storage.Msg, w int) []string {
	return renderMsgGrouped(msg, w, true)
}

func renderMsgGrouped(msg storage.Msg, w int, showName bool) []string {
	t := time.UnixMilli(msg.TS).Format("15:04")
	who := msg.Name
	col := styOther
	if msg.FromMe {
		who = "kamu"
		col = styMe
	}
	bg := colOther
	if msg.FromMe {
		bg = colOwn
	}
	maxBubble := util.MinInt(68, w-4)
	if maxBubble < 20 {
		maxBubble = util.MaxInt(20, w-2)
	}
	contentW := maxBubble - 2
	displayText := messageDisplayText(msg)
	_, hasMedia := describeMedia(msg.Text)
	wrapped := wrapText(displayText, contentW)

	meta := ""
	if showName {
		meta = col.Render(who) + styDim.Render("  "+t)
	} else {
		meta = styDim.Render(t)
	}
	if msg.Edited {
		meta += styDim.Render("  (diedit)")
	}
	if mark := statusMark(msg); mark != "" {
		meta += " " + mark
	}
	content := []string{meta}
	if msg.ReplyText != "" {
		content = append(content, styDim.Render("↳ "+util.Truncate(msg.ReplyText, util.MaxInt(8, contentW-3))))
	}
	content = append(content, wrapped...)
	if hasMedia {
		cols := util.MinInt(36, contentW)
		rows := 10
		if w < 50 {
			rows = 6
		}
		var imgLines []string
		if msg.MediaPath != "" {
			imgLines = media.RenderImageFile(msg.MediaPath, cols, rows)
		}
		if len(imgLines) == 0 && msg.Thumb != "" {
			imgLines = media.RenderThumb(msg.Thumb, cols, rows)
		}
		if len(imgLines) > 0 {
			content = append(content, imgLines...)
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
			content = append(content, strings.TrimSpace(styUnread.Render(strings.Join(emojis, " "))))
		}
	}

	bubbleStyle := lipgloss.NewStyle().
		Background(bg).
		Foreground(colText).
		Padding(0, 1).
		Width(contentW + 2)
	bubble := bubbleStyle.Render(strings.Join(content, "\n"))
	bubbleW := lipgloss.Width(bubble)
	indent := 1
	if msg.FromMe {
		indent = util.MaxInt(0, w-bubbleW-1)
	}
	pad := strings.Repeat(" ", indent)
	out := make([]string, 0, strings.Count(bubble, "\n")+1)
	for _, line := range strings.Split(bubble, "\n") {
		out = append(out, pad+line)
	}
	return out
}

func statusMark(msg storage.Msg) string {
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

// renderStories draws the status/story viewer with an inline image preview.
func (m model) renderStories() string {
	st := m.currentStory()
	if st == nil {
		return centerModal(m.width, m.height, styledBox(styDim.Render("Belum ada status.")))
	}
	innerH := util.MaxInt(10, m.height-2)
	// Sidebar with status list when there is room.
	sidebarW := 0
	if m.width >= 84 {
		sidebarW = 26
	}
	viewerW := m.width - sidebarW - 1
	if sidebarW > 0 {
		viewerW = m.width - sidebarW - 3
	}
	viewerInner := util.MaxInt(20, viewerW-6)
	thumbCols := util.MinInt(46, viewerInner)
	if m.height < 24 {
		thumbCols = util.MinInt(32, viewerInner)
	}
	thumbRows := util.MinInt(22, util.MaxInt(6, innerH-14))
	if m.height < 24 {
		thumbRows = util.MinInt(10, util.MaxInt(4, innerH-10))
	}

	var lines []string
	lines = append(lines, styTitle.Render("◉ Status / Story")+"  "+styDim.Render(fmt.Sprintf("%d/%d", m.storyIdx+1, len(m.stories))))

	name := st.Name
	if name == "" {
		name = env.Store().NameFor(st.Sender)
	}
	pos := fmt.Sprintf("%d/%d", m.storyIdx+1, len(m.stories))
	lines = append(lines, avatarCell(name, st.Sender)+" "+styName.Render(name)+"  "+styDim.Render(timeAgo(st.TS)+" · "+storyRemaining(st))+"  "+styDim.Render(pos))
	lines = append(lines, "")

	if st.Thumb != "" {
		thumb := media.RenderThumb(st.Thumb, thumbCols, thumbRows)
		if len(thumb) > 0 {
			// Center the image inside the card.
			for _, l := range thumb {
				lines = append(lines, " "+l)
			}
		} else {
			lines = append(lines, m.storyPlaceholder(st, thumbCols, thumbRows)...)
		}
	} else {
		lines = append(lines, m.storyPlaceholder(st, thumbCols, thumbRows)...)
	}
	lines = append(lines, "")
	info, hasMedia := describeMedia(st.Text)
	caption := st.Text
	label := "Teks"
	if hasMedia {
		caption = info.Caption
		label = info.Label
	}
	if label != "" {
		lines = append(lines, " "+styMe.Render(label))
	}
	if strings.TrimSpace(caption) != "" {
		for _, l := range wrapText(caption, util.MaxInt(10, thumbCols)) {
			lines = append(lines, " "+l)
		}
	}
	if st.Raw != "" {
		lines = append(lines, " "+styDim.Render("Media tersedia · enter untuk mengunduh"))
	}
	lines = append(lines, "")
	// Progress dots for multiple stories.
	progress := ""
	for i := range m.stories {
		if i == m.storyIdx {
			progress += styGood.Render("━")
		} else {
			progress += styDim.Render("─")
		}
	}
	if len(m.stories) > 1 {
		lines = append(lines, " "+progress)
	}
	lines = append(lines, " "+styKey.Render("↑↓")+" "+styDim.Render("ganti")+"  "+styKey.Render("enter")+" "+styDim.Render("unduh")+"  "+styKey.Render("o")+" "+styDim.Render("pratinjau")+"  "+styKey.Render("esc")+" "+styDim.Render("tutup"))

	viewer := panelBox("", strings.Join(lines, "\n"), viewerW, innerH, true, true)
	if sidebarW == 0 {
		return centerModal(m.width, m.height, viewer)
	}
	var side []string
	side = append(side, styTitle.Render(" Story"), styDim.Render(strings.Repeat("─", sidebarW-2)))
	for i, s := range m.stories {
		nm := s.Name
		if nm == "" {
			nm = env.Store().NameFor(s.Sender)
		}
		nm = util.Truncate(nm, util.MaxInt(4, sidebarW-8))
		row := avatarCell(nm, s.Sender) + " " + util.Truncate(nm, util.MaxInt(4, sidebarW-8))
		if i == m.storyIdx {
			row = lipgloss.NewStyle().Background(colSel).Bold(true).Width(sidebarW - 2).Render(row)
		}
		side = append(side, row)
		ts := styDim.Render("   " + timeAgo(s.TS))
		if i == m.storyIdx {
			ts = lipgloss.NewStyle().Background(colSel).Foreground(colMuted).Width(sidebarW - 2).Render("   " + timeAgo(s.TS))
		}
		side = append(side, ts)
	}
	sideW := sidebarW
	sideBox := panelBox("", strings.Join(side, "\n"), sideW, innerH, false, false)
	return lipgloss.JoinHorizontal(lipgloss.Top, sideBox, " ", viewer)
}

// storyPlaceholder draws a colored card when a story has no thumbnail.
func (m model) storyPlaceholder(st *storage.Status, cols, rows int) []string {
	label := "Status"
	if info, ok := describeMedia(st.Text); ok {
		switch info.Kind {
		case "gambar":
			label = "🖼  Foto"
		case "video":
			label = "🎬  Video"
		case "audio":
			label = "🎵  Audio"
		case "stiker":
			label = "🌟  Stiker"
		case "dokumen":
			label = "📄  Dokumen"
		default:
			label = info.Label
		}
	}
	w := util.MaxInt(10, cols)
	h := util.MaxInt(3, rows)
	card := lipgloss.NewStyle().
		Width(w).
		Height(h).
		Align(lipgloss.Center, lipgloss.Center).
		Background(colOwn).
		Foreground(colText).
		Bold(true).
		Render(label)
	lines := []string{" "}
	for _, l := range strings.Split(card, "\n") {
		lines = append(lines, " "+l)
	}
	return lines
}

func (m model) pickedMsg() (storage.Msg, bool) {
	if m.pickerMode == "" || len(m.pickerIdx) == 0 {
		return storage.Msg{}, false
	}
	if m.pickerCur < 0 || m.pickerCur >= len(m.pickerIdx) {
		return storage.Msg{}, false
	}
	chat := env.Store().GetChat(m.selected)
	if chat == nil {
		return storage.Msg{}, false
	}
	idx := m.pickerIdx[m.pickerCur]
	if idx < 0 || idx >= len(chat.Messages) {
		return storage.Msg{}, false
	}
	return chat.Messages[idx], true
}

func (m model) renderPicker() string {
	title := "Media di chat"
	hint := "↑↓ pilih  enter unduh  p pratinjau  y salin  esc batal"
	switch m.pickerMode {
	case "reply":
		title = "Pilih pesan untuk dibalas"
		hint = "↑↓ pilih  enter balas  y salin  esc batal"
	case "react":
		title = "Pilih pesan untuk diberi reaksi"
		hint = "↑↓ pilih  enter pilih  y salin  esc batal"
	case "edit":
		title = "Pilih pesan untuk diedit"
		hint = "↑↓ pilih  enter edit  esc batal"
	case "delete":
		title = "Pilih pesan untuk dihapus"
		hint = "↑↓ pilih  enter hapus  esc batal"
	case "forward":
		title = "Pilih pesan untuk diteruskan"
		hint = "↑↓ pilih  enter pilih tujuan  esc batal"
	}
	lines := []string{styTitle.Render(title), ""}
	chat := env.Store().GetChat(m.selected)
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
			row := fmt.Sprintf("%s  %s: %s", t, who, util.Truncate(messageDisplayText(msg), 40))
			if i == m.pickerCur {
				lines = append(lines, lipgloss.NewStyle().Background(colSel).Bold(true).Render("▌"+row))
			} else {
				lines = append(lines, " "+row)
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
		styDim.Render("Maksimum " + fmt.Sprintf("%d", media.MaxMediaBytes()>>20) + " MB · file symlink dan eksekutable ditolak."),
		"",
		m.sendInput.View(),
		"",
		styDim.Render("enter kirim  esc batal"),
	}
	return styledBox(strings.Join(lines, "\n"))
}

func lipglossStyleSel() lipgloss.Style {
	return lipgloss.NewStyle().Background(colSel).Bold(true)
}

func styledBox(content string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(1, 3).
		Render(content)
}

func centerModal(width, height int, content string) string {
	return lipgloss.NewStyle().Width(width).Height(height).Align(lipgloss.Center, lipgloss.Center).Render(content)
}

func filterChats(rows []*storage.Chat, query string) []*storage.Chat {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return rows
	}
	out := make([]*storage.Chat, 0, len(rows))
	for _, c := range rows {
		if strings.Contains(strings.ToLower(env.Store().NameFor(c.ID)), q) {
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
		"  ctrl+f     cari pesan di semua chat (tipe & waktu)",
		"  c          kontak & grup",
		"  a          pilih / tambah akun",
		"  s          buka status / story",
		"  e          export chat ke TXT dan JSON",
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
		"  ctrl+d lalu p  pratinjau media (e buka viewer eksternal)",
		"  ctrl+x     edit pesan sendiri",
		"  ctrl+k     hapus pesan untuk semua",
		"  ctrl+t     teruskan pesan ke chat lain",
		"  y (picker) salin pesan ke clipboard terminal",
		"  esc        kembali ke daftar chat",
		"  pgup/pgdn  gulir riwayat pesan",
		"",
		styName.Render("Status / Story"),
		"  ↑/k, ↓/j   story sebelumnya / berikutnya",
		"  enter      unduh media status",
		"  o          pratinjau penuh (Kitty/Sixel/ANSI)",
		"  esc        tutup",
		"",
		styName.Render("Umum"),
		"  ctrl+c     keluar",
		"",
		styDim.Render("Tekan tombol apa saja untuk kembali."),
	}
	return styledBox(strings.Join(lines, "\n"))
}

func wrapText(text string, width int) []string {
	if width < 4 {
		width = 4
	}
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
			case util.RuneLen(line)+1+util.RuneLen(word) <= width:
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

func timeAgo(ts int64) string {
	if ts <= 0 {
		return ""
	}
	d := time.Since(time.UnixMilli(ts))
	if d < time.Minute {
		return "baru saja"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d mnt lalu", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d jam lalu", int(d.Hours()))
	}
	return fmt.Sprintf("%d hari lalu", int(d.Hours()/24))
}

func storyRemaining(st *storage.Status) string {
	exp := st.ExpiresAt
	if exp == 0 {
		exp = storage.StatusExpiry(st.TS)
	}
	d := time.Until(time.UnixMilli(exp))
	if d <= 0 {
		return "kedaluwarsa"
	}
	if d < time.Hour {
		return fmt.Sprintf("sisa %d mnt", int(d.Minutes())+1)
	}
	return fmt.Sprintf("sisa %d jam", int(d.Hours())+1)
}
