package main

import (
	"strings"
	"testing"
)

func TestUpdateNoticeShownAtTop(t *testing.T) {
	store = newDemoStore()
	updateNotice.Store("Update tersedia (v9.9.9). Jalankan ./wa --update")
	defer updateNotice.Store("")
	m := newModel()
	m.width, m.height, m.ready = 110, 30, true
	m.status = "tersambung ke WhatsApp"
	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) == 0 || !strings.Contains(lines[0], "Update tersedia") {
		t.Fatalf("update notice should be on the top line, got: %q", lines[0])
	}
	if strings.Contains(m.footerText(), "Update tersedia") {
		t.Fatalf("update notice should not be mixed into the footer: %q", m.footerText())
	}
	if !strings.Contains(view, "tersambung ke WhatsApp") {
		t.Fatal("status line should stay in the footer")
	}
}
