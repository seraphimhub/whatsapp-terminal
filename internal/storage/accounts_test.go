package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountRegistryRoundTripAndPermissions(t *testing.T) {
	t.Chdir(t.TempDir())
	reg, err := LoadAccounts()
	if err != nil || len(reg.Accounts) != 0 {
		t.Fatalf("expected empty registry, got %+v err=%v", reg, err)
	}
	acc, err := CreateAccount("Kerja")
	if err != nil {
		t.Fatal(err)
	}
	if acc.ID == "" || !ValidateAccountID(acc.ID) {
		t.Fatalf("bad account id: %q", acc.ID)
	}
	info, err := os.Stat("accounts.json")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("accounts.json permissions = %o, want 600", info.Mode().Perm())
	}
	dir, err := os.Stat(accountDir(acc.ID))
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("account dir permissions = %o, want 700", dir.Mode().Perm())
	}
	reloaded, err := LoadAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Accounts) != 1 || reloaded.Accounts[0].Name != "Kerja" || reloaded.Active != acc.ID {
		t.Fatalf("registry not saved: %+v", reloaded)
	}
	if found, ok := FindAccount(reloaded, acc.ID); !ok || found.Name != "Kerja" {
		t.Fatalf("find failed: %+v ok=%v", found, ok)
	}
}

func TestMultipleAccountsSwitchAndRemove(t *testing.T) {
	t.Chdir(t.TempDir())
	first, err := CreateAccount("Utama")
	if err != nil {
		t.Fatal(err)
	}
	second, err := CreateAccount("Kerja")
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveAccount(second.ID); err == nil {
		t.Fatal("active account must not be removable")
	}
	if err := SelectAccount(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := RemoveAccount("missing"); err == nil {
		t.Fatal("unknown account must not be removable")
	}
	if err := RemoveAccount("bad/id"); err == nil {
		t.Fatal("invalid account id must not be removable")
	}
	if err := RemoveAccount(second.ID); err != nil {
		t.Fatalf("inactive account removal failed: %v", err)
	}
	reg, err := LoadAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Accounts) != 1 || reg.Accounts[0].ID != first.ID || reg.Active != first.ID {
		t.Fatalf("unexpected registry after removal: %+v", reg)
	}
	if err := RemoveAccount(first.ID); err == nil {
		t.Fatal("last account must not be removable")
	}
}

func TestEnsureAccountsMigratesLegacyData(t *testing.T) {
	t.Chdir(t.TempDir())
	legacy := []string{"wa.db", "cache.json", "media.json", "cache.key"}
	for _, f := range legacy {
		if err := os.WriteFile(f, []byte("data-"+f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("media", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("media", "foto.jpg"), []byte("foto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("exports", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("exports", "chat.txt"), []byte("chat"), 0o600); err != nil {
		t.Fatal(err)
	}

	reg, err := EnsureAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Accounts) != 1 || reg.Accounts[0].ID != "default" || reg.Active != "default" {
		t.Fatalf("unexpected registry: %+v", reg)
	}
	for _, f := range legacy {
		if _, err := os.Stat(AccountPath("default", f)); err != nil {
			t.Fatalf("legacy %s not migrated: %v", f, err)
		}
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("legacy %s should be moved, not left behind", f)
		}
	}
	if data, err := os.ReadFile(AccountPath("default", "cache.json")); err != nil || string(data) != "data-cache.json" {
		t.Fatalf("cache content changed: %q err=%v", data, err)
	}
	if data, err := os.ReadFile(AccountPath("default", filepath.Join("media", "foto.jpg"))); err != nil || string(data) != "foto" {
		t.Fatal("media folder not migrated")
	}
	if _, err := os.Stat(AccountPath("default", filepath.Join("exports", "chat.txt"))); err != nil {
		t.Fatal("exports folder not migrated")
	}
}

func TestEnsureAccountsKeepsBothOnConflict(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(AccountPath("default", ""), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(AccountPath("default", "cache.json"), []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("cache.json", []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureAccounts(); err != nil {
		t.Fatal(err)
	}
	existing, err := os.ReadFile(AccountPath("default", "cache.json"))
	if err != nil || string(existing) != "existing" {
		t.Fatalf("existing data overwritten: %q err=%v", existing, err)
	}
	entries, err := os.ReadDir(AccountPath("default", ""))
	if err != nil {
		t.Fatal(err)
	}
	foundLegacy := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "cache.json.legacy-") {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Fatalf("conflicting legacy file was dropped: %v", entries)
	}
}

func TestCorruptRegistryIsReportedAndPreserved(t *testing.T) {
	t.Chdir(t.TempDir())
	original := []byte("{broken")
	if err := os.WriteFile("accounts.json", original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureAccounts(); err == nil {
		t.Fatal("expected error for corrupt accounts.json")
	}
	after, err := os.ReadFile("accounts.json")
	if err != nil || string(after) != string(original) {
		t.Fatal("corrupt accounts.json must not be overwritten")
	}
}

func TestLogoutAccountRemovesSessionAndKeepsMedia(t *testing.T) {
	t.Chdir(t.TempDir())
	acc, err := CreateAccount("Utama")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"wa.db", "wa.db-wal", "wa.db-shm", "cache.json", "media.json", "media.json.bak", "cache.key", "notes.txt"} {
		if err := os.WriteFile(AccountPath(acc.ID, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(AccountPath(acc.ID, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(AccountPath(acc.ID, filepath.Join("media", "foto.jpg")), []byte("foto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !AccountHasSession(acc.ID) {
		t.Fatal("expected session detection")
	}
	if err := LogoutAccount(acc.ID); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"wa.db", "wa.db-wal", "wa.db-shm", "cache.json", "media.json", "media.json.bak", "cache.key"} {
		if _, err := os.Stat(AccountPath(acc.ID, f)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed on logout", f)
		}
	}
	if _, err := os.Stat(AccountPath(acc.ID, "notes.txt")); err != nil {
		t.Fatal("unrelated file must be kept")
	}
	if _, err := os.Stat(AccountPath(acc.ID, filepath.Join("media", "foto.jpg"))); err != nil {
		t.Fatal("media folder must be kept on logout")
	}
	if AccountHasSession(acc.ID) {
		t.Fatal("session should be gone after logout")
	}
}
