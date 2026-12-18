package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Cache files are encrypted with AES-256-GCM. The key lives in a separate
// file with owner-only permissions, never in the source or next to the data
// in the same file.
const (
	cacheMagic  = "WAT1"
	cacheAAD    = "whatsapp-terminal-cache-v1"
	keyFileName = "cache.key"
)

var (
	errNoKey       = errors.New("kunci enkripsi cache tidak ditemukan")
	errBadKey      = errors.New("kunci enkripsi cache tidak valid")
	errDecryptFail = errors.New("cache tidak dapat didekripsi")
)

func keyPathFor(dataPath string) string {
	return filepath.Join(filepath.Dir(dataPath), keyFileName)
}

// loadExistingKey reads the encryption key without creating a new one.
func loadExistingKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errNoKey
		}
		return nil, err
	}
	if len(key) != 32 {
		return nil, errBadKey
	}
	return key, nil
}

// loadOrCreateKey returns the key from path, generating a new random key when
// the file does not exist yet.
func loadOrCreateKey(path string) ([]byte, error) {
	key, err := loadExistingKey(path)
	if err == nil {
		_ = os.Chmod(path, 0o600)
		return key, nil
	}
	if !errors.Is(err, errNoKey) {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("gagal membuat kunci: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return nil, err
	}
	if _, err := tmp.Write(key); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return nil, err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return nil, err
	}
	return key, nil
}

func isEncrypted(data []byte) bool {
	return len(data) >= len(cacheMagic)+12 && string(data[:len(cacheMagic)]) == cacheMagic
}

func encryptData(key, plaintext []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errBadKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(cacheMagic)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, cacheMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plaintext, []byte(cacheAAD))
	return out, nil
}

func decryptData(key, blob []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errBadKey
	}
	if !isEncrypted(blob) {
		return nil, errDecryptFail
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	nonce := blob[len(cacheMagic) : len(cacheMagic)+ns]
	ct := blob[len(cacheMagic)+ns:]
	plain, err := gcm.Open(nil, nonce, ct, []byte(cacheAAD))
	if err != nil {
		return nil, errDecryptFail
	}
	return plain, nil
}
