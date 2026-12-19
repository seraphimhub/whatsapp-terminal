package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wa/internal/storage"
)

func TestAccountMigrationAndIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	// Legacy single-account files in the working directory.
	if err := os.WriteFile("cache.json", []byte(`{"chats":[{"id":"628111@s.whatsapp.net","name":"Budi","messages":[{"id":"1","ts":1000,"text":"halo lama"}]}],"contacts":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("wa.db", []byte("legacy-session"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.EnsureAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Accounts) != 1 || reg.Accounts[0].ID != "default" || reg.Active != "default" {
		t.Fatalf("unexpected registry: %+v", reg)
	}
	if _, err := os.Stat(filepath.Join("accounts", "default", "cache.json")); err != nil {
		t.Fatalf("legacy cache not migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join("accounts", "default", "wa.db")); err != nil {
		t.Fatalf("legacy session not migrated: %v", err)
	}
	if _, err := os.Stat("cache.json"); !os.IsNotExist(err) {
		t.Fatal("legacy cache should be moved, not copied")
	}
	// Old data still readable from the migrated account.
	currentAccountID = "default"
	s := storage.NewStore(dataPath("cache.json"))
	s.Load()
	if chat := s.GetChat("628111@s.whatsapp.net"); chat == nil || chat.Messages[0].Text != "halo lama" {
		t.Fatalf("migrated data lost: %+v", chat)
	}

	// Second account is isolated.
	acc, err := storage.CreateAccount("Kerja")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ID == "default" || !storage.ValidateAccountID(acc.ID) {
		t.Fatalf("bad account id: %q", acc.ID)
	}
	currentAccountID = acc.ID
	other := storage.NewStore(dataPath("cache.json"))
	other.Load()
	if chat := other.GetChat("628111@s.whatsapp.net"); chat != nil {
		t.Fatal("chat leaked between accounts")
	}
	if err := selectAccount("default"); err != nil {
		t.Fatal(err)
	}
	if currentAccountID != "default" {
		t.Fatal("selectAccount did not switch")
	}
	if err := storage.RemoveAccount("default"); err == nil {
		t.Fatal("active account should not be removable")
	}
	if err := selectAccount(acc.ID); err != nil {
		t.Fatal(err)
	}
	if err := storage.RemoveAccount("default"); err != nil {
		t.Fatalf("remove inactive account failed: %v", err)
	}
}

func TestLogoutSessionRemovesAccountBackupAndKeepsMedia(t *testing.T) {
	t.Chdir(t.TempDir())
	acc, err := storage.CreateAccount("Utama")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"wa.db", "cache.json", "media.json", "media.json.bak"} {
		if err := os.WriteFile(storage.AccountPath(acc.ID, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(storage.AccountPath(acc.ID, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storage.AccountPath(acc.ID, filepath.Join("media", "foto.jpg")), []byte("foto"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := currentAccountID
	currentAccountID = acc.ID
	defer func() { currentAccountID = prev }()
	if err := logoutSession(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"wa.db", "cache.json", "media.json", "media.json.bak"} {
		if _, err := os.Stat(storage.AccountPath(acc.ID, f)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed on logout", f)
		}
	}
	if _, err := os.Stat(storage.AccountPath(acc.ID, filepath.Join("media", "foto.jpg"))); err != nil {
		t.Fatalf("media folder must be kept: %v", err)
	}
}

func TestCreateAccountReloadErrorIsReported(t *testing.T) {
	t.Chdir(t.TempDir())
	prev := loadAccountsFn
	loadAccountsFn = func() (storage.Registry, error) {
		return storage.Registry{}, errors.New("registry rusak")
	}
	defer func() { loadAccountsFn = prev }()
	_, _, err := createAccountAndReload("Kerja")
	if err == nil {
		t.Fatal("expected reload error after creating account")
	}
	if !strings.Contains(err.Error(), "akun gagal dimuat") {
		t.Fatalf("error should explain the registry reload failure: %v", err)
	}
}

func TestCreateAccountAndReloadNormal(t *testing.T) {
	t.Chdir(t.TempDir())
	acc, reg, err := createAccountAndReload("Kerja")
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Accounts) != 1 || reg.Accounts[0].ID != acc.ID {
		t.Fatalf("unexpected registry: %+v", reg)
	}
}
