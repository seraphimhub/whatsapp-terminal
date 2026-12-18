package app

import (
	"wa/internal/storage"
)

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

// selectAccount changes the active account in the registry and in this
// process.
func selectAccount(id string) error {
	if err := storage.SelectAccount(id); err != nil {
		return err
	}
	currentAccountID = id
	return nil
}
