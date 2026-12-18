package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSameRevision(t *testing.T) {
	if !sameRevision("abc1234", "abc1234567890") {
		t.Fatal("short and full sha should match")
	}
	if !sameRevision("ABC1234", "abc1234") {
		t.Fatal("comparison should ignore case")
	}
	if sameRevision("abc1234", "def5678") {
		t.Fatal("different shas should not match")
	}
	if sameRevision("", "abc1234") {
		t.Fatal("empty sha should not match")
	}
}

func TestLatestRevisionFrom(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent header")
		}
		_, _ = w.Write([]byte(`{"sha":"abcdef1234567890"}`))
	}))
	defer ts.Close()
	got, err := latestRevisionFrom(context.Background(), ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got != "abcdef1234567890" {
		t.Fatalf("got %q", got)
	}
}

func TestCheckUpdateDetectsNewCommit(t *testing.T) {
	cur := currentRevision()
	if cur == "" {
		t.Skip("no git revision available in test binary")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sha":"0000000000000000000000000000000000000000"}`))
	}))
	defer ts.Close()
	old := commitsAPIURL
	commitsAPIURL = ts.URL
	defer func() { commitsAPIURL = old }()
	ok, current, latest := checkUpdate(context.Background())
	if !ok || current != cur || latest == "" {
		t.Fatalf("expected update, got ok=%v current=%q latest=%q", ok, current, latest)
	}
}

func TestCheckUpdateUpToDate(t *testing.T) {
	cur := currentRevision()
	if cur == "" {
		t.Skip("no git revision available in test binary")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sha":"` + cur + `"}`))
	}))
	defer ts.Close()
	old := commitsAPIURL
	commitsAPIURL = ts.URL
	defer func() { commitsAPIURL = old }()
	ok, _, _ := checkUpdate(context.Background())
	if ok {
		t.Fatal("expected no update when shas match")
	}
}

func TestUpdateNoticeShownAtTop(t *testing.T) {
	store = newDemoStore()
	updateNotice.Store("Update tersedia (abc1234). Jalankan ./wa --update")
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
