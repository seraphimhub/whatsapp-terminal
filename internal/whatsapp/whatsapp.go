package whatsapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	_ "modernc.org/sqlite"

	"wa/internal/media"
	"wa/internal/security"
	"wa/internal/storage"
	"wa/internal/util"
)

var (
	store       *storage.Store
	phone       string
	notify      func()
	sayCallback func(string, ...any)
	demoMode    bool

	client      *whatsmeow.Client
	connectedCh = make(chan struct{})
	connected   sync.Once

	groupMu    sync.Mutex
	groupTried = map[string]bool{}

	lidResolving atomic.Bool
	lidPending   atomic.Bool

	online atomic.Bool

	historySynced atomic.Bool

	reconnectMu     sync.Mutex
	reconnectCancel context.CancelFunc
	loggedOut       atomic.Bool
)

// Configure wires the active store and UI callbacks into the WhatsApp client.
func Configure(st *storage.Store, ph string, notifyFn func(), sayFn func(string, ...any), demo bool) {
	store = st
	phone = ph
	notify = notifyFn
	sayCallback = sayFn
	demoMode = demo
}

func notifyRefresh() {
	if notify != nil {
		notify()
	}
}

func say(format string, args ...any) {
	if sayCallback != nil {
		sayCallback(format, args...)
	}
}

// InitClient opens the session database and prepares the WhatsApp client.
func InitClient(ctx context.Context, dbPath string) error {
	if dir := filepath.Dir(dbPath); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("gagal membuat folder akun: %w", err)
		}
	}
	// Session files are owner-only. Pre-create the database files so SQLite
	// inherits the 0600 permission.
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			if fh, err := os.OpenFile(f, os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
				fh.Close()
			}
		}
		_ = os.Chmod(f, 0o600)
	}
	logger := security.NewFileLogger("store")
	container, err := sqlstore.New(ctx, "sqlite",
		"file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", logger)
	if err != nil {
		return fmt.Errorf("gagal membuka database sesi: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("gagal membaca device: %w", err)
	}
	client = whatsmeow.NewClient(device, security.NewFileLogger("client"))
	// Reconnect is managed here with capped exponential backoff and jitter,
	// so there is only one reconnect loop and it can be stopped cleanly.
	client.EnableAutoReconnect = false
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		_ = os.Chmod(f, 0o600)
	}
	return nil
}

// resetConnectionState clears per-account connection state before another
// account is loaded. It must only be called after the previous client is
// disconnected and its reconnect loop is stopped.
// Reset clears per-account connection state before another account loads.
func Reset() {
	StopReconnect()
	if client != nil {
		client.Disconnect()
		client = nil
	}
	connectedCh = make(chan struct{})
	connected = sync.Once{}
	online.Store(false)
	historySynced.Store(false)
	loggedOut.Store(false)
	groupMu.Lock()
	groupTried = map[string]bool{}
	groupMu.Unlock()
}

// startReconnect starts a single reconnect supervisor. Repeated disconnect
// events do not start extra loops.
func startReconnect() {
	if loggedOut.Load() || demoMode {
		return
	}
	reconnectMu.Lock()
	if reconnectCancel != nil {
		reconnectMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	reconnectCancel = cancel
	reconnectMu.Unlock()
	go reconnectLoop(ctx)
}

// StopReconnect stops the reconnect loop if it is running.
func StopReconnect() {
	reconnectMu.Lock()
	if reconnectCancel != nil {
		reconnectCancel()
		reconnectCancel = nil
	}
	reconnectMu.Unlock()
}

// ReconnectDelay returns the backoff delay for the given attempt.
func ReconnectDelay(attempt int) time.Duration {
	delay := time.Second << util.MinInt(attempt-1, 6) // 1s .. 64s
	if delay > 60*time.Second {
		delay = 60 * time.Second
	}
	// Add up to 30% jitter so many clients do not reconnect in lockstep.
	jitter := time.Duration(rand.Int63n(int64(delay)*3/10 + 1))
	return delay + jitter
}

func reconnectLoop(ctx context.Context) {
	defer func() {
		reconnectMu.Lock()
		reconnectCancel = nil
		reconnectMu.Unlock()
	}()
	const maxAttempts = 10
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		delay := ReconnectDelay(attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if ctx.Err() != nil || loggedOut.Load() {
			return
		}
		if client == nil || client.Store.ID == nil {
			return
		}
		if client.IsConnected() {
			security.LogInfo("sudah tersambung kembali")
			return
		}
		say("menyambung ulang (percobaan %d/%d)...", attempt, maxAttempts)
		err := client.Connect()
		if err == nil || errors.Is(err, whatsmeow.ErrAlreadyConnected) {
			security.LogInfo("menyambung ulang berhasil")
			return
		}
		security.LogWarn("reconnect gagal: %v", err)
	}
	say("gagal menyambung ulang; periksa koneksi lalu jalankan ulang")
}

// Connect opens the connection and starts QR/pairing handling when needed.
func Connect(ctx context.Context) error {
	client.AddEventHandler(handleEvent)
	if client.Store.ID == nil {
		qrChan, err := client.GetQRChannel(ctx)
		if err != nil {
			return err
		}
		if err := client.Connect(); err != nil {
			return err
		}
		go handleQR(ctx, qrChan)
		return nil
	}
	return client.Connect()
}

func handleQR(ctx context.Context, ch <-chan whatsmeow.QRChannelItem) {
	requested := false
	for item := range ch {
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			if phone != "" {
				if requested {
					continue
				}
				requested = true
				code, err := client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
				if err != nil {
					say("gagal minta kode pairing: %v", err)
					continue
				}
				say("Kode pairing: %s", code)
				say("Masukkan di WhatsApp > Perangkat tertaut > Tautkan dengan nomor telepon")
				continue
			}
			qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
			say("Scan QR di atas: WhatsApp > Perangkat tertaut > Tautkan perangkat")
		case whatsmeow.QRChannelEventError:
			say("error pairing: %v", item.Error)
		default:
			if item.Event == "success" {
				security.LogInfo("pairing berhasil")
				continue
			}
			say("status pairing: %s", item.Event)
		}
	}
}

func handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Message:
		onMessage(evt)
	case *events.HistorySync:
		onHistorySync(evt)
	case *events.Receipt:
		onReceipt(evt)
	case *events.PairSuccess:
		security.LogInfo("pairing berhasil")
		say("Pairing berhasil, menyambung ke WhatsApp...")
	case *events.Connected:
		online.Store(true)
		StopReconnect()
		if client.Store.ID != nil {
			connected.Do(func() { close(connectedCh) })
		}
		security.LogInfo("tersambung ke WhatsApp")
		say("tersambung ke WhatsApp")
		notifyRefresh()
		resolveLIDs()
	case *events.Disconnected:
		online.Store(false)
		security.LogWarn("koneksi terputus")
		say("koneksi terputus, menyambung ulang...")
		notifyRefresh()
		startReconnect()
	case *events.LoggedOut:
		online.Store(false)
		loggedOut.Store(true)
		StopReconnect()
		security.LogWarn("sesi logout")
		say("sesi logout. jalankan ./wa --logout lalu tautkan ulang perangkat.")
		if store != nil {
			store.Save()
		}
		os.Exit(1)
	}
}

// onStatus stores an incoming status (story) update from status@broadcast.
func onStatus(evt *events.Message) {
	info := evt.Info
	text := extractText(evt.Message)
	thumb := media.MediaThumb(evt.Message)
	raw := media.RawMedia(evt.Message)
	if text == "" && thumb == "" && raw == "" {
		return
	}
	sender := info.Sender.String()
	if info.IsFromMe || sender == "" {
		if client != nil && client.Store.ID != nil {
			sender = client.Store.ID.String()
		}
	}
	name := info.PushName
	if name == "" {
		name = store.NameFor(sender)
	}
	st := storage.Status{
		ID:     string(info.ID),
		Sender: sender,
		Name:   name,
		TS:     info.Timestamp.UnixMilli(),
		Text:   text,
		Thumb:  thumb,
		Raw:    raw,
	}
	if store.AddStatus(st) {
		notifyRefresh()
	}
}

func onMessage(evt *events.Message) {
	info := evt.Info
	if IsStatusChat(info.Chat.String()) {
		onStatus(evt)
		return
	}
	if !storage.IsSupportedJID(info.Chat.String()) {
		return
	}
	if info.Sender.Server == types.HiddenUserServer && info.SenderAlt.User != "" {
		store.SetAlias(info.Sender.String(), info.SenderAlt.String())
	}
	chatID := info.Chat.String()
	if pm := evt.Message.GetProtocolMessage(); pm != nil {
		keyID := pm.GetKey().GetID()
		switch pm.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			if store.DeleteMessage(chatID, keyID) {
				notifyRefresh()
			}
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			if text := extractText(pm.GetEditedMessage()); text != "" {
				if store.EditMessage(chatID, keyID, text) {
					notifyRefresh()
				}
			}
		}
		return
	}
	if rm := evt.Message.GetReactionMessage(); rm != nil {
		if store.SetReaction(chatID, rm.GetKey().GetID(), info.Sender.String(), rm.GetText()) {
			notifyRefresh()
		}
		return
	}
	text := extractText(evt.Message)
	if text == "" {
		return
	}
	store.SetContact(info.Sender.String(), info.PushName)
	name := info.PushName
	if name == "" {
		name = store.NameFor(info.Sender.String())
	}
	replyTo, replyText := replyInfo(evt.Message)
	msg := storage.Msg{
		ID:        string(info.ID),
		FromMe:    info.IsFromMe,
		Sender:    info.Sender.String(),
		Name:      name,
		TS:        info.Timestamp.UnixMilli(),
		Text:      text,
		Raw:       media.RawMedia(evt.Message),
		Thumb:     media.MediaThumb(evt.Message),
		ReplyTo:   replyTo,
		ReplyText: replyText,
	}
	if !store.AddMessage(chatID, msg) {
		return
	}
	if !info.IsFromMe {
		store.IncUnread(chatID)
	}
	if info.Chat.Server == types.GroupServer {
		ensureGroupName(info.Chat)
	}
	notifyRefresh()
}

func ensureGroupName(jid types.JID) {
	groupMu.Lock()
	if groupTried[jid.String()] {
		groupMu.Unlock()
		return
	}
	groupTried[jid.String()] = true
	groupMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := client.GetGroupInfo(ctx, jid)
		if err == nil && info.Name != "" {
			store.UpsertChat(jid.String(), info.Name, -1, 0)
			notifyRefresh()
		}
	}()
}

func resolveLIDs() {
	if client == nil || client.Store.LIDs == nil {
		return
	}
	if lidResolving.Swap(true) {
		lidPending.Store(true)
		return
	}
	go func() {
		defer lidResolving.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		changed := false
		for _, c := range store.Rows() {
			jid, err := types.ParseJID(c.ID)
			if err != nil || jid.Server != types.HiddenUserServer {
				continue
			}
			if store.HasAlias(c.ID) {
				continue
			}
			pn, err := client.Store.LIDs.GetPNForLID(ctx, jid)
			if err == nil && pn.User != "" {
				store.SetAlias(jid.String(), pn.String())
				changed = true
			}
		}
		if changed {
			notifyRefresh()
		}
		if lidPending.Swap(false) {
			resolveLIDs()
		}
	}()
}

func onHistorySync(evt *events.HistorySync) {
	data := evt.Data
	if data == nil {
		return
	}
	for _, pn := range data.GetPushnames() {
		jid := normalizeJID(pn.GetID())
		if storage.IsSupportedJID(jid) {
			store.SetContact(jid, pn.GetPushname())
		}
	}
	for _, conv := range data.GetConversations() {
		jid := normalizeJID(conv.GetID())
		if !storage.IsSupportedJID(jid) {
			continue
		}
		name := conv.GetDisplayName()
		if name == "" {
			name = conv.GetName()
		}
		ts := int64(conv.GetLastMsgTimestamp())
		if ts > 0 && ts < 1_000_000_000_000 {
			ts *= 1000
		}
		store.UpsertChat(jid, name, int(conv.GetUnreadCount()), ts)
		for _, hm := range conv.GetMessages() {
			wm := hm.GetMessage()
			if wm == nil {
				continue
			}
			text := extractText(wm.GetMessage())
			if text == "" {
				continue
			}
			key := wm.GetKey()
			chatJID := normalizeJID(key.GetRemoteJID())
			if !storage.IsSupportedJID(chatJID) {
				continue
			}
			sender := chatJID
			if key.GetFromMe() {
				if client.Store.ID != nil {
					sender = client.Store.ID.String()
				}
			} else if p := key.GetParticipant(); p != "" {
				sender = normalizeJID(p)
			}
			name := wm.GetPushName()
			if name == "" {
				name = store.NameFor(sender)
			}
			replyTo, replyText := replyInfo(wm.GetMessage())
			store.AddMessage(chatJID, storage.Msg{
				ID:        key.GetID(),
				FromMe:    key.GetFromMe(),
				Sender:    sender,
				Name:      name,
				TS:        int64(wm.GetMessageTimestamp()) * 1000,
				Text:      text,
				Raw:       media.RawMedia(wm.GetMessage()),
				Thumb:     media.MediaThumb(wm.GetMessage()),
				ReplyTo:   replyTo,
				ReplyText: replyText,
			})
		}
	}
	historySynced.Store(true)
	notifyRefresh()
	resolveLIDs()
}

func extractText(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if c := m.GetConversation(); c != "" {
		return c
	}
	if t := m.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	if im := m.GetImageMessage(); im != nil {
		return withCaption("[gambar]", im.GetCaption())
	}
	if vm := m.GetVideoMessage(); vm != nil {
		return withCaption("[video]", vm.GetCaption())
	}
	if m.GetAudioMessage() != nil {
		return "[audio]"
	}
	if dm := m.GetDocumentMessage(); dm != nil {
		return withCaption("[dokumen: "+dm.GetFileName()+"]", dm.GetCaption())
	}
	if m.GetStickerMessage() != nil {
		return "[stiker]"
	}
	if m.GetLocationMessage() != nil || m.GetLiveLocationMessage() != nil {
		return "[lokasi]"
	}
	if m.GetContactMessage() != nil || m.GetContactsArrayMessage() != nil {
		return "[kontak]"
	}
	if m.GetReactionMessage() != nil {
		return ""
	}
	if m.GetPollCreationMessage() != nil || m.GetPollCreationMessageV3() != nil {
		return "[poll]"
	}
	return ""
}

func withCaption(label, caption string) string {
	if caption == "" {
		return label
	}
	return label + " " + caption
}

// SendText sends a plain text message.
func SendText(ctx context.Context, to types.JID, text string) error {
	return SendTextWithReply(ctx, to, text, nil)
}

// SendTextWithReply sends a text message with quoted reply context.
func SendTextWithReply(ctx context.Context, to types.JID, text string, reply *storage.Msg) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	payload := &waE2E.Message{Conversation: proto.String(text)}
	msg := storage.Msg{
		FromMe: true,
		Name:   "kamu",
		TS:     time.Now().UnixMilli(),
		Text:   text,
		Status: "sent",
	}
	if reply != nil {
		ctxInfo := &waE2E.ContextInfo{
			StanzaID:      proto.String(reply.ID),
			QuotedMessage: quotedProto(*reply),
		}
		participant := reply.Sender
		if participant == "" {
			participant = to.String()
		}
		ctxInfo.Participant = proto.String(participant)
		payload = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: ctxInfo,
			},
		}
		msg.ReplyTo = reply.ID
		msg.ReplyText = previewText(storage.MessageDisplayText(*reply))
	}
	resp, err := client.SendMessage(ctx, to, payload)
	if err != nil {
		return err
	}
	msg.ID = string(resp.ID)
	if client.Store.ID != nil {
		msg.Sender = client.Store.ID.String()
	}
	store.AddMessage(to.String(), msg)
	return nil
}

// sendEdit edits an outgoing text message and updates the local cache.
// SendEdit edits an outgoing text message.
func SendEdit(ctx context.Context, to types.JID, target storage.Msg, newText string) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	if !target.FromMe {
		return fmt.Errorf("hanya pesan sendiri yang bisa diedit")
	}
	if _, isMedia := storage.DescribeMedia(target.Text); isMedia {
		return fmt.Errorf("media tidak bisa diedit")
	}
	newText = strings.TrimSpace(newText)
	if newText == "" {
		return fmt.Errorf("teks edit kosong")
	}
	payload := client.BuildEdit(to, types.MessageID(target.ID), &waE2E.Message{Conversation: proto.String(newText)})
	if _, err := client.SendMessage(ctx, to, payload); err != nil {
		return err
	}
	store.EditMessage(to.String(), target.ID, newText)
	return nil
}

// sendRevoke deletes a message for everyone and removes it from the cache.
// SendRevoke revokes a message for everyone.
func SendRevoke(ctx context.Context, to types.JID, target storage.Msg) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	sender := types.JID{}
	if !target.FromMe {
		if p, err := types.ParseJID(target.Sender); err == nil {
			sender = p
		}
	}
	payload := client.BuildRevoke(to, sender, types.MessageID(target.ID))
	if _, err := client.SendMessage(ctx, to, payload); err != nil {
		return err
	}
	store.DeleteMessage(to.String(), target.ID)
	return nil
}

// sendForward forwards a text or media message to another chat.
// SendForward forwards a message to another chat.
func SendForward(ctx context.Context, to types.JID, target storage.Msg, fromJID string) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	var payload *waE2E.Message
	if target.Raw != "" {
		if raw, err := base64.StdEncoding.DecodeString(target.Raw); err == nil {
			var parsed waE2E.Message
			if proto.Unmarshal(raw, &parsed) == nil {
				payload = &parsed
			}
		}
	}
	if payload == nil {
		payload = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(target.Text),
			ContextInfo: &waE2E.ContextInfo{
				ForwardingScore: proto.Uint32(1),
				IsForwarded:     proto.Bool(true),
			},
		}}
	}
	resp, err := client.SendMessage(ctx, to, payload)
	if err != nil {
		return err
	}
	sender := ""
	if client.Store.ID != nil {
		sender = client.Store.ID.String()
	}
	text := target.Text
	if info, ok := storage.DescribeMedia(target.Text); ok {
		text = withCaption("["+info.Kind+"]", info.Caption)
	}
	store.AddMessage(to.String(), storage.Msg{
		ID:     string(resp.ID),
		FromMe: true,
		Sender: sender,
		Name:   "kamu",
		TS:     time.Now().UnixMilli(),
		Text:   text,
		Raw:    media.RawMedia(payload),
		Thumb:  target.Thumb,
		Status: "sent",
	})
	return nil
}

// SendReaction adds or updates a reaction.
func SendReaction(ctx context.Context, to types.JID, target storage.Msg, emoji string) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	emoji = strings.TrimSpace(emoji)
	if emoji == "" {
		return fmt.Errorf("reaksi kosong")
	}
	sender := to
	if target.FromMe {
		if client.Store.ID != nil {
			sender = *client.Store.ID
		}
	} else if p, err := types.ParseJID(target.Sender); err == nil {
		sender = p
	}
	payload := client.BuildReaction(to, sender, types.MessageID(target.ID), emoji)
	if _, err := client.SendMessage(ctx, to, payload); err != nil {
		return err
	}
	self := "kamu"
	if client.Store.ID != nil {
		self = client.Store.ID.String()
	}
	store.SetReaction(to.String(), target.ID, self, emoji)
	return nil
}

func quotedProto(m storage.Msg) *waE2E.Message {
	if m.Raw != "" {
		if data, err := base64.StdEncoding.DecodeString(m.Raw); err == nil {
			var parsed waE2E.Message
			if proto.Unmarshal(data, &parsed) == nil {
				return &parsed
			}
		}
	}
	return &waE2E.Message{Conversation: proto.String(m.Text)}
}

func replyInfo(m *waE2E.Message) (string, string) {
	if m == nil {
		return "", ""
	}
	var ci *waE2E.ContextInfo
	switch {
	case m.GetExtendedTextMessage() != nil:
		ci = m.GetExtendedTextMessage().GetContextInfo()
	case m.GetImageMessage() != nil:
		ci = m.GetImageMessage().GetContextInfo()
	case m.GetVideoMessage() != nil:
		ci = m.GetVideoMessage().GetContextInfo()
	case m.GetAudioMessage() != nil:
		ci = m.GetAudioMessage().GetContextInfo()
	case m.GetDocumentMessage() != nil:
		ci = m.GetDocumentMessage().GetContextInfo()
	case m.GetStickerMessage() != nil:
		ci = m.GetStickerMessage().GetContextInfo()
	}
	if ci == nil || ci.GetStanzaID() == "" {
		return "", ""
	}
	return ci.GetStanzaID(), previewText(extractText(ci.GetQuotedMessage()))
}

func previewText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "[media]"
	}
	return util.Truncate(s, 80)
}

func onReceipt(evt *events.Receipt) {
	var status string
	switch evt.Type {
	case types.ReceiptTypeDelivered, types.ReceiptTypeSender:
		status = "delivered"
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		status = "read"
	default:
		return
	}
	ids := make([]string, len(evt.MessageIDs))
	for i, id := range evt.MessageIDs {
		ids[i] = string(id)
	}
	if store.UpdateStatus(evt.Chat.String(), ids, status) {
		notifyRefresh()
	}
}

// MarkChatRead marks messages in a chat as read.
func MarkChatRead(ctx context.Context, chatJID string) {
	if client == nil {
		return
	}
	chat := store.GetChat(chatJID)
	if chat == nil {
		return
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return
	}
	groups := map[string][]types.MessageID{}
	for _, m := range chat.Messages {
		if m.FromMe {
			continue
		}
		senderKey := ""
		if jid.Server == types.GroupServer {
			senderKey = m.Sender
		}
		groups[senderKey] = append(groups[senderKey], types.MessageID(m.ID))
	}
	if len(groups) == 0 {
		return
	}
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for senderKey, ids := range groups {
		sender := jid
		if senderKey != "" {
			if p, err := types.ParseJID(senderKey); err == nil {
				sender = p
			}
		}
		if err := client.MarkRead(rctx, ids, time.Now(), jid, sender); err != nil {
			security.LogWarn("gagal menandai dibaca %s: %v", chatJID, err)
		}
	}
}

// SendMedia uploads and sends a media file.
func SendMedia(ctx context.Context, to types.JID, path string) error {
	if client == nil {
		return fmt.Errorf("belum tersambung ke WhatsApp")
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("path file kosong")
	}
	data, mimeType, name, err := media.PrepareOutgoingFile(path)
	if err != nil {
		return err
	}
	var payload *waE2E.Message
	var label string
	var thumb string
	upCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		w, h := imageSize(data)
		if w == 0 || h == 0 {
			payload, label, err = uploadDocument(upCtx, data, name, mimeType)
		} else {
			var up whatsmeow.UploadResponse
			up, err = client.Upload(upCtx, data, whatsmeow.MediaImage)
			if err == nil {
				payload = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
					URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
					FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256, FileLength: &up.FileLength,
					Mimetype: proto.String(mimeType), Width: proto.Uint32(uint32(w)), Height: proto.Uint32(uint32(h)),
				}}
				label = "[gambar]"
				thumb = media.ThumbFromImageBytes(data)
			}
		}
	case strings.HasPrefix(mimeType, "video/"):
		up, uerr := client.Upload(upCtx, data, whatsmeow.MediaVideo)
		err = uerr
		if err == nil {
			payload = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
				URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
				FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256, FileLength: &up.FileLength,
				Mimetype: proto.String(mimeType),
			}}
			label = "[video]"
		}
	case strings.HasPrefix(mimeType, "audio/"):
		up, uerr := client.Upload(upCtx, data, whatsmeow.MediaAudio)
		err = uerr
		if err == nil {
			payload = &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
				URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
				FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256, FileLength: &up.FileLength,
				Mimetype: proto.String(mimeType),
			}}
			label = "[audio]"
		}
	default:
		payload, label, err = uploadDocument(upCtx, data, name, mimeType)
	}
	if err != nil {
		return fmt.Errorf("gagal mengunggah media: %w", err)
	}
	resp, err := client.SendMessage(ctx, to, payload)
	if err != nil {
		return err
	}
	sender := ""
	if client.Store.ID != nil {
		sender = client.Store.ID.String()
	}
	store.AddMessage(to.String(), storage.Msg{
		ID:     string(resp.ID),
		FromMe: true,
		Sender: sender,
		Name:   "kamu",
		TS:     time.Now().UnixMilli(),
		Text:   label,
		Raw:    media.RawMedia(payload),
		Thumb:  thumb,
		Status: "sent",
	})
	return nil
}

func uploadDocument(ctx context.Context, data []byte, name, mimeType string) (*waE2E.Message, string, error) {
	up, err := client.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return nil, "", err
	}
	payload := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey,
		FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256, FileLength: &up.FileLength,
		Mimetype: proto.String(mimeType), FileName: proto.String(name),
	}}
	return payload, "[dokumen: " + name + "]", nil
}

func imageSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func normalizeJID(jid string) string {
	if jid == "" {
		return ""
	}
	parsed, err := types.ParseJID(jid)
	if err != nil {
		return jid
	}
	parsed.Device = 0
	return parsed.String()
}

// Online reports whether the WhatsApp connection is currently online.
func Online() bool { return online.Load() }

// SetOnline overrides the online state (used by demo mode and tests).
func SetOnline(v bool) { online.Store(v) }

// HistorySynced reports whether initial history sync has completed.
func HistorySynced() bool { return historySynced.Load() }

// SetHistorySynced updates the history sync state.
func SetHistorySynced(v bool) { historySynced.Store(v) }

// ConnectedCh returns a channel closed once the current account is connected.
func ConnectedCh() <-chan struct{} { return connectedCh }

// ClientReady reports whether the WhatsApp client has been initialized.
func ClientReady() bool { return client != nil }

// Disconnect closes the current WhatsApp connection if it exists.
func Disconnect() {
	if client != nil {
		client.Disconnect()
	}
}

// Downloader returns a media downloader bound to the active client.
func Downloader() media.Downloader {
	return func(ctx context.Context, d whatsmeow.DownloadableMessage) ([]byte, error) {
		if client == nil {
			return nil, fmt.Errorf("belum tersambung ke WhatsApp")
		}
		return client.Download(ctx, d)
	}
}

// IsStatusChat reports whether jid is the WhatsApp status broadcast.
func IsStatusChat(jid string) bool {
	return strings.HasSuffix(jid, "@broadcast") && strings.HasPrefix(jid, "status@")
}
