//go:build unix

package resident

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type fakeApp struct {
	mu      sync.Mutex
	opened  []string
	windows int
	openErr error
	quit    chan struct{}
}

func (a *fakeApp) Open(dir string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.opened = append(a.opened, dir)
	return a.openErr
}
func (a *fakeApp) WindowCount() int { return a.windows }
func (a *fakeApp) Quit()            { close(a.quit) }

// shortDir keeps the socket path under the OS limit.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "pui")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func start(t *testing.T, dir, build string, app App) *Host {
	t.Helper()
	host, err := Listen(dir, build)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { host.Close() })
	go host.Serve(app)
	return host
}

func TestHandsDirectoryToRunningApp(t *testing.T) {
	dir := shortDir(t)
	build, err := BuildID()
	if err != nil {
		t.Fatal(err)
	}
	app := &fakeApp{}
	start(t, dir, build, app)
	if err := Open(dir, "/some/dir", io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(app.opened) != 1 || app.opened[0] != "/some/dir" {
		t.Errorf("opened = %v", app.opened)
	}
}

func TestOpenFailureReachesTheInvoker(t *testing.T) {
	dir := shortDir(t)
	build, _ := BuildID()
	start(t, dir, build, &fakeApp{openErr: errors.New("cannot open")})
	if err := Open(dir, "/d", io.Discard); err == nil || err.Error() != "cannot open" {
		t.Errorf("err = %v", err)
	}
}

func TestSecondListenIsRefused(t *testing.T) {
	dir := shortDir(t)
	start(t, dir, "b", &fakeApp{})
	if _, err := Listen(dir, "b"); !errors.Is(err, ErrRunning) {
		t.Errorf("err = %v", err)
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	dir := shortDir(t)
	if err := os.WriteFile(filepath.Join(dir, "app.sock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	host, err := Listen(dir, "b")
	if err != nil {
		t.Fatal(err)
	}
	host.Close()
}

func TestOlderBuildWithoutWindowsQuits(t *testing.T) {
	dir := shortDir(t)
	app := &fakeApp{quit: make(chan struct{})}
	start(t, dir, "older", app)
	answer, err := ask(dir, request{Dir: "/d", Build: "newer"})
	if err != nil {
		t.Fatal(err)
	}
	if !answer.Restarting {
		t.Errorf("answer = %+v", answer)
	}
	<-app.quit
	if len(app.opened) != 0 {
		t.Errorf("opened = %v", app.opened)
	}
}

func TestOlderBuildWithWindowsKeepsServing(t *testing.T) {
	dir := shortDir(t)
	app := &fakeApp{windows: 1}
	start(t, dir, "older", app)
	answer, err := ask(dir, request{Dir: "/d", Build: "newer"})
	if err != nil {
		t.Fatal(err)
	}
	if answer.Note == "" || answer.Restarting || len(app.opened) != 1 {
		t.Errorf("answer = %+v opened=%v", answer, app.opened)
	}
}
