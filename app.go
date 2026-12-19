package app

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"wa/internal/config"
	"wa/internal/security"
	"wa/internal/ui"
	"wa/internal/updater"
	"wa/internal/util"
	"wa/internal/whatsapp"

	"wa/internal/storage"
)

const version = config.Version

var (
	store                *storage.Store
	phone                string
	demoMode             bool
	tuiOn                atomic.Bool
	pendingAccountAction atomic.Value
	updateNotice         atomic.Value
)

// currentUpdateNotice returns the latest update notice shown at the top of the
// TUI, or an empty string when the binary is up to date.
func currentUpdateNotice() string {
	if v := updateNotice.Load(); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func setUpdateNotice(s string) {
	updateNotice.Store(s)
}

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
	if _, ok := msg.(ui.RefreshMsg); ok {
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
			security.LogWarn("antrean UI penuh, total %d pesan penting terlewat", n)
		}
	}
}

func notify(msg any) {
	uiInbox.notify(msg)
}

func say(format string, args ...any) {
	if tuiOn.Load() {
		notify(ui.StatusMsg{Text: fmt.Sprintf(format, args...)})
		return
	}
	fmt.Printf(format+"\n", args...)
}

// runTUI blocks until the user quits or asks for an account action.
func runTUI() string {
	p := tea.NewProgram(ui.NewModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-uiInbox.refresh:
				p.Send(ui.RefreshMsg{})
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
	if !demoMode && store != nil {
		store.Save()
	}
	action, _ := pendingAccountAction.Load().(string)
	pendingAccountAction.Store("")
	return action
}

func logoutSession() error {
	files := []string{"wa.db", "wa.db-wal", "wa.db-shm", "wa.db-journal", "cache.json", "media.json", security.KeyFileName()}
	for _, f := range files {
		p := f
		if currentAccountID != "" {
			p = storage.AccountPath(currentAccountID, f)
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("gagal menghapus %s: %w", p, err)
		}
	}
	fmt.Println("Sesi WhatsApp dan cache lokal sudah dihapus. Media di folder media/ tidak dihapus.")
	return nil
}

// Run starts the application with the given command-line arguments.
func Run() {
	if runtime.GOOS != "linux" {
		fmt.Fprintln(os.Stderr, "whatsapp-terminal hanya mendukung Linux.")
		os.Exit(1)
	}
	ui.Configure(appEnv{})
	phoneFlag := flag.String("phone", "", "nomor (kode negara, contoh 628123456789) untuk login via kode pairing")
	versionFlag := flag.Bool("version", false, "tampilkan versi lalu keluar")
	demoFlag := flag.Bool("demo", false, "jalankan TUI dengan data contoh tanpa konek ke WhatsApp")
	updateFlag := flag.Bool("update", false, "unduh binary rilis terbaru dari GitHub dan ganti binary ini")
	updateYesFlag := flag.Bool("yes", false, "setujui update tanpa pertanyaan konfirmasi")
	logoutFlag := flag.Bool("logout", false, "hapus sesi WhatsApp dan cache lokal secara aman")
	accountFlag := flag.String("account", "", "id akun yang dipakai (atau untuk --logout)")
	accountsFlag := flag.Bool("accounts", false, "tampilkan daftar akun lalu keluar")
	addAccountFlag := flag.String("add-account", "", "tambah akun baru dengan nama ini lalu login")
	removeAccountFlag := flag.String("remove-account", "", "hapus akun berdasarkan id")
	flag.Parse()
	if *versionFlag {
		fmt.Println("whatsapp-terminal", version)
		return
	}
	updater.SetYes(*updateYesFlag)
	if *updateFlag {
		if err := updater.RunSelfUpdate(); err != nil {
			security.LogError("update gagal: %v", err)
			fmt.Fprintln(os.Stderr, "update gagal:", err)
			os.Exit(1)
		}
		return
	}
	phone = util.OnlyDigits(*phoneFlag)
	security.LogInfo("mulai whatsapp-terminal %s", version)
	go updater.CheckAtStart(updater.Hooks{
		TUIOn:     tuiOn.Load,
		SetNotice: setUpdateNotice,
		Notify:    func() { notify(ui.RefreshMsg{}) },
		Print:     func(s string) { fmt.Println(s) },
	})

	if *demoFlag {
		demoMode = true
		store = ui.NewDemoStore()
		whatsapp.SetOnline(true)
		runTUI()
		return
	}

	reg, err := storage.EnsureAccounts()
	if err != nil {
		fmt.Fprintln(os.Stderr, "akun gagal dimuat:", err)
		os.Exit(1)
	}
	if *accountsFlag {
		fmt.Print(storage.ListAccountsText())
		return
	}
	if *addAccountFlag != "" {
		acc, err := storage.CreateAccount(*addAccountFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tambah akun gagal:", err)
			os.Exit(1)
		}
		reg, _ = storage.LoadAccounts()
		fmt.Printf("Akun baru dibuat: %s (%s). Lanjutkan login...\n", acc.ID, acc.Name)
	}
	if *removeAccountFlag != "" {
		if err := storage.RemoveAccount(*removeAccountFlag); err != nil {
			fmt.Fprintln(os.Stderr, "hapus akun gagal:", err)
			os.Exit(1)
		}
		fmt.Println("Akun dihapus:", *removeAccountFlag)
		return
	}
	if *accountFlag != "" {
		if err := selectAccount(*accountFlag); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		currentAccountID = reg.Active
	}
	if *logoutFlag {
		if err := logoutSession(); err != nil {
			fmt.Fprintln(os.Stderr, "logout gagal:", err)
			os.Exit(1)
		}
		return
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		security.LogInfo("sinyal keluar diterima")
		whatsapp.StopReconnect()
		if !demoMode && store != nil {
			store.Save()
		}
		whatsapp.Disconnect()
		os.Exit(0)
	}()

	ctx := context.Background()
	for {
		// Stop the previous account connection before loading the next store,
		// so late events cannot write into the new account's cache.
		whatsapp.Reset()
		store = storage.NewStore(dataPath("cache.json"))
		store.Load()
		if err := store.LoadError(); err != nil {
			fmt.Fprintln(os.Stderr, "peringatan cache:", err)
		}
		saveCtx, saveCancel := context.WithCancel(context.Background())
		go store.SaveLoop(saveCtx, 2*time.Second)
		whatsapp.Configure(store, phone, func() { notify(ui.RefreshMsg{}) }, say, demoMode)
		if err := whatsapp.InitClient(ctx, dataPath("wa.db")); err != nil {
			security.LogError("init gagal: %v", err)
			saveCancel()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := whatsapp.Connect(ctx); err != nil {
			security.LogError("connect gagal: %v", err)
			saveCancel()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		<-whatsapp.ConnectedCh()
		if len(store.Rows()) == 0 && !whatsapp.HistorySynced() {
			go func() {
				time.Sleep(12 * time.Second)
				if !whatsapp.HistorySynced() {
					whatsapp.SetHistorySynced(true)
					notify(ui.RefreshMsg{})
				}
			}()
		}
		action := runTUI()
		store.Save()
		saveCancel()
		switch {
		case strings.HasPrefix(action, "switch:"):
			id := strings.TrimPrefix(action, "switch:")
			if err := selectAccount(id); err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			continue
		case action == "add":
			acc, err := storage.CreateAccount("")
			if err != nil {
				fmt.Fprintln(os.Stderr, "tambah akun gagal:", err)
				continue
			}
			currentAccountID = acc.ID
			continue
		case strings.HasPrefix(action, "reconnect:"):
			id := strings.TrimPrefix(action, "reconnect:")
			if id != currentAccountID {
				if err := selectAccount(id); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			}
			continue
		case strings.HasPrefix(action, "logout:"):
			id := strings.TrimPrefix(action, "logout:")
			if err := storage.LogoutAccount(id); err != nil {
				fmt.Fprintln(os.Stderr, "logout gagal:", err)
			} else {
				fmt.Println("Sesi akun dihapus:", id)
			}
			return
		default:
			return
		}
	}
}
