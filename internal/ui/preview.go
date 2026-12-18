package ui

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/util"

	"wa/internal/media"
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
	if !env.ClientReady() {
		if msg.MediaPath != "" {
			if content, err := os.ReadFile(msg.MediaPath); err == nil && len(content) > 0 {
				data = content
				path = msg.MediaPath
				meta := media.ImageInfo(data)
				note = fmt.Sprintf("%s %dx%d · %.1f KB · %s", strings.ToUpper(meta.Format), meta.Width, meta.Height, float64(meta.Size)/1024, path)
			}
		}
		if len(data) == 0 {
			if msg.Thumb == "" {
				return StatusMsg{Text: "Pratinjau butuh koneksi WhatsApp"}
			}
			b, err := base64.StdEncoding.DecodeString(msg.Thumb)
			if err != nil {
				return StatusMsg{Text: "gagal membaca thumbnail: " + err.Error()}
			}
			data = b
			note = "Pratinjau thumbnail (mode demo/offline)"
		}
	} else {
		saved, err := env.DownloadMedia(context.Background(), msg)
		if err != nil {
			return StatusMsg{Text: err.Error()}
		}
		path = saved
		env.Store().SetMediaPathByID(msg.ID, path)
		if !strings.HasPrefix(msg.Text, "[gambar]") && !strings.HasPrefix(msg.Text, "[stiker]") {
			return StatusMsg{Text: "Media disimpan: " + path}
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return StatusMsg{Text: "gagal membaca media: " + err.Error()}
		}
		data = content
		meta := media.ImageInfo(data)
		note = fmt.Sprintf("%s %dx%d · %.1f KB · %s", strings.ToUpper(meta.Format), meta.Width, meta.Height, float64(meta.Size)/1024, path)
	}
	cols := util.MinInt(80, util.MaxInt(20, width-12))
	rows := util.MinInt(32, util.MaxInt(6, height-12))
	content, mode, ok := media.PreviewImage(data, cols, rows)
	if !ok {
		if path != "" {
			return StatusMsg{Text: "Pratinjau tidak didukung untuk file ini. File: " + path}
		}
		return StatusMsg{Text: "Pratinjau penuh tidak didukung di terminal ini"}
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
