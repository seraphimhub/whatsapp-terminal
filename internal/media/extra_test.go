package media

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestRawMediaStripsThumbnail(t *testing.T) {
	img := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Mimetype:      proto.String("image/jpeg"),
		DirectPath:    proto.String("/d"),
		MediaKey:      []byte("0123456789abcdef"),
		JPEGThumbnail: []byte("thumb"),
		ContextInfo:   &waE2E.ContextInfo{StanzaID: proto.String("x")},
	}}
	raw := rawMedia(img)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("invalid raw media: %v", err)
	}
	var parsed waE2E.Message
	if err := proto.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(parsed.GetImageMessage().GetJPEGThumbnail()) != 0 || parsed.GetImageMessage().GetContextInfo() != nil {
		t.Fatal("thumbnail and context should be stripped")
	}
	if len(img.GetImageMessage().GetJPEGThumbnail()) == 0 {
		t.Fatal("original message should not be mutated")
	}
}

func TestTerminalPreview(t *testing.T) {
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("TERM_PROGRAM", "")
	out, ok := terminalPreview([]byte("abc"))
	if !ok || !strings.HasPrefix(out, "\x1b_Gf=100") {
		t.Fatalf("expected kitty preview, ok=%v out=%q", ok, out)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	out, ok = terminalPreview([]byte("abc"))
	if !ok || !strings.HasPrefix(out, "\x1b]1337;File=inline=1") {
		t.Fatalf("expected WezTerm preview, ok=%v out=%q", ok, out)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	if _, ok := terminalPreview([]byte("abc")); ok {
		t.Fatal("plain terminal should not support inline preview")
	}
}

func TestPreviewProtocolControlsTerminalPreview(t *testing.T) {
	cases := []struct {
		term    string
		program string
		mode    string
	}{
		{"xterm-kitty", "", "kitty"},
		{"xterm-256color", "ghostty", "kitty"},
		{"xterm-256color", "WezTerm", "iterm2"},
		{"xterm-sixel", "", "sixel"},
		{"xterm-256color", "", "ansi"},
	}
	for _, tc := range cases {
		t.Setenv("TERM", tc.term)
		t.Setenv("TERM_PROGRAM", tc.program)
		if got := previewProtocol(); got != tc.mode {
			t.Fatalf("TERM=%q TERM_PROGRAM=%q protocol=%q, want %q", tc.term, tc.program, got, tc.mode)
		}
		_, ok := terminalPreview([]byte("abc"))
		wantOK := tc.mode == "kitty" || tc.mode == "iterm2"
		if ok != wantOK {
			t.Fatalf("TERM=%q TERM_PROGRAM=%q terminalPreview ok=%v, want %v", tc.term, tc.program, ok, wantOK)
		}
	}
}

func TestPrepareOutgoingFileValidation(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "foto.txt")
	if err := os.WriteFile(good, []byte("halo dunia ini file teks"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, mime, name, err := prepareOutgoingFile(good)
	if err != nil || len(data) == 0 || name != "foto.txt" || !strings.HasPrefix(mime, "text/") {
		t.Fatalf("unexpected result: mime=%q name=%q err=%v", mime, name, err)
	}
	empty := filepath.Join(dir, "kosong.txt")
	_ = os.WriteFile(empty, nil, 0o600)
	if _, _, _, err := prepareOutgoingFile(empty); err == nil {
		t.Fatal("empty file should be rejected")
	}
	exe := filepath.Join(dir, "virus.exe")
	_ = os.WriteFile(exe, []byte("MZ data"), 0o600)
	if _, _, _, err := prepareOutgoingFile(exe); err == nil {
		t.Fatal("executable extension should be rejected")
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(good, link); err == nil {
		if _, _, _, err := prepareOutgoingFile(link); err == nil {
			t.Fatal("symlink should be rejected")
		}
	}
	t.Setenv("WA_MAX_MEDIA_MB", "1")
	big := filepath.Join(dir, "besar.bin")
	_ = os.WriteFile(big, bytes.Repeat([]byte{1}, 2<<20), 0o600)
	if _, _, _, err := prepareOutgoingFile(big); err == nil {
		t.Fatal("oversized file should be rejected")
	}
}

func TestResolveMimeDoesNotTrustExtension(t *testing.T) {
	data := []byte("%PDF-1.4 fake pdf content")
	if got := resolveMime("foto.jpg", data); got == "image/jpeg" {
		t.Fatalf("extension must not make non-image data an image, got %q", got)
	}
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0}
	if got := resolveMime("file.bin", png); got != "image/png" {
		t.Fatalf("sniffed mime = %q, want image/png", got)
	}
}

func TestSaveMediaFileNeverOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media")
	p1, err := saveMediaFile(dir, "foto.jpg", []byte("satu"))
	if err != nil {
		t.Fatal(err)
	}
	p2, err := saveMediaFile(dir, "foto.jpg", []byte("dua"))
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatal("second save must not overwrite the first file")
	}
	b1, _ := os.ReadFile(p1)
	if string(b1) != "satu" {
		t.Fatalf("first file changed: %q", b1)
	}
	info, err := os.Stat(p2)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("media permissions = %o, want 600", info.Mode().Perm())
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("media dir permissions = %o, want 700", info.Mode().Perm())
	}
}

func FuzzSanitizeFilePart(f *testing.F) {
	f.Add("laporan.pdf")
	f.Add("../../etc/passwd")
	f.Add("nama dengan spasi & unicode ✨.txt")
	f.Add("\x00\x01..\\..\\evil")
	f.Fuzz(func(t *testing.T, s string) {
		out := sanitizeFilePart(s)
		if strings.ContainsAny(out, "/\\\x00") {
			t.Fatalf("unsafe output %q for input %q", out, s)
		}
		if out == "." || out == ".." {
			t.Fatalf("dot output for input %q", s)
		}
	})
}
