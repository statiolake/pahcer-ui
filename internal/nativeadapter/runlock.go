package nativeadapter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
)

const (
	runLockRefresh = 3 * time.Second
	// これより長く更新のない印は、アプリが途中で終わって残ったものとみなす。
	runLockStale = 15 * time.Second
)

// RunLock は実行中の印を .pahcer-ui/lock/run に置く。OS のファイルロックやプロセス
// の ID は WASM では使えないので、実行中は印の時刻を更新し続ける。
type RunLock struct{ Root string }

func (l RunLock) path() string { return filepath.Join(l.Root, ".pahcer-ui", "lock", "run") }

var errRunning = &application.PreconditionFailedError{Message: "このフォルダの前のテスト実行がまだ終わっていません (別のウィンドウや別のアプリで始めたものかもしれません)。終わるのを待つか、実行中のところで止めてから、もう一度実行してください。実行中のアプリを閉じた直後なら、15 秒ほど待つと実行できます"}

// Check は、いま実行を始められるかを、始める前に確かめる。
func (l RunLock) Check() error {
	if isStale(l.path()) {
		return nil
	}
	return errRunning
}

func (l RunLock) Acquire() (func(), error) {
	path := l.path()
	if err := MakeUntrackedDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	file, err := createNew(path)
	if errors.Is(err, fs.ErrExist) && isStale(path) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		file, err = createNew(path)
	}
	if errors.Is(err, fs.ErrExist) {
		return nil, errRunning
	}
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(runLockRefresh)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				// 更新できなくても実行は続ける。ほかの実行を防げなくなるだけで済む。
				_ = os.Chtimes(path, now, now)
			}
		}
	}()
	return func() {
		close(stop)
		<-stopped
		// 消せずに残っても、更新が止まるのでやがて無効になる。
		_ = os.Remove(path)
	}, nil
}

// MakeUntrackedDir は、実行の前後のコミットに中身が入らないフォルダを作る。
func MakeUntrackedDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644)
}

func createNew(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
}

func isStale(path string) bool {
	info, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist) || (err == nil && time.Since(info.ModTime()) > runLockStale)
}
