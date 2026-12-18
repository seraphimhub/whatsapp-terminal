package storage

import "strings"

// MediaInfo describes a placeholder label stored in a message text for
// non-text messages, such as "[gambar] caption".
type MediaInfo struct {
	Kind    string
	Label   string
	Caption string
}

// DescribeMedia recognizes placeholder labels used for non-text messages.
func DescribeMedia(text string) (MediaInfo, bool) {
	switch {
	case strings.HasPrefix(text, "[gambar]"):
		return MediaInfo{Kind: "gambar", Label: "🖼 Gambar", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[gambar]"))}, true
	case strings.HasPrefix(text, "[video]"):
		return MediaInfo{Kind: "video", Label: "🎬 Video", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[video]"))}, true
	case strings.HasPrefix(text, "[audio]"):
		return MediaInfo{Kind: "audio", Label: "🎵 Audio", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[audio]"))}, true
	case strings.HasPrefix(text, "[stiker]"):
		return MediaInfo{Kind: "stiker", Label: "🌟 Stiker", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[stiker]"))}, true
	case strings.HasPrefix(text, "[dokumen:"):
		rest := strings.TrimPrefix(text, "[dokumen:")
		name, caption, _ := strings.Cut(rest, "]")
		name = strings.TrimSpace(name)
		label := "📄 Dokumen"
		if name != "" {
			label = "📄 " + name
		}
		return MediaInfo{Kind: "dokumen", Label: label, Caption: strings.TrimSpace(caption)}, true
	case strings.HasPrefix(text, "[lokasi]"):
		return MediaInfo{Kind: "lokasi", Label: "📍 Lokasi", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[lokasi]"))}, true
	case strings.HasPrefix(text, "[kontak]"):
		return MediaInfo{Kind: "kontak", Label: "👤 Kontak", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[kontak]"))}, true
	case strings.HasPrefix(text, "[poll]"):
		return MediaInfo{Kind: "poll", Label: "📊 Poll", Caption: strings.TrimSpace(strings.TrimPrefix(text, "[poll]"))}, true
	}
	if text == "[media]" {
		return MediaInfo{Kind: "media", Label: "📎 Media"}, true
	}
	return MediaInfo{}, false
}

// MessageDisplayText returns the display text for a message, showing a media
// label and caption instead of the raw placeholder.
func MessageDisplayText(msg Msg) string {
	if info, ok := DescribeMedia(msg.Text); ok {
		if info.Caption != "" {
			return info.Label + " " + info.Caption
		}
		return info.Label
	}
	return msg.Text
}
