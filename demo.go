package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"time"
)

func newDemoStore() *Store {
	s := NewStore(filepath.Join(os.TempDir(), "wa-demo", "cache.json"))
	now := time.Now()
	at := func(h, m int) int64 {
		t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		return t.UnixMilli()
	}
	self := "0@s.whatsapp.net"

	budi := "6281234567890@s.whatsapp.net"
	s.AddMessage(budi, Msg{ID: "d1", Sender: budi, Name: "Budi Santoso", TS: at(9, 12), Text: "halo bro, jadi rapat jam 3 sore?"})
	s.AddMessage(budi, Msg{ID: "d2", FromMe: true, Sender: self, TS: at(9, 13), Text: "jadi, di ruang meeting lantai 2", Status: "read"})
	s.AddMessage(budi, Msg{ID: "d3", Sender: budi, Name: "Budi Santoso", TS: at(9, 14), Text: "oke siap"})
	s.SetReaction(budi, "d3", self, "👍")
	s.AddMessage(budi, Msg{ID: "d4", FromMe: true, Sender: self, TS: at(9, 15), Text: "saya bawa laptop dan proyektor", Status: "delivered"})
	s.AddMessage(budi, Msg{ID: "d5", Sender: budi, Name: "Budi Santoso", TS: at(9, 16), Text: "proyektornya ada di lemari ya", ReplyTo: "d4", ReplyText: "saya bawa laptop dan proyektor"})
	s.AddMessage(budi, Msg{ID: "d6", Sender: budi, Name: "Budi Santoso", TS: at(9, 17), Text: "[gambar] suasana kantor", Thumb: demoThumb()})
	s.UpsertChat(budi, "Budi Santoso", 0, 0)

	kantor := "120363000000000001@g.us"
	s.AddMessage(kantor, Msg{ID: "k1", Sender: "6281111111111@s.whatsapp.net", Name: "Rina", TS: at(8, 30), Text: "pagi semua, laporan minggu ini sudah saya update di sheet"})
	s.AddMessage(kantor, Msg{ID: "k2", Sender: "6282222222222@s.whatsapp.net", Name: "Dimas", TS: at(8, 42), Text: "siap, nanti siang saya review"})
	s.SetReaction(kantor, "k1", "6282222222222@s.whatsapp.net", "👍")
	s.AddMessage(kantor, Msg{ID: "k3", Sender: "6283333333333@s.whatsapp.net", Name: "Budi Santoso", TS: at(9, 5), Text: "jangan lupa rapat jam 3 ya"})
	s.AddMessage(kantor, Msg{ID: "k4", FromMe: true, Sender: self, TS: at(9, 6), Text: "oke, saya hadir", Status: "sent"})
	s.UpsertChat(kantor, "Grup Kantor", 3, 0)

	siti := "6285712345678@s.whatsapp.net"
	s.AddMessage(siti, Msg{ID: "s1", Sender: siti, Name: "Siti Rahma", TS: at(7, 50), Text: "foto undangannya sudah jadi, nanti saya kirim"})
	s.AddMessage(siti, Msg{ID: "s2", FromMe: true, Sender: self, TS: at(7, 52), Text: "oke, ditunggu", Status: "delivered"})
	s.UpsertChat(siti, "Siti Rahma", 1, 0)

	andi := "6289999999999@s.whatsapp.net"
	s.AddMessage(andi, Msg{ID: "a1", Sender: andi, Name: "Andi", TS: at(7, 10), Text: "besok jadi main futsal?"})
	s.AddMessage(andi, Msg{ID: "a2", FromMe: true, Sender: self, TS: at(7, 15), Text: "jadi, jam 8 malam", Status: "read"})
	s.UpsertChat(andi, "Andi", 0, 0)

	// Sample status/story items so the story viewer can be tried in --demo.
	s.AddStatus(Status{ID: "st1", Sender: budi, Name: "Budi Santoso", TS: at(8, 0), Text: "[gambar] senja di kantor", Thumb: demoThumb(), Raw: "demo-raw"})
	s.AddStatus(Status{ID: "st2", Sender: siti, Name: "Siti Rahma", TS: at(8, 20), Text: "Selamat pagi semua! Semoga harinya menyenangkan ✨"})
	s.AddStatus(Status{ID: "st3", Sender: andi, Name: "Andi", TS: at(8, 45), Text: "[gambar] lapangan futsal malam ini", Thumb: demoThumb(), Raw: "demo-raw"})

	return s
}

// demoThumb draws a small sample photo so the demo shows inline media preview.
func demoThumb() string {
	const w, h = 160, 96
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
	for y := 18; y < 42; y++ {
		for x := 112; x < 136; x++ {
			dx, dy := x-124, y-30
			if dx*dx+dy*dy <= 12*12 {
				img.Set(x, y, color.RGBA{255, 220, 110, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
