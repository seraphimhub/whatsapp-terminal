package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type previewMsg struct {
	content string
	note    string
}

func allMessageIndices(chat *Chat) []int {
	if chat == nil {
		return nil
	}
	out := make([]int, len(chat.Messages))
	for i := range chat.Messages {
		out[i] = i
	}
	return out
}

func runPreview(msg Msg) tea.Msg {
	path, err := downloadMedia(context.Background(), msg)
	if err != nil {
		return statusMsg{text: err.Error()}
	}
	if !strings.HasPrefix(msg.Text, "[gambar]") {
		return statusMsg{text: "Media disimpan: " + path}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return statusMsg{text: "gagal membaca media: " + err.Error()}
	}
	content, ok := terminalPreview(data)
	if !ok {
		return statusMsg{text: "Pratinjau tidak didukung di terminal ini. File: " + path}
	}
	return previewMsg{content: content, note: "Pratinjau: " + path}
}

// terminalPreview builds an inline image escape sequence for terminals that
// support the Kitty or iTerm2 image protocols.
func terminalPreview(data []byte) (string, bool) {
	enc := base64.StdEncoding.EncodeToString(data)
	term := strings.ToLower(os.Getenv("TERM"))
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch {
	case strings.Contains(term, "kitty"), strings.Contains(prog, "ghostty"):
		return kittyPreview(enc), true
	case strings.Contains(prog, "iterm"), strings.Contains(prog, "wezterm"),
		strings.Contains(prog, "mintty"), strings.Contains(term, "wezterm"):
		return "\x1b]1337;File=inline=1;preserveAspectRatio=1:" + enc + "\x07", true
	}
	return "", false
}

func kittyPreview(enc string) string {
	const chunk = 4096
	var b strings.Builder
	if len(enc) <= chunk {
		b.WriteString("\x1b_Gf=100,a=T;" + enc + "\x1b\\")
		return b.String()
	}
	first := true
	for len(enc) > 0 {
		n := chunk
		if len(enc) < n {
			n = len(enc)
		}
		part := enc[:n]
		enc = enc[n:]
		more := 0
		if len(enc) > 0 {
			more = 1
		}
		if first {
			fmt.Fprintf(&b, "\x1b_Gf=100,a=T,m=%d;%s\x1b\\", more, part)
			first = false
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, part)
		}
	}
	return b.String()
}
