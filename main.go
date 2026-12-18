package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.5.0"

var (
	store    *Store
	phone    string
	demoMode bool
	tuiOn    atomic.Bool
)

// eventQueue separates high-value UI messages from refresh notifications.
// Refresh events are coalesced into one pending token, so a burst of incoming
// messages never grows memory without bound. Critical events use a bounded
// buffer and log when they must be dropped.
type eventQueue struct {
	critical chan any
	refresh  chan struct{}
	dropped  atomic.Uint64
}

var uiInbox = newEventQueue()

func newEventQueue() *eventQueue {
	return &eventQueue{
		critical: make(chan any, 256),
		refresh:  make(chan struct{}, 1),
	}
}

func (q *eventQueue) notify(msg any) {
	if _, ok := msg.(refreshMsg); ok {
		select {
		case q.refresh <- struct{}{}:
		default:
			// A refresh is already pending; one refresh is enough.
		}
		return
	}
	select {
	case q.critical <- msg:
	default:
		n := q.dropped.Add(1)
		if n == 1 || n%100 == 0 {
			logWarn("antrean UI penuh, total %d pesan penting terlewat", n)
		}
	}
}

func notify(msg any) {
	uiInbox.notify(msg)
}

func say(format string, args ...any) {
	if tuiOn.Load() {
		notify(statusMsg{text: fmt.Sprintf(format, args...)})
		return
	}
	fmt.Printf(format+"\n", args...)
}

func runTUI() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-uiInbox.refresh:
				p.Send(refreshMsg{})
			case msg := <-uiInbox.critical:
				p.Send(msg)
			}
		}
	}()
	tuiOn.Store(true)
	_, err := p.Run()
	close(done)
	tuiOn.Store(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !demoMode {
		store.Save()
	}
}

func logoutSession() error {
	files := []string{"wa.db", "wa.db-wal", "wa.db-shm", "wa.db-journal", "cache.json", "media.json", keyFileName}
	for _, f := range files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("gagal menghapus %s: %w", f, err)
		}
	}
	fmt.Println("Sesi WhatsApp dan cache lokal sudah dihapus. Media di folder media/ tidak dihapus.")
	return nil
}

func main() {
	phoneFlag := flag.String("phone", "", "nomor (kode negara, contoh 628123456789) untuk login via kode pairing")
	versionFlag := flag.Bool("version", false, "tampilkan versi lalu keluar")
	demoFlag := flag.Bool("demo", false, "jalankan TUI dengan data contoh tanpa konek ke WhatsApp")
	updateFlag := flag.Bool("update", false, "unduh binary rilis terbaru dari GitHub dan ganti binary ini")
	logoutFlag := flag.Bool("logout", false, "hapus sesi WhatsApp dan cache lokal secara aman")
	flag.Parse()
	if *versionFlag {
		fmt.Println("whatsapp-terminal", version)
		return
	}
	if *logoutFlag {
		if err := logoutSession(); err != nil {
			fmt.Fprintln(os.Stderr, "logout gagal:", err)
			os.Exit(1)
		}
		return
	}
	if *updateFlag {
		if err := runSelfUpdate(); err != nil {
			logError("update gagal: %v", err)
			fmt.Fprintln(os.Stderr, "update gagal:", err)
			os.Exit(1)
		}
		return
	}
	phone = onlyDigits(*phoneFlag)
	logInfo("mulai whatsapp-terminal %s", version)
	go checkUpdateAtStart()

	if *demoFlag {
		demoMode = true
		store = newDemoStore()
		online.Store(true)
		runTUI()
		return
	}

	store = NewStore("cache.json")
	store.Load()
	if err := store.LoadError(); err != nil {
		fmt.Fprintln(os.Stderr, "peringatan cache:", err)
	}
	saveCtx, saveCancel := context.WithCancel(context.Background())
	defer saveCancel()
	go store.SaveLoop(saveCtx, 2*time.Second)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		logInfo("sinyal keluar diterima")
		saveCancel()
		stopReconnect()
		if !demoMode && store != nil {
			store.Save()
		}
		if client != nil {
			client.Disconnect()
		}
		os.Exit(0)
	}()

	ctx := context.Background()
	if err := initClient(ctx); err != nil {
		logError("init gagal: %v", err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := connect(ctx); err != nil {
		logError("connect gagal: %v", err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	<-connectedCh
	if len(store.Rows()) == 0 && !historySynced.Load() {
		go func() {
			time.Sleep(12 * time.Second)
			if !historySynced.Swap(true) {
				notify(refreshMsg{})
			}
		}()
	}
	runTUI()
}

// isStatusChat reports whether the chat is the WhatsApp status broadcast.
func isStatusChat(jid string) bool {
	return strings.HasSuffix(jid, "@broadcast") && strings.HasPrefix(jid, "status@")
}
