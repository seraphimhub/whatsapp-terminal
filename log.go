package main

import (
	"fmt"
	"os"
	"regexp"
	"sync"
	"time"

	waLog "go.mau.fi/whatsmeow/util/log"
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

// redactLine removes sensitive values from a log line before it is written.
func redactLine(s string) string {
	s = reSecret.ReplaceAllString(s, "$1=[REDACTED]")
	s = rePhoneLike.ReplaceAllStringFunc(s, func(m string) string {
		return "***" + m[len(m)-2:]
	})
	return s
}

func logf(level, format string, args ...any) {
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), level, redactLine(fmt.Sprintf(format, args...)))
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

func logInfo(format string, args ...any)  { logf("INFO", format, args...) }
func logWarn(format string, args ...any)  { logf("WARN", format, args...) }
func logError(format string, args ...any) { logf("ERROR", format, args...) }

// fileLogger sends whatsmeow logs to wa.log so the TUI stays clean.
type fileLogger struct {
	module string
}

func (l fileLogger) prefix() string {
	if l.module == "" {
		return "wa"
	}
	return l.module
}

func (l fileLogger) Warnf(msg string, args ...any) {
	logWarn("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l fileLogger) Errorf(msg string, args ...any) {
	logError("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l fileLogger) Infof(msg string, args ...any) {
	logInfo("%s: %s", l.prefix(), fmt.Sprintf(msg, args...))
}

func (l fileLogger) Debugf(msg string, args ...any) {}

func (l fileLogger) Sub(module string) waLog.Logger {
	if l.module == "" {
		return fileLogger{module: module}
	}
	return fileLogger{module: l.module + "." + module}
}
