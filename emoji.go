package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const emojiCols = 8

var emojiList = []string{
	"😀", "😁", "😂", "🤣", "😊", "😍", "😘", "😎",
	"🤔", "😅", "😭", "😡", "🥳", "😴", "🤗", "😇",
	"👍", "👎", "👏", "🙏", "💪", "🤝", "👋", "🤘",
	"💖", "🧡", "💛", "💚", "💙", "💜", "🔥", "✨",
	"🎉", "💯", "✅", "❌", "🚨", "📌", "📎", "📷",
	"🎵", "🎬", "📄", "💬", "📞", "🚀", "🌙", "🌞",
	"🍕", "☕", "⚽", "🎮", "😋", "🤤", "🥰", "😜",
	"🙈", "🙉", "🙊", "💀", "👻", "🤖", "🎁", "🏆",
}

func (m *model) openEmoji(mode string) {
	m.emojiOpen = true
	m.emojiMode = mode
	m.emojiIdx = 0
}

func padCell(s string, width int) string {
	w := lipgloss.Width(s)
	if w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

func (m model) renderEmojiPicker() string {
	title := "Pilih emoji"
	if m.emojiMode == "react" {
		title = "Reaksi emoji"
	}
	lines := []string{styTitle.Render(title), ""}
	selStyle := lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	for row := 0; row*emojiCols < len(emojiList); row++ {
		var b strings.Builder
		for col := 0; col < emojiCols; col++ {
			idx := row*emojiCols + col
			if idx >= len(emojiList) {
				break
			}
			cell := padCell(" "+emojiList[idx]+" ", 4)
			if idx == m.emojiIdx {
				cell = selStyle.Render(cell)
			}
			b.WriteString(cell)
		}
		lines = append(lines, b.String())
	}
	lines = append(lines, "", styDim.Render("↑↓←→ pilih  enter pakai  esc batal"))
	return styledBox(strings.Join(lines, "\n"))
}

func (m model) moveEmoji(key string) (model, bool) {
	idx := m.emojiIdx
	switch key {
	case "up", "k":
		if idx-emojiCols >= 0 {
			idx -= emojiCols
		}
	case "down", "j":
		if idx+emojiCols < len(emojiList) {
			idx += emojiCols
		}
	case "left", "h":
		if idx%emojiCols > 0 {
			idx--
		}
	case "right", "l":
		if idx%emojiCols < emojiCols-1 && idx+1 < len(emojiList) {
			idx++
		}
	default:
		return m, false
	}
	m.emojiIdx = idx
	return m, true
}
