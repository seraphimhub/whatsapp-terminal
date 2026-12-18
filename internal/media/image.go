package media

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"

	"wa/internal/util"
)

// imageMeta describes the original downloaded image file.
type imageMeta struct {
	Format string
	Width  int
	Height int
	Size   int
}

func imageInfo(data []byte) imageMeta {
	meta := imageMeta{Size: len(data)}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		meta.Format = format
		meta.Width = cfg.Width
		meta.Height = cfg.Height
	}
	return meta
}

// jpegOrientation reads the EXIF orientation tag (1..8) from JPEG data.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			break
		}
		marker := data[i+1]
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		if i+4 > len(data) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if segLen < 2 || i+2+segLen > len(data) {
			break
		}
		seg := data[i+4 : i+2+segLen]
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			return exifOrientation(seg[6:])
		}
		i += 2 + segLen
	}
	return 1
}

func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd < 0 || ifd+2 > len(tiff) {
		return 1
	}
	n := int(order.Uint16(tiff[ifd : ifd+2]))
	for i := 0; i < n; i++ {
		off := ifd + 2 + i*12
		if off+12 > len(tiff) {
			break
		}
		tag := order.Uint16(tiff[off : off+2])
		if tag == 0x0112 {
			v := int(order.Uint16(tiff[off+8 : off+10]))
			if v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

// applyOrientation rotates/flips the image according to EXIF orientation.
func applyOrientation(img image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func decodeOriented(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return applyOrientation(img, jpegOrientation(data)), nil
}

// renderImageFile renders a saved original image as ANSI half blocks. The
// decoded result is cached per path and size.
func renderImageFile(path string, cols, rows int) []string {
	if path == "" || cols < 4 || rows < 1 {
		return nil
	}
	key := fmt.Sprintf("file:%s:%d:%d", path, cols, rows)
	if cached, ok := thumbCache.Load(key); ok {
		return cached.([]string)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	img, err := decodeOriented(data)
	if err != nil {
		return nil
	}
	lines := thumbLines(img, cols, rows)
	if len(lines) > 0 {
		cacheThumb(key, lines)
	}
	return lines
}

func previewProtocol() string {
	term := strings.ToLower(os.Getenv("TERM"))
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch {
	case strings.Contains(term, "kitty"), strings.Contains(prog, "ghostty"):
		return "kitty"
	case strings.Contains(prog, "wezterm"), strings.Contains(term, "wezterm"):
		return "iterm2"
	case strings.Contains(term, "sixel"), strings.Contains(prog, "foot"), strings.Contains(prog, "mlterm"), strings.Contains(prog, "contour"):
		return "sixel"
	}
	return "ansi"
}

// previewImage renders an image with the best protocol the terminal supports.
// It always returns a usable representation: Kitty, iTerm2-compatible (WezTerm),
// Sixel, or ANSI half blocks. Aspect ratio is preserved in every mode.
func previewImage(data []byte, cols, rows int) (content, mode string, ok bool) {
	img, err := decodeOriented(data)
	if err != nil {
		return "", "", false
	}
	if cols < 8 {
		cols = 8
	}
	if rows < 4 {
		rows = 4
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return "", "", false
	}
	mode = previewProtocol()
	switch mode {
	case "kitty", "iterm2":
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return "", "", false
		}
		enc := base64.StdEncoding.EncodeToString(buf.Bytes())
		if mode == "kitty" {
			return kittyPreviewSized(enc, cols, rows), mode, true
		}
		return fmt.Sprintf("\x1b]1337;File=inline=1;preserveAspectRatio=1;width=%d;height=%d:%s\x07", cols, rows, enc), mode, true
	case "sixel":
		return encodeSixel(img, cols, rows), mode, true
	}
	lines := thumbLines(img, cols, rows)
	if len(lines) == 0 {
		return "", "", false
	}
	return strings.Join(lines, "\n"), "ansi", true
}

func kittyPreviewSized(enc string, cols, rows int) string {
	const chunk = 4096
	var b strings.Builder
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
			fmt.Fprintf(&b, "\x1b_Gf=100,a=T,c=%d,r=%d,m=%d;%s\x1b\\", cols, rows, more, part)
			first = false
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, part)
		}
	}
	return b.String()
}

// encodeSixel converts an image to a Sixel sequence using a 6x6x6 color cube.
// It samples the image to fit the requested cell box while keeping aspect.
func encodeSixel(img image.Image, cols, rows int) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	tw, th := w, h
	if tw > cols {
		tw = cols
		th = util.MaxInt(1, h*tw/w)
	}
	if th > rows*2 {
		th = rows * 2
		tw = util.MaxInt(1, w*th/h)
	}
	if tw > cols {
		tw = cols
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	// Sample into a small RGB grid.
	grid := make([][3]uint8, tw*th)
	for y := 0; y < th; y++ {
		sy := b.Min.Y + y*h/th
		for x := 0; x < tw; x++ {
			sx := b.Min.X + x*w/tw
			r, g, bl, _ := img.At(sx, sy).RGBA()
			grid[y*tw+x] = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)}
		}
	}
	// Quantize to 6 levels per channel.
	quant := func(c uint8) int {
		return int(c) * 5 / 255
	}
	idx := func(c [3]uint8) int {
		return quant(c[0])*36 + quant(c[1])*6 + quant(c[2])
	}
	used := map[int]bool{}
	for _, c := range grid {
		used[idx(c)] = true
	}
	var sb strings.Builder
	sb.WriteString("\x1bPq")
	fmt.Fprintf(&sb, "\"1;1;%d;%d", tw, th)
	for ci := 0; ci < 216; ci++ {
		if !used[ci] {
			continue
		}
		r := (ci / 36) * 255 / 5
		g := ((ci / 6) % 6) * 255 / 5
		bl := (ci % 6) * 255 / 5
		fmt.Fprintf(&sb, "#%d;2;%d;%d;%d", ci, r*100/255, g*100/255, bl*100/255)
	}
	for band := 0; band < th; band += 6 {
		for ci := 0; ci < 216; ci++ {
			if !used[ci] {
				continue
			}
			var row strings.Builder
			any := false
			for x := 0; x < tw; x++ {
				bits := 0
				for dy := 0; dy < 6; dy++ {
					y := band + dy
					if y >= th {
						continue
					}
					if idx(grid[y*tw+x]) == ci {
						bits |= 1 << dy
					}
				}
				if bits != 0 {
					any = true
				}
				row.WriteByte(byte('?' + bits))
			}
			if !any {
				continue
			}
			fmt.Fprintf(&sb, "#%d", ci)
			s := row.String()
			for i := 0; i < len(s); {
				j := i + 1
				for j < len(s) && s[j] == s[i] {
					j++
				}
				if j-i > 3 {
					fmt.Fprintf(&sb, "!%d%c", j-i, s[i])
				} else {
					sb.WriteString(s[i:j])
				}
				i = j
			}
			sb.WriteByte('$')
		}
		sb.WriteByte('-')
	}
	sb.WriteString("\x1b\\")
	return sb.String()
}

// Exported helpers used by the UI and preview code.
func RenderImageFile(path string, cols, rows int) []string { return renderImageFile(path, cols, rows) }
func PreviewImage(data []byte, cols, rows int) (string, string, bool) {
	return previewImage(data, cols, rows)
}

type ImageMeta = imageMeta

func ImageInfo(data []byte) ImageMeta { return imageInfo(data) }
func JPEGOrientation(data []byte) int { return jpegOrientation(data) }
func ApplyOrientation(img image.Image, orientation int) image.Image {
	return applyOrientation(img, orientation)
}
func DecodeOriented(data []byte) (image.Image, error) { return decodeOriented(data) }
