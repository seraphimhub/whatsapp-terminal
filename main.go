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

var (
	store *Store
	phone string
	tuiOn atomic.Bool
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
	store.Save()
}

func main() {
	phoneFlag := flag.String("phone", "", "nomor (kode negara, contoh 628123456789) untuk login via kode pairing")
	flag.Parse()
	phone = onlyDigits(*phoneFlag)

	store = NewStore("cache.json")
	store.Load()
	go store.SaveLoop(2 * time.Second)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		store.Save()
		os.Exit(0)
	}()

	ctx := context.Background()
	if err := initClient(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := connect(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	<-connectedCh
	runTUI()
}
