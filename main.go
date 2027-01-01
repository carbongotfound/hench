package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"time"
)

const version = "0.3.0-beta.7"

var port int

func dataDir() string {
	if d := os.Getenv("HENCH_DATA"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "Hench")
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--window" {
		window(os.Args[2])
		return
	}
	debug.SetGCPercent(40) // trade a little speed for a small footprint
	debug.SetMemoryLimit(96 << 20)
	dir := dataDir()
	os.MkdirAll(dir, 0700)
	var saved Config
	readJSON(filepath.Join(dir, "config.json"), &saved)
	if slices.Contains(os.Args, "--after") { // started by the version before this one, which is on its way out
		gone(func() bool {
			l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", saved.Port))
			if err == nil {
				l.Close()
			}
			return err == nil
		})
	} else if saved.Port > 0 && alreadyRunning(saved) {
		return
	}
	if detach() { // a Mac app that stays "open" couldn't be opened a second time
		return
	}
	borrowPath()
	S = openStore(dir)
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", S.Cfg.Port))
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fatal("Hench couldn't start: " + err.Error())
			return
		}
	}
	port = l.Addr().(*net.TCPAddr).Port
	S.Lock()
	S.Cfg.Port = port
	S.save("config")
	S.Unlock()
	S.flush()
	expireAll()
	mux := routes()
	meshDoor = door(mux)
	phoneDoor.app = mux
	srv := &http.Server{Handler: handler(mux), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(l)
	go hosting(meshDoor)
	go stayLinked()
	go phonesUp()
	go voiceUp()
	go clock(context.Background())
	go keepUpdated()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; quit() }()
	desktop(slices.Contains(os.Args, "--hidden"))
	quit()
}

func appURL(chat string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/open?k=%s&chat=%s", port, S.Cfg.Token, chat)
}

// expireAll closes cards left open by the last session, since the work behind them is gone.
func expireAll() {
	S.Lock()
	var ids []string
	for _, b := range S.Bots {
		ids = append(ids, b.ID)
	}
	S.Unlock()
	for _, id := range ids {
		S.Lock()
		var open []string
		for _, m := range S.log(id).msgs {
			if m.Card != nil && m.Card.State == "open" && (m.Card.Kind == "approve" || m.Card.Kind == "mac" || m.Card.Kind == "login") {
				open = append(open, m.ID)
			}
		}
		S.Unlock()
		for _, m := range open {
			setCard(id, m, "expired")
		}
	}
}

var quitOnce sync.Once

func stopEverything() {
	runMu.Lock()
	defer runMu.Unlock()
	for _, r := range runs {
		r.stop()
	}
}

func quit() {
	quitOnce.Do(func() {
		stopEverything()
		time.Sleep(200 * time.Millisecond)
		S.flush()
		closeDesktop()
		os.Exit(0)
	})
	select {} // another caller is already quitting
}
