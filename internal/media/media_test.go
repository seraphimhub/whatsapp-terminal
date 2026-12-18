package media

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"wa/internal/storage"
)

func TestFindMediaPart(t *testing.T) {
	img := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Mimetype: proto.String("image/png")}}
	part, ok := findMediaPart(img)
	if !ok || part.kind != "gambar" || part.ext != ".png" {
		t.Fatalf("unexpected image part: %+v ok=%v", part, ok)
	}
	doc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		FileName: proto.String("laporan.pdf"),
		Mimetype: proto.String("application/pdf"),
	}}
	part, ok = findMediaPart(doc)
	if !ok || part.kind != "dokumen" || part.ext != ".pdf" || part.name != "laporan.pdf" {
		t.Fatalf("unexpected document part: %+v ok=%v", part, ok)
	}
	if _, ok := findMediaPart(&waE2E.Message{Conversation: proto.String("halo")}); ok {
		t.Fatal("text message should not be media")
	}
}

func TestRawMediaRoundTrip(t *testing.T) {
	if rawMedia(&waE2E.Message{Conversation: proto.String("halo")}) != "" {
		t.Fatal("text message should not be stored as raw media")
	}
	img := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Mimetype:   proto.String("image/jpeg"),
		DirectPath: proto.String("/dummy"),
		MediaKey:   []byte("0123456789abcdef"),
	}}
	raw := rawMedia(img)
	if raw == "" {
		t.Fatal("expected raw payload for image message")
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("invalid base64: %v", err)
	}
	var parsed waE2E.Message
	if err := proto.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, ok := findMediaPart(&parsed); !ok {
		t.Fatal("media part missing after round trip")
	}
}

func TestMediaFileNameSanitizes(t *testing.T) {
	part := mediaPart{kind: "dokumen", name: "../../etc/passwd", ext: ".pdf"}
	msg := storage.Msg{ID: "ABC1234567890", TS: 1700000000000}
	name := mediaFileName(msg, part)
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		t.Fatalf("unsafe file name: %q", name)
	}
	if !strings.HasSuffix(name, "_passwd.pdf") {
		t.Fatalf("unexpected file name: %q", name)
	}
	img := mediaPart{kind: "gambar", ext: ".jpg"}
	name = mediaFileName(msg, img)
	wantPrefix := time.UnixMilli(msg.TS).Format("20060102-150405") + "_ABC12345"
	if !strings.HasPrefix(name, wantPrefix) || !strings.HasSuffix(name, ".jpg") {
		t.Fatalf("unexpected image file name: %q", name)
	}
}

func TestMediaIndices(t *testing.T) {
	chat := &storage.Chat{Messages: []storage.Msg{
		{ID: "1", Text: "halo"},
		{ID: "2", Text: "[gambar]", Raw: "abc"},
		{ID: "3", Text: "[audio]", Raw: "def"},
	}}
	idx := mediaIndices(chat)
	if len(idx) != 2 || idx[0] != 1 || idx[1] != 2 {
		t.Fatalf("unexpected indices: %v", idx)
	}
	if got := mediaIndices(nil); len(got) != 0 {
		t.Fatalf("expected no indices for nil chat, got %v", got)
	}
}
