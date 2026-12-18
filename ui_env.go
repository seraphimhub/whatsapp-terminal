package app

import (
	"context"
	"fmt"

	"go.mau.fi/whatsmeow/types"

	"wa/internal/export"
	"wa/internal/media"
	"wa/internal/storage"
	"wa/internal/ui"
	"wa/internal/whatsapp"
)

// appEnv implements ui.Env and connects the TUI to the running services.
type appEnv struct{}

func (appEnv) Store() *storage.Store         { return store }
func (appEnv) DemoMode() bool                { return demoMode }
func (appEnv) CurrentUpdateNotice() string   { return currentUpdateNotice() }
func (appEnv) CurrentAccountID() string      { return currentAccountID }
func (appEnv) CurrentExportsDir() string     { return currentExportsDir() }
func (appEnv) Online() bool                  { return whatsapp.Online() }
func (appEnv) HistorySynced() bool           { return whatsapp.HistorySynced() }
func (appEnv) ClientReady() bool             { return whatsapp.ClientReady() }
func (appEnv) PendingAccountAction(a string) { pendingAccountAction.Store(a) }
func (appEnv) NotifyRefresh()                { notify(ui.RefreshMsg{}) }
func (appEnv) SendText(ctx context.Context, to types.JID, text string) error {
	return whatsapp.SendText(ctx, to, text)
}
func (appEnv) SendTextWithReply(ctx context.Context, to types.JID, text string, reply *storage.Msg) error {
	return whatsapp.SendTextWithReply(ctx, to, text, reply)
}
func (appEnv) SendEdit(ctx context.Context, to types.JID, target storage.Msg, newText string) error {
	return whatsapp.SendEdit(ctx, to, target, newText)
}
func (appEnv) SendRevoke(ctx context.Context, to types.JID, target storage.Msg) error {
	return whatsapp.SendRevoke(ctx, to, target)
}
func (appEnv) SendForward(ctx context.Context, to types.JID, target storage.Msg, fromJID string) error {
	return whatsapp.SendForward(ctx, to, target, fromJID)
}
func (appEnv) SendReaction(ctx context.Context, to types.JID, target storage.Msg, emoji string) error {
	return whatsapp.SendReaction(ctx, to, target, emoji)
}
func (appEnv) SendMedia(ctx context.Context, to types.JID, path string) error {
	return whatsapp.SendMedia(ctx, to, path)
}
func (appEnv) MarkChatRead(ctx context.Context, chatJID string) {
	whatsapp.MarkChatRead(ctx, chatJID)
}
func (appEnv) DownloadMedia(ctx context.Context, msg storage.Msg) (string, error) {
	if !whatsapp.ClientReady() {
		return "", fmt.Errorf("belum tersambung ke WhatsApp")
	}
	return media.DownloadMedia(ctx, msg, currentMediaDir(), whatsapp.Downloader())
}
func (appEnv) ExportChat(chatJID, dir string) (string, string, error) {
	return export.ExportChat(store, chatJID, dir)
}
