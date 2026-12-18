package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wa/internal/security"
	"wa/internal/util"
)

// Account is one linked WhatsApp identity. Each account has its own directory
// with session database, encrypted cache, cache key, media and exports.
type Account struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
}

type accountRegistry struct {
	Active   string    `json:"active"`
	Accounts []Account `json:"accounts"`
}

var currentAccountID string

const accountsFile = "accounts.json"

func accountDir(id string) string {
	return filepath.Join("accounts", id)
}

func accountPath(id, name string) string {
	return filepath.Join(accountDir(id), name)
}

// dataPath resolves a per-account file path. When no account is selected it
// falls back to the working directory, which keeps old tests and single-file
// usage working.
func dataPath(name string) string {
	if currentAccountID == "" {
		return name
	}
	return accountPath(currentAccountID, name)
}

func currentMediaDir() string {
	if currentAccountID == "" {
		return mediaDir
	}
	return accountPath(currentAccountID, mediaDir)
}

func currentExportsDir() string {
	if currentAccountID == "" {
		return "exports"
	}
	return accountPath(currentAccountID, "exports")
}

func validateAccountID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func loadAccounts() (accountRegistry, error) {
	var reg accountRegistry
	data, err := os.ReadFile(accountsFile)
	if os.IsNotExist(err) {
		return reg, nil
	}
	if err != nil {
		return reg, err
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		return reg, fmt.Errorf("accounts.json rusak: %w", err)
	}
	return reg, nil
}

func saveAccounts(reg accountRegistry) error {
	sort.Slice(reg.Accounts, func(i, j int) bool { return reg.Accounts[i].CreatedAt < reg.Accounts[j].CreatedAt })
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return util.WriteFileAtomic(accountsFile, append(data, '\n'))
}

func newAccountID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("acc-%d", time.Now().UnixNano())
	}
	return "acc-" + hex.EncodeToString(b)
}

// createAccount adds a new account and returns it. It does not touch the
// active account.
func createAccount(name string) (Account, error) {
	reg, err := loadAccounts()
	if err != nil {
		return Account{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("Akun %d", len(reg.Accounts)+1)
	}
	acc := Account{ID: newAccountID(), Name: name, CreatedAt: time.Now().UnixMilli()}
	for _, a := range reg.Accounts {
		if a.ID == acc.ID {
			acc.ID = newAccountID() + "-2"
		}
	}
	reg.Accounts = append(reg.Accounts, acc)
	reg.Active = acc.ID
	if err := os.MkdirAll(accountDir(acc.ID), 0o700); err != nil {
		return Account{}, err
	}
	if err := saveAccounts(reg); err != nil {
		return Account{}, err
	}
	return acc, nil
}

func findAccount(reg accountRegistry, id string) (Account, bool) {
	for _, a := range reg.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

// ensureAccounts loads the registry and migrates a legacy single-account
// install (files in the working directory) into accounts/default. The old
// files are moved only after the new directory exists; nothing is deleted.
func ensureAccounts() (accountRegistry, error) {
	reg, err := loadAccounts()
	if err != nil {
		return reg, err
	}
	if len(reg.Accounts) == 0 {
		legacy := []string{"wa.db", "wa.db-wal", "wa.db-shm", "wa.db-journal", "cache.json", "media.json", security.KeyFileName()}
		hasLegacy := false
		for _, f := range legacy {
			if _, err := os.Stat(f); err == nil {
				hasLegacy = true
				break
			}
		}
		if hasLegacy {
			acc := Account{ID: "default", Name: "Akun Utama", CreatedAt: time.Now().UnixMilli()}
			dir := accountDir(acc.ID)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return reg, fmt.Errorf("gagal membuat folder akun: %w", err)
			}
			for _, f := range legacy {
				if _, err := os.Stat(f); err != nil {
					continue
				}
				dst := filepath.Join(dir, f)
				if _, err := os.Stat(dst); err == nil {
					// Destination already exists: keep both instead of overwriting.
					dst = filepath.Join(dir, f+".legacy-"+time.Now().Format("20060102-150405"))
				}
				if err := os.Rename(f, dst); err != nil {
					return reg, fmt.Errorf("migrasi %s gagal: %w", f, err)
				}
			}
			for _, name := range []string{mediaDir, "exports"} {
				if info, err := os.Stat(name); err == nil && info.IsDir() {
					dst := filepath.Join(dir, name)
					if _, err := os.Stat(dst); os.IsNotExist(err) {
						_ = os.Rename(name, dst)
					}
				}
			}
			reg.Accounts = []Account{acc}
			reg.Active = acc.ID
			if err := saveAccounts(reg); err != nil {
				return reg, err
			}
			return reg, nil
		}
		acc, err := createAccount("Akun Utama")
		if err != nil {
			return reg, err
		}
		reg, err = loadAccounts()
		if err != nil {
			return reg, err
		}
		reg.Active = acc.ID
		if err := saveAccounts(reg); err != nil {
			return reg, err
		}
		return reg, nil
	}
	if _, ok := findAccount(reg, reg.Active); !ok {
		reg.Active = reg.Accounts[0].ID
		if err := saveAccounts(reg); err != nil {
			return reg, err
		}
	}
	return reg, nil
}

func selectAccount(id string) error {
	reg, err := loadAccounts()
	if err != nil {
		return err
	}
	if _, ok := findAccount(reg, id); !ok {
		return fmt.Errorf("akun %q tidak ditemukan", id)
	}
	reg.Active = id
	if err := saveAccounts(reg); err != nil {
		return err
	}
	currentAccountID = id
	return nil
}

func accountHasSession(id string) bool {
	info, err := os.Stat(accountPath(id, "wa.db"))
	return err == nil && info.Size() > 0
}

// removeAccount deletes one account directory. It refuses to remove the last
// account or the currently active account.
func removeAccount(id string) error {
	if !validateAccountID(id) {
		return fmt.Errorf("id akun tidak valid")
	}
	reg, err := loadAccounts()
	if err != nil {
		return err
	}
	if _, ok := findAccount(reg, id); !ok {
		return fmt.Errorf("akun %q tidak ditemukan", id)
	}
	if len(reg.Accounts) <= 1 {
		return fmt.Errorf("tidak bisa menghapus akun terakhir")
	}
	if reg.Active == id {
		return fmt.Errorf("akun %q sedang aktif; pilih akun lain dulu", id)
	}
	dir := accountDir(id)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	kept := reg.Accounts[:0]
	for _, a := range reg.Accounts {
		if a.ID != id {
			kept = append(kept, a)
		}
	}
	reg.Accounts = kept
	return saveAccounts(reg)
}

func logoutAccount(id string) error {
	files := []string{"wa.db", "wa.db-wal", "wa.db-shm", "wa.db-journal", "cache.json", "media.json", "media.json.bak", security.KeyFileName()}
	for _, f := range files {
		if err := os.Remove(accountPath(id, f)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("gagal menghapus %s: %w", f, err)
		}
	}
	return nil
}

func listAccountsText() string {
	reg, err := loadAccounts()
	if err != nil {
		return err.Error()
	}
	if len(reg.Accounts) == 0 {
		return "Belum ada akun. Jalankan ./wa untuk membuat akun pertama."
	}
	var b strings.Builder
	for _, a := range reg.Accounts {
		mark := " "
		if a.ID == reg.Active {
			mark = "*"
		}
		session := "belum login"
		if accountHasSession(a.ID) {
			session = "sesi ada"
		}
		fmt.Fprintf(&b, "%s %s  %-16s  %s\n", mark, a.ID, a.Name, session)
	}
	return b.String()
}
