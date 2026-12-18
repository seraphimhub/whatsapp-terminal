package app

import (
	"context"
	"strings"

	"go.mau.fi/whatsmeow/types"

	"wa/internal/storage"
	"wa/internal/util"
	"wa/internal/whatsapp"
)

func sendText(ctx context.Context, to types.JID, text string) error {
	return whatsapp.SendText(ctx, to, text)
}
func sendTextWithReply(ctx context.Context, to types.JID, text string, reply *storage.Msg) error {
	return whatsapp.SendTextWithReply(ctx, to, text, reply)
}
func sendEdit(ctx context.Context, to types.JID, target storage.Msg, newText string) error {
	return whatsapp.SendEdit(ctx, to, target, newText)
}
func sendRevoke(ctx context.Context, to types.JID, target storage.Msg) error {
	return whatsapp.SendRevoke(ctx, to, target)
}
func sendForward(ctx context.Context, to types.JID, target storage.Msg, fromJID string) error {
	return whatsapp.SendForward(ctx, to, target, fromJID)
}
func sendReaction(ctx context.Context, to types.JID, target storage.Msg, emoji string) error {
	return whatsapp.SendReaction(ctx, to, target, emoji)
}
func sendMedia(ctx context.Context, to types.JID, path string) error {
	return whatsapp.SendMedia(ctx, to, path)
}
func markChatRead(ctx context.Context, chatJID string) {
	whatsapp.MarkChatRead(ctx, chatJID)
}

func previewText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "[media]"
	}
	return util.Truncate(s, 80)
}
