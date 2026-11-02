//go:build unix

// Package resident makes one long-lived app serve every invocation of the
// command: the first starts the app detached, later ones hand their directory
// over a private Unix socket and return.
package resident

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Flag makes the command run as the resident app.
const Flag = "--resident"

type request struct {
	Dir   string `json:"dir"`
	Build string `json:"build"`
}

type response struct {
	Error string `json:"error,omitempty"`
	// Restarting means the app is an older build with no window open; it is
	// quitting, so the client starts the new one.
	Restarting bool `json:"restarting,omitempty"`
	// Note is something the invoking user should see.
	Note string `json:"note,omitempty"`
}

// Dir returns the private directory holding the socket and the log.
func Dir() (string, error) {
	dir := filepath.Join(os.TempDir(), "pahcer-ui-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(stat.Uid) != os.Getuid() || info.Mode().Perm() != 0o700 {
		return "", fmt.Errorf("%s is not a private directory", dir)
	}
	return dir, nil
}

func socketPath(dir string) string { return filepath.Join(dir, "app.sock") }

// BuildID identifies this executable, to notice an app started by an older one.
func BuildID() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	info, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano()), nil
}

// Open asks the app to open dir, starting the app if needed. Notices go to notice.
func Open(dir, target string, notice io.Writer) error {
	build, err := BuildID()
	if err != nil {
		return err
	}
	const attempts = 100
	spawned := false
	var last error
	for range attempts {
		answer, err := ask(dir, request{Dir: target, Build: build})
		switch {
		case err == nil && answer.Error != "":
			return errors.New(answer.Error)
		case err == nil && answer.Restarting:
			spawned = false
			last = errors.New("the older app did not quit")
		case err == nil:
			if answer.Note != "" {
				fmt.Fprintln(notice, answer.Note)
			}
			return nil
		default:
			last = err
			if !spawned {
				if err := spawn(dir); err != nil {
					return err
				}
				spawned = true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("could not reach the app (see %s): %w", filepath.Join(dir, "app.log"), last)
}

func ask(dir string, r request) (response, error) {
	connection, err := net.Dial("unix", socketPath(dir))
	if err != nil {
		return response{}, err
	}
	defer connection.Close()
	if err := json.NewEncoder(connection).Encode(r); err != nil {
		return response{}, err
	}
	var answer response
	return answer, json.NewDecoder(bufio.NewReader(connection)).Decode(&answer)
}

// spawn starts the app detached from the terminal, logging next to the socket.
func spawn(dir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd := exec.Command(exe, Flag)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Host is the app's side of the socket.
type Host struct {
	listener *net.UnixListener
	build    string
}

// ErrRunning means another app already owns the socket.
var ErrRunning = errors.New("the app is already running")

// Listen claims the socket. A socket nobody answers on is a crashed app's leftover.
func Listen(dir, build string) (*Host, error) {
	path := socketPath(dir)
	if connection, err := net.Dial("unix", path); err == nil {
		connection.Close()
		return nil, ErrRunning
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	return &Host{listener: listener, build: build}, nil
}

// Close stops accepting and removes the socket.
func (h *Host) Close() error { return h.listener.Close() }

// App is what the host asks of the running app.
type App interface {
	// Open opens or focuses the directory's window.
	Open(dir string) error
	// WindowCount says how many windows are open.
	WindowCount() int
	// Quit quits the app.
	Quit()
}

// Serve handles invocations until Close.
func (h *Host) Serve(app App) {
	for {
		connection, err := h.listener.Accept()
		if err != nil {
			return
		}
		go h.handle(connection, app)
	}
}

func (h *Host) handle(connection net.Conn, app App) {
	defer connection.Close()
	var r request
	if err := json.NewDecoder(bufio.NewReader(connection)).Decode(&r); err != nil {
		return
	}
	var answer response
	if r.Build != h.build {
		if app.WindowCount() == 0 {
			// Release the name first so the new build can claim it.
			h.Close()
			json.NewEncoder(connection).Encode(response{Restarting: true})
			app.Quit()
			return
		}
		answer.Note = "pahcer-ui: the running app is another build; quit it (⌘Q) to pick up this one."
	}
	if err := app.Open(r.Dir); err != nil {
		answer.Error = err.Error()
	}
	json.NewEncoder(connection).Encode(answer)
}
