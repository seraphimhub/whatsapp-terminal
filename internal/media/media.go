package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"wa/internal/util"

	"wa/internal/storage"
)

const defaultMaxMediaSize = 64 << 20 // 64 MB

// maxMediaBytes is the largest file accepted for upload or download. It can
// be changed with WA_MAX_MEDIA_MB.
func maxMediaBytes() int64 {
	if v := strings.TrimSpace(os.Getenv("WA_MAX_MEDIA_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return int64(n) << 20
		}
	}
	return defaultMaxMediaSize
}

var blockedExtensions = map[string]bool{
	".exe": true, ".bat": true, ".cmd": true, ".com": true, ".msi": true,
	".scr": true, ".pif": true, ".sh": true, ".ps1": true, ".vbs": true,
	".js": true, ".jar": true, ".app": true, ".dll": true, ".lnk": true,
}

var blockedMimes = map[string]bool{
	"application/x-msdownload":    true,
	"application/x-dosexec":       true,
	"application/x-executable":    true,
	"application/x-sh":            true,
	"application/x-mach-binary":   true,
	"application/x-msdos-program": true,
	"application/x-shellscript":   true,
	"application/x-ms-shortcut":   true,
}

// resolveMime detects the real media type from content and only trusts the
// file extension when the content is generic. An extension can never make a
// non-image file pass as an image.
func resolveMime(path string, data []byte) string {
	sniffed := strings.Split(http.DetectContentType(data), ";")[0]
	ext := strings.ToLower(filepath.Ext(path))
	extMime := ""
	if mt := mime.TypeByExtension(ext); mt != "" {
		extMime = strings.Split(mt, ";")[0]
	}
	if sniffed != "" && sniffed != "application/octet-stream" && sniffed != "text/plain" {
		return sniffed
	}
	if extMime != "" {
		return extMime
	}
	return sniffed
}

// prepareOutgoingFile validates a file before upload: regular file, size
// limit, safe name, real MIME type, and blocked executable types.
func prepareOutgoingFile(path string) (data []byte, mimeType, name string, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, "", "", fmt.Errorf("path file kosong")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, "", "", fmt.Errorf("gagal membaca file: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, "", "", fmt.Errorf("file symlink tidak didukung; gunakan file asli")
	}
	if !info.Mode().IsRegular() {
		return nil, "", "", fmt.Errorf("bukan file biasa")
	}
	if info.Size() == 0 {
		return nil, "", "", fmt.Errorf("file kosong")
	}
	if info.Size() > maxMediaBytes() {
		return nil, "", "", fmt.Errorf("file terlalu besar (maks %d MB)", maxMediaBytes()>>20)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, "", "", fmt.Errorf("gagal membaca file: %w", err)
	}
	mimeType = resolveMime(path, data)
	if blockedMimes[mimeType] {
		return nil, "", "", fmt.Errorf("tipe file berbahaya tidak diizinkan: %s", mimeType)
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	if blockedExtensions[ext] {
		return nil, "", "", fmt.Errorf("ekstensi file berbahaya tidak diizinkan: %s", ext)
	}
	name = sanitizeFilePart(base)
	if name == "" {
		name = "file"
	}
	return data, mimeType, name, nil
}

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

const maxThumbBytes = 96 * 1024

// mediaThumb extracts the small preview image embedded in a media message.
// It is stored separately from Raw so the chat can draw media before download.
func mediaThumb(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	var data []byte
	if im := m.GetImageMessage(); im != nil {
		data = im.GetJPEGThumbnail()
	}
	if len(data) == 0 {
		if vm := m.GetVideoMessage(); vm != nil {
			data = vm.GetJPEGThumbnail()
		}
	}
	if len(data) == 0 {
		if dm := m.GetDocumentMessage(); dm != nil {
			data = dm.GetJPEGThumbnail()
		}
	}
	if len(data) == 0 {
		if sm := m.GetStickerMessage(); sm != nil {
			data = sm.GetPngThumbnail()
		}
	}
	if len(data) == 0 || len(data) > maxThumbBytes {
		return ""
	}
	return base64.StdEncoding.EncodeToString(data)
}

// thumbFromImageBytes makes a small JPEG thumbnail for media sent from disk.
func thumbFromImageBytes(data []byte) string {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}
	const maxDim = 240
	tw, th := w, h
	if w > maxDim || h > maxDim {
		if w >= h {
			tw = maxDim
			th = util.MaxInt(1, h*maxDim/w)
		} else {
			th = maxDim
			tw = util.MaxInt(1, w*maxDim/h)
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		sy := b.Min.Y + y*h/th
		for x := 0; x < tw; x++ {
			sx := b.Min.X + x*w/tw
			dst.Set(x, y, img.At(sx, sy))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 75}); err != nil {
		return ""
	}
	if buf.Len() == 0 || buf.Len() > maxThumbBytes {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// Downloader downloads the attachment described by a parsed WhatsApp media
// message. The caller supplies the connected client.
type Downloader func(ctx context.Context, downloadable whatsmeow.DownloadableMessage) ([]byte, error)

func downloadMediaBytes(ctx context.Context, msg storage.Msg, dl Downloader) ([]byte, mediaPart, error) {
	if dl == nil {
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
	content, err := dl(dlCtx, part.msg)
	if err != nil {
		return nil, mediaPart{}, fmt.Errorf("gagal mengunduh media: %w", err)
	}
	if int64(len(content)) > maxMediaBytes() {
		return nil, mediaPart{}, fmt.Errorf("media terlalu besar (maks %d MB)", maxMediaBytes()>>20)
	}
	if len(content) == 0 {
		return nil, mediaPart{}, fmt.Errorf("media kosong")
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

func mediaIndices(chat *storage.Chat) []int {
	if chat == nil {
		return nil
	}
	var out []int
	for i, msg := range chat.Messages {
		if msg.Raw != "" || msg.Thumb != "" || msg.MediaPath != "" {
			out = append(out, i)
		}
	}
	return out
}

// DownloadMedia downloads a stored media message and saves it under dir. It
// never overwrites an existing file.
func DownloadMedia(ctx context.Context, msg storage.Msg, dir string, dl Downloader) (string, error) {
	content, part, err := downloadMediaBytes(ctx, msg, dl)
	if err != nil {
		return "", err
	}
	return saveMediaFile(dir, mediaFileName(msg, part), content)
}

// saveMediaFile writes media inside dir with an owner-only atomic write and
// never overwrites an existing file.
func saveMediaFile(dir, name string, content []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("gagal membuat folder media: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	clean := sanitizeFilePart(filepath.Base(name))
	if clean == "" || clean == "." || clean == ".." {
		clean = "media"
	}
	target := filepath.Join(dir, clean)
	if filepath.Dir(target) != filepath.Clean(dir) {
		return "", fmt.Errorf("nama file tidak aman")
	}
	// Pick a new name when the file already exists. O_EXCL makes the check and
	// file creation one atomic step.
	for i := 0; i < 1000; i++ {
		candidate := target
		if i > 0 {
			ext := filepath.Ext(clean)
			base := strings.TrimSuffix(clean, ext)
			candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
		}
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("gagal menyimpan media: %w", err)
		}
		if _, werr := f.Write(content); werr != nil {
			f.Close()
			_ = os.Remove(candidate)
			return "", fmt.Errorf("gagal menyimpan media: %w", werr)
		}
		if serr := f.Sync(); serr != nil {
			f.Close()
			_ = os.Remove(candidate)
			return "", fmt.Errorf("gagal menyimpan media: %w", serr)
		}
		if cerr := f.Close(); cerr != nil {
			_ = os.Remove(candidate)
			return "", fmt.Errorf("gagal menyimpan media: %w", cerr)
		}
		return candidate, nil
	}
	return "", fmt.Errorf("terlalu banyak file dengan nama yang sama")
}

func mediaFileName(msg storage.Msg, part mediaPart) string {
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
	const maxNameRunes = 120
	count := 0
	for _, r := range s {
		if r == 0 || r == 127 {
			continue
		}
		switch {
		case r < 32:
			continue
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
		count++
		if count >= maxNameRunes {
			break
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" || out == "." || out == ".." {
		return ""
	}
	return out
}

// Exported helpers used by the application and other packages.
func MaxMediaBytes() int64                        { return maxMediaBytes() }
func ResolveMime(path string, data []byte) string { return resolveMime(path, data) }
func PrepareOutgoingFile(path string) ([]byte, string, string, error) {
	return prepareOutgoingFile(path)
}
func RawMedia(m *waE2E.Message) string       { return rawMedia(m) }
func MediaThumb(m *waE2E.Message) string     { return mediaThumb(m) }
func ThumbFromImageBytes(data []byte) string { return thumbFromImageBytes(data) }
func MediaIndices(chat *storage.Chat) []int  { return mediaIndices(chat) }
func SaveMediaFile(dir, name string, content []byte) (string, error) {
	return saveMediaFile(dir, name, content)
}
func SanitizeFilePart(s string) string { return sanitizeFilePart(s) }
