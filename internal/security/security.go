// Package security handles AES-256-GCM cache encryption, key management, and
// secret-masked file logging.
package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	waLog "go.mau.fi/whatsmeow/util/log"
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

const logPath = "wa.log"

var logMu sync.Mutex

var (
	// Long digit runs are phone numbers or pairing codes. Keep only the last
	// two digits so logs never leak full contact numbers.
	rePhoneLike = regexp.MustCompile(`\d{8,}`)
	// Anything that looks like a key or token assignment is masked.
	reSecret = regexp.MustCompile(`(?i)(key|secret|token|password|pairing[ _-]?code)\s*[=:]\s*\S+`)
)

// RedactLine removes sensitive values from a log line before it is written.
func RedactLine(s string) string {
	s = reSecret.ReplaceAllString(s, "$1=[REDACTED]")
	s = rePhoneLike.ReplaceAllStringFunc(s, func(m string) string {
		return "***" + m[len(m)-2:]
	})
	return s
}

func logf(level, format string, args ...any) {
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), level, RedactLine(fmt.Sprintf(format, args...)))
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// LogInfo writes an INFO line to wa.log.
func LogInfo(format string, args ...any) { logf("INFO", format, args...) }

// LogWarn writes a WARN line to wa.log.
func LogWarn(format string, args ...any) { logf("WARN", format, args...) }

// LogError writes an ERROR line to wa.log.
func LogError(format string, args ...any) { logf("ERROR", format, args...) }

// FileLogger sends whatsmeow logs to wa.log so the TUI stays clean.
type FileLogger struct {
	module string
}

// NewFileLogger returns a FileLogger that tags each line with module.
func NewFileLogger(module string) FileLogger {
	return FileLogger{module: module}
}

func (l FileLogger) prefix() string {
	if l.module == "" {
		return "wa"
	}
	return l.module
}

func (l FileLogger) Warnf(msg string, args ...any) {
	LogWarn("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l FileLogger) Errorf(msg string, args ...any) {
	LogError("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l FileLogger) Infof(msg string, args ...any) {
	LogInfo("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l FileLogger) Debugf(msg string, args ...any) {}

func (l FileLogger) Sub(module string) waLog.Logger {
	if l.module == "" {
		return FileLogger{module: module}
	}
	return FileLogger{module: l.module + "." + module}
}

// KeyPathFor returns the encryption key file path next to the given data path.
func KeyPathFor(dataPath string) string {
	return filepath.Join(filepath.Dir(dataPath), keyFileName)
}

// KeyFileName returns the name of the cache encryption key file.
func KeyFileName() string {
	return keyFileName
}

// LoadExistingKey reads the encryption key without creating a new one.
func LoadExistingKey(path string) ([]byte, error) {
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

// LoadOrCreateKey returns the key from path, generating a new random key when
// the file does not exist yet.
func LoadOrCreateKey(path string) ([]byte, error) {
	key, err := LoadExistingKey(path)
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

// IsEncrypted reports whether the blob carries the WAT1 encryption magic.
func IsEncrypted(data []byte) bool {
	return len(data) >= len(cacheMagic)+12 && string(data[:len(cacheMagic)]) == cacheMagic
}

// EncryptData encrypts plaintext with AES-256-GCM and prepends the magic.
func EncryptData(key, plaintext []byte) ([]byte, error) {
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

// DecryptData decrypts a WAT1-encrypted blob and verifies its authenticity.
func DecryptData(key, blob []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errBadKey
	}
	if !IsEncrypted(blob) {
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
