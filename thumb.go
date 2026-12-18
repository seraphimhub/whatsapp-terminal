package main

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"sync"
	"sync/atomic"

	"wa/internal/util"
)

var (
	thumbCache   sync.Map
	thumbEntries atomic.Int64
)

const maxThumbCacheEntries = 512

func cacheThumb(key string, lines []string) {
	if _, loaded := thumbCache.LoadOrStore(key, lines); loaded {
		return
	}
	if thumbEntries.Add(1) > maxThumbCacheEntries {
		thumbCache.Range(func(k, _ any) bool {
			thumbCache.Delete(k)
			return true
		})
		thumbEntries.Store(0)
	}
}

func thumbCacheKey(b64 string, maxCols, maxRows int) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(b64))
	return fmt.Sprintf("%x:%d:%d", h.Sum64(), maxCols, maxRows)
}

// renderThumb turns a base64 thumbnail into ANSI truecolor half-block lines.
func renderThumb(b64 string, maxCols, maxRows int) []string {
	if b64 == "" || maxCols < 4 || maxRows < 1 {
		return nil
	}
	key := thumbCacheKey(b64, maxCols, maxRows)
	if cached, ok := thumbCache.Load(key); ok {
		return cached.([]string)
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	img, err := decodeOriented(data)
	if err != nil {
		return nil
	}
	lines := thumbLines(img, maxCols, maxRows)
	if len(lines) > 0 {
		cacheThumb(key, lines)
	}
	return lines
}

func thumbLines(img image.Image, maxCols, maxRows int) []string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	tw, th := w, h
	if tw > maxCols {
		tw = maxCols
		th = util.MaxInt(1, h*tw/w)
	}
	if th > maxRows*2 {
		th = maxRows * 2
		tw = util.MaxInt(1, w*th/h)
	}
	if tw > maxCols {
		tw = maxCols
	}

	sample := func(tx, ty int) color.RGBA {
		x0 := b.Min.X + tx*w/tw
		x1 := b.Min.X + (tx+1)*w/tw
		if x1 <= x0 {
			x1 = x0 + 1
		}
		y0 := b.Min.Y + ty*h/th
		y1 := b.Min.Y + (ty+1)*h/th
		if y1 <= y0 {
			y1 = y0 + 1
		}
		var r, g, bl, n uint64
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				cr, cg, cb, _ := img.At(x, y).RGBA()
				r += uint64(cr)
				g += uint64(cg)
				bl += uint64(cb)
				n++
			}
		}
		if n == 0 {
			return color.RGBA{}
		}
		return color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 255}
	}

	var lines []string
	for ty := 0; ty < th; ty += 2 {
		var sb strings.Builder
		for tx := 0; tx < tw; tx++ {
			top := sample(tx, ty)
			bottom := top
			if ty+1 < th {
				bottom = sample(tx, ty+1)
			}
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
				top.R, top.G, top.B, bottom.R, bottom.G, bottom.B)
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}

type mediaInfo struct {
	kind    string
	label   string
	caption string
}

// describeMedia recognizes placeholder labels used for non-text messages.
func describeMedia(text string) (mediaInfo, bool) {
	switch {
	case strings.HasPrefix(text, "[gambar]"):
		return mediaInfo{kind: "gambar", label: "🖼 Gambar", caption: strings.TrimSpace(strings.TrimPrefix(text, "[gambar]"))}, true
	case strings.HasPrefix(text, "[video]"):
		return mediaInfo{kind: "video", label: "🎬 Video", caption: strings.TrimSpace(strings.TrimPrefix(text, "[video]"))}, true
	case strings.HasPrefix(text, "[audio]"):
		return mediaInfo{kind: "audio", label: "🎵 Audio", caption: strings.TrimSpace(strings.TrimPrefix(text, "[audio]"))}, true
	case strings.HasPrefix(text, "[stiker]"):
		return mediaInfo{kind: "stiker", label: "🌟 Stiker", caption: strings.TrimSpace(strings.TrimPrefix(text, "[stiker]"))}, true
	case strings.HasPrefix(text, "[dokumen:"):
		rest := strings.TrimPrefix(text, "[dokumen:")
		name, caption, _ := strings.Cut(rest, "]")
		name = strings.TrimSpace(name)
		label := "📄 Dokumen"
		if name != "" {
			label = "📄 " + name
		}
		return mediaInfo{kind: "dokumen", label: label, caption: strings.TrimSpace(caption)}, true
	case strings.HasPrefix(text, "[lokasi]"):
		return mediaInfo{kind: "lokasi", label: "📍 Lokasi", caption: strings.TrimSpace(strings.TrimPrefix(text, "[lokasi]"))}, true
	case strings.HasPrefix(text, "[kontak]"):
		return mediaInfo{kind: "kontak", label: "👤 Kontak", caption: strings.TrimSpace(strings.TrimPrefix(text, "[kontak]"))}, true
	case strings.HasPrefix(text, "[poll]"):
		return mediaInfo{kind: "poll", label: "📊 Poll", caption: strings.TrimSpace(strings.TrimPrefix(text, "[poll]"))}, true
	}
	if text == "[media]" {
		return mediaInfo{kind: "media", label: "📎 Media"}, true
	}
	return mediaInfo{}, false
}

func messageDisplayText(msg Msg) string {
	if info, ok := describeMedia(msg.Text); ok {
		if info.caption != "" {
			return info.label + " " + info.caption
		}
		return info.label
	}
	return msg.Text
}
