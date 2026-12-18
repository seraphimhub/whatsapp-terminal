package main

import (
	"context"
	"fmt"
	"os"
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
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"

	_ "modernc.org/sqlite"
)

var (
	client      *whatsmeow.Client
	connectedCh = make(chan struct{})
	connected   sync.Once

	groupMu    sync.Mutex
	groupTried = map[string]bool{}

	lidResolving atomic.Bool
	lidPending   atomic.Bool
)

func initClient(ctx context.Context) error {
	container, err := sqlstore.New(ctx, "sqlite",
		"file:wa.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", waLog.Noop)
	if err != nil {
		return fmt.Errorf("gagal membuka database sesi: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("gagal membaca device: %w", err)
	}
	client = whatsmeow.NewClient(device, waLog.Noop)
	return nil
}

func connect(ctx context.Context) error {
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
			say("status pairing: %s", item.Event)
			if item.Event == "success" {
				connected.Do(func() { close(connectedCh) })
			}
		}
	}
}

func handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Message:
		onMessage(evt)
	case *events.HistorySync:
		onHistorySync(evt)
	case *events.Connected:
		if client.Store.ID != nil {
			connected.Do(func() { close(connectedCh) })
		}
		say("tersambung ke WhatsApp")
		resolveLIDs()
	case *events.Disconnected:
		say("koneksi terputus, menyambung ulang...")
	case *events.LoggedOut:
		say("sesi logout. hapus wa.db lalu jalankan ulang.")
		store.Save()
		os.Exit(1)
	}
}

func onMessage(evt *events.Message) {
	info := evt.Info
	if !isSupportedJID(info.Chat.String()) {
		return
	}
	text := extractText(evt.Message)
	if text == "" {
		return
	}
	if info.Sender.Server == types.HiddenUserServer && info.SenderAlt.User != "" {
		store.SetAlias(info.Sender.String(), info.SenderAlt.String())
	}
	store.SetContact(info.Sender.String(), info.PushName)
	name := info.PushName
	if name == "" {
		name = store.NameFor(info.Sender.String())
	}
	chatID := info.Chat.String()
	msg := Msg{
		ID:     string(info.ID),
		FromMe: info.IsFromMe,
		Sender: info.Sender.String(),
		Name:   name,
		TS:     info.Timestamp.UnixMilli(),
		Text:   text,
		Raw:    rawMedia(evt.Message),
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
	notify(refreshMsg{})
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
			notify(refreshMsg{})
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
			notify(refreshMsg{})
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
		if isSupportedJID(jid) {
			store.SetContact(jid, pn.GetPushname())
		}
	}
	for _, conv := range data.GetConversations() {
		jid := normalizeJID(conv.GetID())
		if !isSupportedJID(jid) {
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
			if !isSupportedJID(chatJID) {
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
			store.AddMessage(chatJID, Msg{
				ID:     key.GetID(),
				FromMe: key.GetFromMe(),
				Sender: sender,
				Name:   name,
				TS:     int64(wm.GetMessageTimestamp()) * 1000,
				Text:   text,
				Raw:    rawMedia(wm.GetMessage()),
			})
		}
	}
	notify(refreshMsg{})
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

func sendText(ctx context.Context, to types.JID, text string) error {
	resp, err := client.SendMessage(ctx, to, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		return err
	}
	sender := ""
	if client.Store.ID != nil {
		sender = client.Store.ID.String()
	}
	store.AddMessage(to.String(), Msg{
		ID:     string(resp.ID),
		FromMe: true,
		Sender: sender,
		Name:   "kamu",
		TS:     time.Now().UnixMilli(),
		Text:   text,
	})
	return nil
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

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 3 {
		return string(runes[:n])
	}
	return string(runes[:n-3]) + "..."
}
