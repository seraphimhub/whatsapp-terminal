package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageOrientationAndPreviewFallback(t *testing.T) {
	data := testJPEG(t, 40, 20)
	if got := jpegOrientation(data); got != 1 {
		t.Fatalf("orientation without EXIF = %d", got)
	}
	// EXIF orientation 6 rotates 90 degrees, swapping width and height.
	img, err := decodeOriented(data)
	if err != nil {
		t.Fatal(err)
	}
	rot := applyOrientation(img, 6)
	if rot.Bounds().Dx() != 20 || rot.Bounds().Dy() != 40 {
		t.Fatalf("rotation did not swap dimensions: %v", rot.Bounds())
	}
	meta := imageInfo(data)
	if meta.Format != "jpeg" || meta.Width != 40 || meta.Height != 20 || meta.Size == 0 {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")
	content, mode, ok := previewImage(data, 40, 20)
	if !ok || mode != "ansi" || !strings.Contains(content, "▀") {
		t.Fatalf("ansi fallback failed: ok=%v mode=%q", ok, mode)
	}
	lines := strings.Split(content, "\n")
	if len(lines) > 20 {
		t.Fatalf("preview exceeded row limit: %d", len(lines))
	}

	t.Setenv("TERM", "xterm-kitty")
	content, mode, ok = previewImage(data, 40, 20)
	if !ok || mode != "kitty" || !strings.HasPrefix(content, "\x1b_Gf=100") {
		t.Fatalf("kitty preview failed: ok=%v mode=%q", ok, mode)
	}

	t.Setenv("TERM", "foot")
	t.Setenv("TERM_PROGRAM", "foot")
	content, mode, ok = previewImage(data, 40, 20)
	if !ok || mode != "sixel" || !strings.HasPrefix(content, "\x1bPq") {
		t.Fatalf("sixel preview failed: ok=%v mode=%q", ok, mode)
	}

	if _, _, ok := previewImage([]byte("not an image"), 40, 20); ok {
		t.Fatal("corrupted image should not preview")
	}
}

func TestPreviewImageFileAndAspect(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wide.jpg")
	if err := os.WriteFile(path, testJPEG(t, 200, 50), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := renderImageFile(path, 30, 10)
	if len(lines) == 0 || len(lines) > 10 {
		t.Fatalf("unexpected line count: %d", len(lines))
	}
	// Wide image should use full width but fewer rows, preserving aspect.
	if len(lines) >= 10 {
		t.Fatalf("wide image should not fill all rows: %d", len(lines))
	}
}
