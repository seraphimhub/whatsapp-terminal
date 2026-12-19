package ui

import (
	"path/filepath"
	"testing"

	"wa/internal/storage"
)

func TestAccountLogoutAndReconnectUseSelectedAccount(t *testing.T) {
	t.Chdir(t.TempDir())
	e := setupUI(t)
	e.store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	first, err := storage.CreateAccount("Satu")
	if err != nil {
		t.Fatal(err)
	}
	second, err := storage.CreateAccount("Dua")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.SelectAccount(first.ID); err != nil {
		t.Fatal(err)
	}
	e.accountID = first.ID

	m := newModel()
	m.width, m.height, m.ready = 100, 30, true
	m.openAccounts()
	if len(m.accounts) != 2 || m.accountIdx != 0 {
		t.Fatalf("unexpected account list: len=%d idx=%d", len(m.accounts), m.accountIdx)
	}
	next, _ := m.handleAccountKey("down")
	m = next.(model)
	if m.accounts[m.accountIdx].ID != second.ID {
		t.Fatalf("selected account = %q, want %q", m.accounts[m.accountIdx].ID, second.ID)
	}

	next, _ = m.handleAccountKey("r")
	m = next.(model)
	if e.lastAction != "reconnect:"+second.ID {
		t.Fatalf("reconnect action = %q, want %q", e.lastAction, "reconnect:"+second.ID)
	}

	e.lastAction = ""
	m.openAccounts()
	next, _ = m.handleAccountKey("down")
	m = next.(model)
	next, _ = m.handleAccountKey("l")
	m = next.(model)
	if !m.accountConfirm {
		t.Fatal("logout should ask for confirmation first")
	}
	next, _ = m.handleAccountKey("l")
	m = next.(model)
	if e.lastAction != "logout:"+second.ID {
		t.Fatalf("logout action = %q, want %q", e.lastAction, "logout:"+second.ID)
	}
}

func TestAccountActionUsesSelectedAccountEvenWhenActiveDiffers(t *testing.T) {
	t.Chdir(t.TempDir())
	e := setupUI(t)
	e.store = storage.NewStore(filepath.Join(t.TempDir(), "cache.json"))
	first, err := storage.CreateAccount("Satu")
	if err != nil {
		t.Fatal(err)
	}
	second, err := storage.CreateAccount("Dua")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.SelectAccount(first.ID); err != nil {
		t.Fatal(err)
	}
	e.accountID = first.ID

	m := newModel()
	m.width, m.height, m.ready = 100, 30, true
	m.openAccounts()
	m.accountIdx = 1
	next, _ := m.handleAccountKey("l")
	m = next.(model)
	next, _ = m.handleAccountKey("l")
	m = next.(model)
	if e.lastAction != "logout:"+second.ID {
		t.Fatalf("logout action = %q, want %q", e.lastAction, "logout:"+second.ID)
	}
	if m.accountActiveID != first.ID {
		t.Fatalf("active account = %q, want %q", m.accountActiveID, first.ID)
	}
}
