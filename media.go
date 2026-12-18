package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

const mediaDir = "media"

type mediaPart struct {
	msg  whatsmeow.DownloadableMessage
	kind string
	name string
	ext  string
}

// findMediaPart returns the downloadable attachment inside a WhatsApp message.
func findMediaPart(m *waE2E.Message) (mediaPart, bool) {
	if m == nil {
		return mediaPart{}, false
	}
	if im := m.GetImageMessage(); im != nil {
		return mediaPart{msg: im, kind: "gambar", ext: extForMime(im.GetMimetype(), ".jpg")}, true
	}
	if vm := m.GetVideoMessage(); vm != nil {
		return mediaPart{msg: vm, kind: "video", ext: extForMime(vm.GetMimetype(), ".mp4")}, true
	}
	if am := m.GetAudioMessage(); am != nil {
		return mediaPart{msg: am, kind: "audio", ext: extForMime(am.GetMimetype(), ".ogg")}, true
	}
	if dm := m.GetDocumentMessage(); dm != nil {
		return mediaPart{msg: dm, kind: "dokumen", name: dm.GetFileName(), ext: extForMime(dm.GetMimetype(), ".bin")}, true
	}
	if sm := m.GetStickerMessage(); sm != nil {
		return mediaPart{msg: sm, kind: "stiker", ext: extForMime(sm.GetMimetype(), ".webp")}, true
	}
	return mediaPart{}, false
}

// rawMedia encodes the protobuf message for messages that carry media, so the
// attachment can be downloaded later, even after a restart.
func rawMedia(m *waE2E.Message) string {
	if _, ok := findMediaPart(m); !ok {
		return ""
	}
	clone, ok := proto.Clone(m).(*waE2E.Message)
	if !ok || clone == nil {
		clone = m
	}
	stripMediaExtras(clone)
	b, err := proto.Marshal(clone)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// stripMediaExtras drops thumbnails and context data that are not needed for
// downloading, so the stored media cache stays small.
func stripMediaExtras(m *waE2E.Message) {
	if im := m.GetImageMessage(); im != nil {
		im.JPEGThumbnail = nil
		im.ContextInfo = nil
	}
	if vm := m.GetVideoMessage(); vm != nil {
		vm.JPEGThumbnail = nil
		vm.ContextInfo = nil
	}
	if dm := m.GetDocumentMessage(); dm != nil {
		dm.JPEGThumbnail = nil
		dm.ContextInfo = nil
	}
	if sm := m.GetStickerMessage(); sm != nil {
		sm.PngThumbnail = nil
		sm.ContextInfo = nil
	}
}

func downloadMediaBytes(ctx context.Context, msg Msg) ([]byte, mediaPart, error) {
	if client == nil {
		return nil, mediaPart{}, fmt.Errorf("belum tersambung ke WhatsApp")
	}
	if msg.Raw == "" {
		return nil, mediaPart{}, fmt.Errorf("media tidak tersedia untuk pesan ini")
	}
	raw, err := base64.StdEncoding.DecodeString(msg.Raw)
	if err != nil {
		return nil, mediaPart{}, fmt.Errorf("data media rusak: %w", err)
	}
	var parsed waE2E.Message
	if err := proto.Unmarshal(raw, &parsed); err != nil {
		return nil, mediaPart{}, fmt.Errorf("data media rusak: %w", err)
	}
	part, ok := findMediaPart(&parsed)
	if !ok {
		return nil, mediaPart{}, fmt.Errorf("pesan ini tidak berisi media yang bisa diunduh")
	}
	dlCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	content, err := client.Download(dlCtx, part.msg)
	if err != nil {
		return nil, mediaPart{}, fmt.Errorf("gagal mengunduh media: %w", err)
	}
	return content, part, nil
}

func extForMime(mime, fallback string) string {
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/3gpp":
		return ".3gp"
	case "video/webm":
		return ".webm"
	case "audio/ogg", "audio/opus":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "application/pdf":
		return ".pdf"
	}
	return fallback
}

func mediaIndices(chat *Chat) []int {
	if chat == nil {
		return nil
	}
	var out []int
	for i, msg := range chat.Messages {
		if msg.Raw != "" {
			out = append(out, i)
		}
	}
	return out
}

func downloadMedia(ctx context.Context, msg Msg) (string, error) {
	content, part, err := downloadMediaBytes(ctx, msg)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return "", fmt.Errorf("gagal membuat folder media: %w", err)
	}
	path := filepath.Join(mediaDir, mediaFileName(msg, part))
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return "", fmt.Errorf("gagal menyimpan media: %w", err)
	}
	return path, nil
}

func mediaFileName(msg Msg, part mediaPart) string {
	ts := time.UnixMilli(msg.TS).Format("20060102-150405")
	base := ts
	if id := sanitizeFilePart(msg.ID); id != "" {
		if len(id) > 8 {
			id = id[:8]
		}
		base += "_" + id
	}
	if part.kind == "dokumen" && part.name != "" {
		name := sanitizeFilePart(filepath.Base(part.name))
		if name != "" && name != "." {
			if filepath.Ext(name) == "" {
				name += part.ext
			}
			return base + "_" + name
		}
	}
	return base + part.ext
}

func sanitizeFilePart(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 32:
			continue
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), ". ")
}
