package ui

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"time"

	"wa/internal/storage"
)

// NewDemoStore builds sample chats, contacts, statuses, and media for --demo.
func NewDemoStore() *storage.Store {
	dir := filepath.Join(os.TempDir(), "wa-demo")
	_ = os.MkdirAll(dir, 0o700)
	s := storage.NewStore(filepath.Join(dir, "cache.json"))
	now := time.Now()
	at := func(h, m int) int64 {
		t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		return t.UnixMilli()
	}
	yesterday := func(h, m int) int64 {
		t := time.Date(now.Year(), now.Month(), now.Day()-1, h, m, 0, 0, now.Location())
		return t.UnixMilli()
	}
	self := "0@s.whatsapp.net"

	// A real sample image file so the inline preview and full preview use an
	// actual image on disk, not a fake placeholder.
	imgPath := filepath.Join(dir, "demo-photo.jpg")
	if data, err := demoImageBytes(); err == nil {
		_ = os.WriteFile(imgPath, data, 0o600)
	}

	budi := "6281234567890@s.whatsapp.net"
	s.SetContact(budi, "Budi Santoso")
	s.AddMessage(budi, storage.Msg{ID: "d0", Sender: budi, Name: "Budi Santoso", TS: yesterday(16, 20), Text: "besok kita bahas rencana rilis ya"})
	s.AddMessage(budi, storage.Msg{ID: "d1", Sender: budi, Name: "Budi Santoso", TS: at(9, 12), Text: "halo bro, jadi rapat jam 3 sore?"})
	s.AddMessage(budi, storage.Msg{ID: "d2", FromMe: true, Sender: self, TS: at(9, 13), Text: "jadi, di ruang meeting lantai 2", Status: "read"})
	s.AddMessage(budi, storage.Msg{ID: "d3", Sender: budi, Name: "Budi Santoso", TS: at(9, 14), Text: "oke siap 👍"})
	s.SetReaction(budi, "d3", self, "👍")
	s.AddMessage(budi, storage.Msg{ID: "d4", FromMe: true, Sender: self, TS: at(9, 15), Text: "saya bawa laptop dan proyektor", Status: "delivered"})
	s.AddMessage(budi, storage.Msg{ID: "d5", Sender: budi, Name: "Budi Santoso", TS: at(9, 16), Text: "proyektornya ada di lemari ya", ReplyTo: "d4", ReplyText: "saya bawa laptop dan proyektor"})
	s.AddMessage(budi, storage.Msg{ID: "d6", Sender: budi, Name: "Budi Santoso", TS: at(9, 17), Text: "[gambar] suasana kantor", Thumb: demoThumb(), MediaPath: imgPath})
	s.AddMessage(budi, storage.Msg{ID: "d7", FromMe: true, Sender: self, TS: at(9, 18), Text: "ini pesan panjang untuk menguji pembungkusan baris di bubble chat. Semua detail rencana rilis v0.6.0 ada di dokumen, termasuk multi-akun, preview gambar, dan pencarian pesan.\n\nBaris kedua setelah baris kosong: jangan lupa cek checksum rilis sebelum update ya 🚀", Status: "read"})
	s.AddMessage(budi, storage.Msg{ID: "d8", Sender: budi, Name: "Budi Santoso", TS: at(9, 19), Text: "[dokumen: rencana-rilis.pdf] draft rencana rilis", Thumb: demoThumb()})
	s.AddMessage(budi, storage.Msg{ID: "d9", Sender: budi, Name: "Budi Santoso", TS: at(9, 20), Text: "[video] demo aplikasi", Thumb: demoThumb()})
	s.UpsertChat(budi, "Budi Santoso", 0, 0)

	kantor := "120363000000000001@g.us"
	s.SetContact("6281111111111@s.whatsapp.net", "Rina")
	s.SetContact("6282222222222@s.whatsapp.net", "Dimas")
	s.SetContact("6283333333333@s.whatsapp.net", "Pak Budi")
	s.AddMessage(kantor, storage.Msg{ID: "k1", Sender: "6281111111111@s.whatsapp.net", Name: "Rina", TS: at(8, 30), Text: "pagi semua, laporan minggu ini sudah saya update di sheet"})
	s.AddMessage(kantor, storage.Msg{ID: "k2", Sender: "6282222222222@s.whatsapp.net", Name: "Dimas", TS: at(8, 42), Text: "siap, nanti siang saya review"})
	s.SetReaction(kantor, "k1", "6282222222222@s.whatsapp.net", "👍")
	s.AddMessage(kantor, storage.Msg{ID: "k3", Sender: "6283333333333@s.whatsapp.net", Name: "Pak Budi", TS: at(9, 5), Text: "jangan lupa rapat jam 3 ya"})
	s.AddMessage(kantor, storage.Msg{ID: "k4", FromMe: true, Sender: self, TS: at(9, 6), Text: "oke, saya hadir", Status: "sent"})
	s.AddMessage(kantor, storage.Msg{ID: "k5", Sender: "6281111111111@s.whatsapp.net", Name: "Rina", TS: at(9, 7), Text: "Saya kirim foto ruangannya", ReplyTo: "k4", ReplyText: "oke, saya hadir"})
	s.AddMessage(kantor, storage.Msg{ID: "k6", Sender: "6281111111111@s.whatsapp.net", Name: "Rina", TS: at(9, 8), Text: "[gambar] ruang meeting", Thumb: demoThumb(), MediaPath: imgPath})
	s.UpsertChat(kantor, "Grup Kantor", 3, 0)

	siti := "6285712345678@s.whatsapp.net"
	s.SetContact(siti, "Siti Rahma")
	s.AddMessage(siti, storage.Msg{ID: "s1", Sender: siti, Name: "Siti Rahma", TS: at(7, 50), Text: "foto undangannya sudah jadi, nanti saya kirim"})
	s.AddMessage(siti, storage.Msg{ID: "s2", FromMe: true, Sender: self, TS: at(7, 52), Text: "oke, ditunggu", Status: "delivered"})
	s.UpsertChat(siti, "Siti Rahma", 1, 0)

	andi := "6289999999999@s.whatsapp.net"
	s.SetContact(andi, "Andi")
	s.AddMessage(andi, storage.Msg{ID: "a1", Sender: andi, Name: "Andi", TS: at(7, 10), Text: "besok jadi main futsal?"})
	s.AddMessage(andi, storage.Msg{ID: "a2", FromMe: true, Sender: self, TS: at(7, 15), Text: "jadi, jam 8 malam", Status: "read"})
	s.UpsertChat(andi, "Andi", 0, 0)

	// Sample status/story items so the story viewer can be tried in --demo.
	s.AddStatus(storage.Status{ID: "st1", Sender: budi, Name: "Budi Santoso", TS: at(8, 0), Text: "[gambar] senja di kantor", Thumb: demoThumb(), Raw: "demo-raw"})
	s.AddStatus(storage.Status{ID: "st2", Sender: siti, Name: "Siti Rahma", TS: at(8, 20), Text: "Selamat pagi semua! Semoga harinya menyenangkan ✨"})
	s.AddStatus(storage.Status{ID: "st3", Sender: andi, Name: "Andi", TS: at(8, 45), Text: "[gambar] lapangan futsal malam ini", Thumb: demoThumb(), Raw: "demo-raw"})

	return s
}

// demoImageBytes draws a real sample photo (sky, sun, hills) as JPEG.
func demoImageBytes() ([]byte, error) {
	const w, h = 640, 400
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch {
			case y < h*2/3:
				t := float64(y) / float64(h*2/3)
				c = color.RGBA{uint8(70 + 70*t), uint8(140 + 60*t), uint8(220 + 20*t), 255}
			default:
				t := float64(y-h*2/3) / float64(h-h*2/3)
				c = color.RGBA{uint8(60 - 20*t), uint8(130 - 30*t), uint8(70 - 20*t), 255}
			}
			img.Set(x, y, c)
		}
	}
	for y := 60; y < 140; y++ {
		for x := 440; x < 520; x++ {
			dx, dy := x-480, y-100
			if dx*dx+dy*dy <= 40*40 {
				img.Set(x, y, color.RGBA{255, 220, 110, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// demoThumb draws a small sample photo so the demo shows inline media preview.
func demoThumb() string {
	data, err := demoImageBytes()
	if err != nil {
		return ""
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	// Downscale to a small thumbnail for the chat list preview.
	b := img.Bounds()
	const tw, th = 160, 100
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		sy := b.Min.Y + y*b.Dy()/th
		for x := 0; x < tw; x++ {
			sx := b.Min.X + x*b.Dx()/tw
			dst.Set(x, y, img.At(sx, sy))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80}); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
