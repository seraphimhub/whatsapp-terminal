package storage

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

func accountDir(id string) string {
	return filepath.Join("accounts", id)
}

// AccountPath returns the path of name inside the account's folder.
func AccountPath(id, name string) string {
	return filepath.Join(accountDir(id), name)
}

// Account is one linked WhatsApp identity. Each account has its own directory
// with session database, encrypted cache, cache key, media and exports.
type Account struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
}

type Registry struct {
	Active   string    `json:"active"`
	Accounts []Account `json:"accounts"`
}

const (
	accountsFile = "accounts.json"

	// MediaDirName is the per-account media folder name.
	MediaDirName = "media"
)

func ValidateAccountID(id string) bool {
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

func LoadAccounts() (Registry, error) {
	var reg Registry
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

func saveAccounts(reg Registry) error {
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
func CreateAccount(name string) (Account, error) {
	reg, err := LoadAccounts()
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

func FindAccount(reg Registry, id string) (Account, bool) {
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
func EnsureAccounts() (Registry, error) {
	reg, err := LoadAccounts()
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
			for _, name := range []string{MediaDirName, "exports"} {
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
		acc, err := CreateAccount("Akun Utama")
		if err != nil {
			return reg, err
		}
		reg, err = LoadAccounts()
		if err != nil {
			return reg, err
		}
		reg.Active = acc.ID
		if err := saveAccounts(reg); err != nil {
			return reg, err
		}
		return reg, nil
	}
	if _, ok := FindAccount(reg, reg.Active); !ok {
		reg.Active = reg.Accounts[0].ID
		if err := saveAccounts(reg); err != nil {
			return reg, err
		}
	}
	return reg, nil
}

func SelectAccount(id string) error {
	reg, err := LoadAccounts()
	if err != nil {
		return err
	}
	if _, ok := FindAccount(reg, id); !ok {
		return fmt.Errorf("akun %q tidak ditemukan", id)
	}
	reg.Active = id
	if err := saveAccounts(reg); err != nil {
		return err
	}
	return nil
}

func AccountHasSession(id string) bool {
	info, err := os.Stat(AccountPath(id, "wa.db"))
	return err == nil && info.Size() > 0
}

// removeAccount deletes one account directory. It refuses to remove the last
// account or the currently active account.
func RemoveAccount(id string) error {
	if !ValidateAccountID(id) {
		return fmt.Errorf("id akun tidak valid")
	}
	reg, err := LoadAccounts()
	if err != nil {
		return err
	}
	if _, ok := FindAccount(reg, id); !ok {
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

func LogoutAccount(id string) error {
	files := []string{"wa.db", "wa.db-wal", "wa.db-shm", "wa.db-journal", "cache.json", "media.json", "media.json.bak", security.KeyFileName()}
	for _, f := range files {
		if err := os.Remove(AccountPath(id, f)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("gagal menghapus %s: %w", f, err)
		}
	}
	return nil
}

func ListAccountsText() string {
	reg, err := LoadAccounts()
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
		if AccountHasSession(a.ID) {
			session = "sesi ada"
		}
		fmt.Fprintf(&b, "%s %s  %-16s  %s\n", mark, a.ID, a.Name, session)
	}
	return b.String()
}
