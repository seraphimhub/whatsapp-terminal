package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/util"

	"wa/internal/storage"
)

type previewMsg struct {
	content string
	note    string
	path    string
}

func allMessageIndices(chat *storage.Chat) []int {
	if chat == nil {
		return nil
	}
	out := make([]int, len(chat.Messages))
	for i := range chat.Messages {
		out[i] = i
	}
	return out
}

func runPreview(msg storage.Msg, width, height int) tea.Msg {
	var data []byte
	note := ""
	path := ""
	if client == nil {
		if msg.MediaPath != "" {
			if content, err := os.ReadFile(msg.MediaPath); err == nil && len(content) > 0 {
				data = content
				path = msg.MediaPath
				meta := imageInfo(data)
				note = fmt.Sprintf("%s %dx%d · %.1f KB · %s", strings.ToUpper(meta.Format), meta.Width, meta.Height, float64(meta.Size)/1024, path)
			}
		}
		if len(data) == 0 {
			if msg.Thumb == "" {
				return statusMsg{text: "Pratinjau butuh koneksi WhatsApp"}
			}
			b, err := base64.StdEncoding.DecodeString(msg.Thumb)
			if err != nil {
				return statusMsg{text: "gagal membaca thumbnail: " + err.Error()}
			}
			data = b
			note = "Pratinjau thumbnail (mode demo/offline)"
		}
	} else {
		saved, err := downloadMedia(context.Background(), msg)
		if err != nil {
			return statusMsg{text: err.Error()}
		}
		path = saved
		store.SetMediaPathByID(msg.ID, path)
		if !strings.HasPrefix(msg.Text, "[gambar]") && !strings.HasPrefix(msg.Text, "[stiker]") {
			return statusMsg{text: "Media disimpan: " + path}
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return statusMsg{text: "gagal membaca media: " + err.Error()}
		}
		data = content
		meta := imageInfo(data)
		note = fmt.Sprintf("%s %dx%d · %.1f KB · %s", strings.ToUpper(meta.Format), meta.Width, meta.Height, float64(meta.Size)/1024, path)
	}
	cols := util.MinInt(80, util.MaxInt(20, width-12))
	rows := util.MinInt(32, util.MaxInt(6, height-12))
	content, mode, ok := previewImage(data, cols, rows)
	if !ok {
		if path != "" {
			return statusMsg{text: "Pratinjau tidak didukung untuk file ini. File: " + path}
		}
		return statusMsg{text: "Pratinjau penuh tidak didukung di terminal ini"}
	}
	if mode != "" {
		note += " · render: " + mode
	}
	if path != "" {
		note += " · tekan e untuk buka di viewer eksternal"
	}
	return previewMsg{content: content, note: note, path: path}
}

// openExternal opens a saved media file with the Linux desktop's default viewer.
func openExternal(path string) error {
	if path == "" {
		return fmt.Errorf("file belum tersimpan")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("file tidak ditemukan: %w", err)
	}
	cmd := exec.Command("xdg-open", path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("gagal membuka viewer eksternal: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// terminalPreview builds an inline image escape sequence for Linux terminals
// that support the Kitty or iTerm2-compatible image protocols.
func terminalPreview(data []byte) (string, bool) {
	enc := base64.StdEncoding.EncodeToString(data)
	term := strings.ToLower(os.Getenv("TERM"))
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch {
	case strings.Contains(term, "kitty"), strings.Contains(prog, "ghostty"):
		return kittyPreview(enc), true
	case strings.Contains(prog, "wezterm"), strings.Contains(term, "wezterm"):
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
