package app

import (
	"fmt"

	"wa/internal/storage"
)

// loadAccountsFn reloads the account registry after a new account is created.
// Tests replace it to simulate a read error.
var loadAccountsFn = storage.LoadAccounts

// currentAccountID is the active account selected for this process. The
// registry itself lives in internal/storage.
const mediaDir = storage.MediaDirName

var currentAccountID string

// dataPath resolves a per-account file path. When no account is selected it
// falls back to the working directory, which keeps old tests and single-file
// usage working.
func dataPath(name string) string {
	if currentAccountID == "" {
		return name
	}
	return storage.AccountPath(currentAccountID, name)
}

func currentMediaDir() string {
	if currentAccountID == "" {
		return mediaDir
	}
	return storage.AccountPath(currentAccountID, mediaDir)
}

func currentExportsDir() string {
	if currentAccountID == "" {
		return "exports"
	}
	return storage.AccountPath(currentAccountID, "exports")
}

// createAccountAndReload creates a new account and returns the refreshed
// registry. It reports a clear error when the registry cannot be read back.
func createAccountAndReload(name string) (storage.Account, storage.Registry, error) {
	acc, err := storage.CreateAccount(name)
	if err != nil {
		return storage.Account{}, storage.Registry{}, fmt.Errorf("tambah akun gagal: %w", err)
	}
	reg, err := loadAccountsFn()
	if err != nil {
		return acc, storage.Registry{}, fmt.Errorf("akun gagal dimuat: %w", err)
	}
	return acc, reg, nil
}

// selectAccount changes the active account in the registry and in this
// process.
func selectAccount(id string) error {
	if err := storage.SelectAccount(id); err != nil {
		return err
	}
	currentAccountID = id
	return nil
}
