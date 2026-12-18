package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.3.0"

var (
	store    *Store
	phone    string
	demoMode bool
	tuiOn    atomic.Bool
)

var uiInbox = make(chan any, 256)

func notify(msg any) {
	select {
	case uiInbox <- msg:
	default:
	}
}

func say(format string, args ...any) {
	if tuiOn.Load() {
		notify(statusMsg{text: fmt.Sprintf(format, args...)})
		return
	}
	fmt.Printf(format+"\n", args...)
}

func runTUI() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	go func() {
		for msg := range uiInbox {
			p.Send(msg)
		}
	}()
	tuiOn.Store(true)
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !demoMode {
		store.Save()
	}
}

func main() {
	phoneFlag := flag.String("phone", "", "nomor (kode negara, contoh 628123456789) untuk login via kode pairing")
	versionFlag := flag.Bool("version", false, "tampilkan versi lalu keluar")
	demoFlag := flag.Bool("demo", false, "jalankan TUI dengan data contoh tanpa konek ke WhatsApp")
	updateFlag := flag.Bool("update", false, "ambil update terbaru dari GitHub lalu build ulang")
	flag.Parse()
	if *versionFlag {
		fmt.Println("whatsapp-terminal", version)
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
	go store.SaveLoop(2 * time.Second)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		logInfo("sinyal keluar diterima")
		if !demoMode {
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
