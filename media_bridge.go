package app

import (
	"context"
	"fmt"
	"image"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"

	"wa/internal/media"
	"wa/internal/storage"
)

func downloadMedia(ctx context.Context, msg storage.Msg) (string, error) {
	if client == nil {
		return "", fmt.Errorf("belum tersambung ke WhatsApp")
	}
	dl := media.Downloader(func(ctx context.Context, d whatsmeow.DownloadableMessage) ([]byte, error) {
		return client.Download(ctx, d)
	})
	return media.DownloadMedia(ctx, msg, currentMediaDir(), dl)
}

func prepareOutgoingFile(path string) ([]byte, string, string, error) {
	return media.PrepareOutgoingFile(path)
}
func rawMedia(m *waE2E.Message) string                       { return media.RawMedia(m) }
func mediaThumb(m *waE2E.Message) string                     { return media.MediaThumb(m) }
func thumbFromImageBytes(d []byte) string                    { return media.ThumbFromImageBytes(d) }
func mediaIndices(c *storage.Chat) []int                     { return media.MediaIndices(c) }
func renderThumb(b string, c, r int) []string                { return media.RenderThumb(b, c, r) }
func renderImageFile(path string, c, r int) []string         { return media.RenderImageFile(path, c, r) }
func previewImage(d []byte, c, r int) (string, string, bool) { return media.PreviewImage(d, c, r) }
func terminalPreview(d []byte) (string, bool)                { return media.TerminalPreview(d) }
func sanitizeFilePart(s string) string                       { return media.SanitizeFilePart(s) }
func maxMediaBytes() int64                                   { return media.MaxMediaBytes() }

func imageInfo(d []byte) media.ImageMeta                  { return media.ImageInfo(d) }
func jpegOrientation(d []byte) int                        { return media.JPEGOrientation(d) }
func decodeOriented(d []byte) (image.Image, error)        { return media.DecodeOriented(d) }
func applyOrientation(img image.Image, o int) image.Image { return media.ApplyOrientation(img, o) }

func describeMedia(text string) (storage.MediaInfo, bool) { return storage.DescribeMedia(text) }
func messageDisplayText(msg storage.Msg) string           { return storage.MessageDisplayText(msg) }

func resolveMime(path string, data []byte) string { return media.ResolveMime(path, data) }
func saveMediaFile(dir, name string, content []byte) (string, error) {
	return media.SaveMediaFile(dir, name, content)
}
