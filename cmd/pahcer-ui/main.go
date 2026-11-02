// Command pahcer-ui opens a pahcer workspace in a lightweight native window.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/statiolake/vscode-pahcer-ui/internal/server"
)

const usage = `Usage: pahcer-ui [options] [directory]

Open a directory (default: the current one) in Pahcer UI. The directory may be
anywhere inside a pahcer workspace.

Options:
  -C, --workspace <dir>  Directory to open
  --no-window            Do not open a window; print a URL for a browser
  -h, --help             Show this help

On macOS one resident app shows every workspace: the first invocation starts
it, and each invocation opens (or brings forward) the workspace's window and
returns at once. Elsewhere, --no-window is the only mode.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pahcer-ui:", err)
		os.Exit(1)
	}
}

type options struct {
	directory string
	noWindow  bool
	help      bool
	// debugSnapshot opens the window, runs debugScript, and saves a PNG.
	debugSnapshot, debugScript string
}

func parse(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value := func() (string, error) {
			i++
			if i == len(args) {
				return "", fmt.Errorf("%s requires a value", arg)
			}
			return args[i], nil
		}
		var err error
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			o.help = true
		case arg == "--no-window":
			o.noWindow = true
		case arg == "-C" || arg == "--workspace":
			o.directory, err = value()
		case arg == "--debug-snapshot":
			o.debugSnapshot, err = value()
		case arg == "--debug-script":
			o.debugScript, err = value()
		case len(arg) > 0 && arg[0] == '-':
			err = fmt.Errorf("unknown option: %s", arg)
		case o.directory != "":
			err = fmt.Errorf("unexpected argument: %s", arg)
		default:
			o.directory = arg
		}
		if err != nil {
			return o, err
		}
	}
	return o, nil
}

func run(args []string) error {
	if len(args) == 1 && args[0] == residentFlag {
		return runResident()
	}
	o, err := parse(args)
	if err != nil {
		return err
	}
	if o.help {
		fmt.Print(usage)
		return nil
	}
	directory, err := filepath.Abs(orCurrent(o.directory))
	if err != nil {
		return err
	}
	info, err := os.Stat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", directory)
	}
	if o.debugSnapshot != "" {
		return runDebugSnapshot(directory, o.debugSnapshot, o.debugScript)
	}
	if o.noWindow {
		return serve(directory)
	}
	return openWindow(directory)
}

func orCurrent(directory string) string {
	if directory == "" {
		return "."
	}
	return directory
}

// workspaceRoot is the nearest directory at or above dir with a
// pahcer_config.toml. Without one, dir is its own root, so the UI can offer to
// initialize it.
func workspaceRoot(dir string) (string, error) {
	for current := dir; ; current = filepath.Dir(current) {
		_, err := os.Stat(filepath.Join(current, "pahcer_config.toml"))
		if err == nil {
			return current, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if filepath.Dir(current) == current {
			return dir, nil
		}
	}
}

// serve runs the server without a window until interrupted.
func serve(directory string) error {
	root, err := workspaceRoot(directory)
	if err != nil {
		return err
	}
	s, err := server.Start(root)
	if err != nil {
		return err
	}
	defer s.Close()
	fmt.Println(s.URL)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	return nil
}
