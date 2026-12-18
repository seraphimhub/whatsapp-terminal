package ui

import (
	"context"
	"errors"
	"os"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"wa/internal/storage"
)

// testEnv is a deterministic Env for UI tests.
type testEnv struct {
	store       *storage.Store
	demo        bool
	notice      string
	accountID   string
	exportsDir  string
	online      bool
	synced      bool
	clientReady bool
	lastAction  string
	refreshes   int
	sentText    []string
}

func (e *testEnv) Store() *storage.Store         { return e.store }
func (e *testEnv) DemoMode() bool                { return e.demo }
func (e *testEnv) CurrentUpdateNotice() string   { return e.notice }
func (e *testEnv) CurrentAccountID() string      { return e.accountID }
func (e *testEnv) CurrentExportsDir() string     { return e.exportsDir }
func (e *testEnv) Online() bool                  { return e.online }
func (e *testEnv) HistorySynced() bool           { return e.synced }
func (e *testEnv) ClientReady() bool             { return e.clientReady }
func (e *testEnv) PendingAccountAction(a string) { e.lastAction = a }
func (e *testEnv) NotifyRefresh()                { e.refreshes++ }
func (e *testEnv) SendText(ctx context.Context, to types.JID, text string) error {
	e.sentText = append(e.sentText, text)
	return nil
}
func (e *testEnv) SendTextWithReply(ctx context.Context, to types.JID, text string, reply *storage.Msg) error {
	e.sentText = append(e.sentText, text)
	return nil
}
func (e *testEnv) SendEdit(ctx context.Context, to types.JID, target storage.Msg, newText string) error {
	return nil
}
func (e *testEnv) SendRevoke(ctx context.Context, to types.JID, target storage.Msg) error {
	return nil
}
func (e *testEnv) SendForward(ctx context.Context, to types.JID, target storage.Msg, fromJID string) error {
	return nil
}
func (e *testEnv) SendReaction(ctx context.Context, to types.JID, target storage.Msg, emoji string) error {
	return nil
}
func (e *testEnv) SendMedia(ctx context.Context, to types.JID, path string) error {
	return nil
}
func (e *testEnv) MarkChatRead(ctx context.Context, chatJID string) {}
func (e *testEnv) DownloadMedia(ctx context.Context, msg storage.Msg) (string, error) {
	return "", errors.New("tidak tersedia di test")
}
func (e *testEnv) ExportChat(chatJID, dir string) (string, string, error) {
	return "", "", errors.New("tidak tersedia di test")
}

func TestMain(m *testing.M) {
	env = &testEnv{}
	os.Exit(m.Run())
}

// setupUI resets the shared test environment and returns it.
func setupUI(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{}
	env = e
	return e
}
