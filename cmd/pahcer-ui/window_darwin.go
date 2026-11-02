package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/macapp"
	"github.com/statiolake/vscode-pahcer-ui/internal/resident"
	"github.com/statiolake/vscode-pahcer-ui/internal/server"
)

const residentFlag = resident.Flag

// Rendered from assets/icon.svg.
//
//go:embed assets/icon.png
var appIcon []byte

// Cocoa must run on the main thread; this keeps the main goroutine there.
func init() { runtime.LockOSThread() }

func openWindow(directory string) error {
	dir, err := resident.Dir()
	if err != nil {
		return err
	}
	return resident.Open(dir, directory, os.Stderr)
}

type window struct {
	id     int
	root   string
	server *server.Server
}

// app owns one window and server per workspace root.
type app struct {
	mu      sync.Mutex
	nextID  int
	windows map[string]*window
	host    *resident.Host
	onReady func()
}

func newApp() *app { return &app{windows: map[string]*window{}} }

// Open implements resident.App.
func (a *app) Open(directory string) error {
	_, err := a.open(directory)
	return err
}

func (a *app) open(directory string) (int, error) {
	root, err := workspaceRoot(directory)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing := a.windows[root]; existing != nil {
		macapp.FocusWindow(existing.id)
		return existing.id, nil
	}
	s, err := server.Start(root)
	if err != nil {
		return 0, err
	}
	a.nextID++
	a.windows[root] = &window{id: a.nextID, root: root, server: s}
	sum := sha256.Sum256([]byte(root))
	macapp.OpenWindow(a.nextID, filepath.Base(root)+" — Pahcer UI", s.URL, "pahcer-ui-"+hex.EncodeToString(sum[:8]))
	return a.nextID, nil
}

// WindowCount implements resident.App.
func (a *app) WindowCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.windows)
}

// Quit implements resident.App.
func (a *app) Quit() { macapp.Terminate() }

// The handler methods run on the main thread, so slow work leaves it.

func (a *app) Ready() {
	if a.onReady != nil {
		go a.onReady()
	}
}

func (a *app) WindowClosed(id int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for root, w := range a.windows {
		if w.id == id {
			delete(a.windows, root)
			go func() {
				if err := w.server.Close(); err != nil {
					log.Printf("closing %s: %v", w.root, err)
				}
			}()
			return
		}
	}
}

func (a *app) OpenDirectory(path string) {
	go func() {
		if err := a.Open(path); err != nil {
			macapp.ShowError(err.Error())
		}
	}()
}

func (a *app) Reopen() { macapp.ChooseDirectory() }

func (a *app) WillTerminate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, w := range a.windows {
		if err := w.server.Close(); err != nil {
			log.Printf("closing %s: %v", w.root, err)
		}
	}
	if a.host != nil {
		a.host.Close()
	}
}

// runResident is the app itself, started detached by the first invocation.
func runResident() error {
	build, err := resident.BuildID() // before the executable can be replaced
	if err != nil {
		return err
	}
	dir, err := resident.Dir()
	if err != nil {
		return err
	}
	host, err := resident.Listen(dir, build)
	if errors.Is(err, resident.ErrRunning) {
		return nil // another app won the race to start
	}
	if err != nil {
		return err
	}

	signal.Ignore(syscall.SIGHUP, syscall.SIGINT)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	go func() {
		<-signals
		macapp.Terminate()
	}()

	a := newApp()
	a.host = host
	a.onReady = func() { host.Serve(a) }
	macapp.Run(a, appIcon)
	return nil
}

// runDebugSnapshot checks the real WKWebView rendering during development.
func runDebugSnapshot(directory, output, script string) error {
	a := newApp()
	var failure error
	a.onReady = func() {
		defer macapp.Terminate()
		id, err := a.open(directory)
		if err != nil {
			failure = err
			return
		}
		time.Sleep(3 * time.Second)
		if script != "" {
			macapp.Evaluate(id, script)
			time.Sleep(3 * time.Second)
		}
		macapp.Snapshot(id, output)
		time.Sleep(time.Second)
		if _, err := os.Stat(output); err != nil {
			failure = fmt.Errorf("snapshot was not written: %w", err)
		}
		if failure != nil {
			fmt.Fprintln(os.Stderr, failure)
			os.Exit(1)
		}
	}
	macapp.Run(a, appIcon)
	return failure
}
