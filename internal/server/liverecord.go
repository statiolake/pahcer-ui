package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// 実行の様子は、画面とのつながりが切れても続くので、ファイルにも残す。
// つなぎ直した別のプロセスは、これを読んで続きを見せ、止めることもできる。
var (
	liveDir        = filepath.Join(".pahcer-ui", "live")
	liveRecordName = filepath.Join(liveDir, "state.json")
)

const (
	recordInterval = time.Second
	// これより長く書かれていなければ、書いていたプロセスはもういない。
	recordFresh = 10 * time.Second
)

type liveRecord struct {
	PID   int       `json:"pid"`
	State LiveState `json:"state"`
}

func writeLiveRecord(root string, state LiveState) error {
	content, err := json.Marshal(liveRecord{PID: os.Getpid(), State: state})
	if err != nil {
		return err
	}
	path := filepath.Join(root, liveRecordName)
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// readLiveRecord は、ほかのプロセスが書いた様子を返す。なければ nil。
func readLiveRecord(root string) (*liveRecord, error) {
	path := filepath.Join(root, liveRecordName)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var record liveRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return nil, err
	}
	if record.PID == os.Getpid() {
		return nil, nil
	}
	if record.State.Running && time.Since(info.ModTime()) > recordFresh {
		record.State.Running, record.State.Stopping = false, false
		record.State.Error = "実行が途中で終わりました。終わっていたケースの出力は、次に実行するとき「出力のみ」の実行として残ります"
	}
	return &record, nil
}

func stopRecorded(record *liveRecord) error {
	process, err := os.FindProcess(record.PID)
	if err != nil {
		return err
	}
	return process.Signal(syscall.SIGTERM)
}
