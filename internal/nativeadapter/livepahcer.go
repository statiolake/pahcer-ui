//go:build !js

package nativeadapter

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// LiveCase は、実行中に pahcer が 1 ケース終えるごとに書く結果。
type LiveCase struct {
	Seed          int     `json:"seed"`
	Score         float64 `json:"score"`
	ExecutionTime float64 `json:"executionTime"`
	ErrorMessage  string  `json:"errorMessage"`
}

// ErrStopped は、利用者が実行を止めたことを表す。
var ErrStopped = errors.New("実行を止めました")

// LivePahcer は、終わったケースから順に知らせ、途中で止められる Pahcer。
type LivePahcer struct {
	Pahcer
	// OnCase は 1 ケース終わるごとに呼ばれる。
	OnCase func(LiveCase)
	// OnOutput は、ケースの結果でない行 (コンパイルの表示など) ごとに呼ばれる。
	OnOutput func(line string)
	// Stop を閉じると、実行しているものをすべて止める。
	Stop <-chan struct{}
}

const (
	// 止めるように頼んでから、強制的に終わらせるまでの猶予。
	stopGrace = 3 * time.Second
	// 失敗の理由に添える表示の行数。コンパイルエラーは最初のものが、異常終了は最後の
	// ものが大切なので、両方を残す。
	failureHeadLines = 200
	failureTailLines = 40
	maxLineBytes     = 1 << 20
)

func (p LivePahcer) Run(settingFile string, freezeBestScores bool) error {
	args := []string{"run", "--json"}
	if settingFile != "" {
		args = append(args, "--setting-file", settingFile)
	}
	if freezeBestScores {
		args = append(args, "--freeze-best-scores")
	}
	cmd := exec.Command("pahcer", args...)
	cmd.Dir = p.Root
	// pahcer はコンパイラや解答を子として走らせる。まとめて止められるように、
	// 1 つのグループにする。
	inOwnGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	ended := make(chan struct{})
	stopped := make(chan bool, 1)
	go func() {
		select {
		case <-ended:
			stopped <- false
			return
		case <-p.Stop:
		}
		terminateGroup(cmd)
		select {
		case <-ended:
		case <-time.After(stopGrace):
			killGroup(cmd)
		}
		stopped <- true
	}()

	var mutex sync.Mutex
	said := failureOutput{}
	output := func(line string) {
		mutex.Lock()
		defer mutex.Unlock()
		said.add(line)
		p.OnOutput(line)
	}
	var reading sync.WaitGroup
	reading.Go(func() {
		eachLine(stdout, func(line string) {
			if found, ok := parseLiveCase(line); ok {
				p.OnCase(found)
				return
			}
			output(line)
		})
	})
	reading.Go(func() { eachLine(stderr, output) })
	reading.Wait()
	err = cmd.Wait()
	close(ended)
	if <-stopped {
		return ErrStopped
	}
	if err != nil {
		return fmt.Errorf("pahcer run が失敗しました (%w)\n%s", err, said.text())
	}
	return nil
}

// failureOutput は、表示の先頭と末尾を残す。
type failureOutput struct {
	head, tail []string
	omitted    int
}

func (o *failureOutput) add(line string) {
	if len(o.head) < failureHeadLines {
		o.head = append(o.head, line)
		return
	}
	o.tail = append(o.tail, line)
	if len(o.tail) > failureTailLines {
		o.tail = o.tail[1:]
		o.omitted++
	}
}

func (o *failureOutput) text() string {
	lines := o.head
	if o.omitted > 0 {
		lines = append(lines, fmt.Sprintf("… (%d 行を省略)", o.omitted))
	}
	return strings.Trim(strings.Join(append(lines, o.tail...), "\n"), "\n")
}

// parseLiveCase は `pahcer run --json` の 1 行を読む。コンパイラなどの表示も
// 同じ標準出力に混ざるので、ケースの結果でなければ ok は false になる。
func parseLiveCase(line string) (result LiveCase, ok bool) {
	if !strings.HasPrefix(line, "{") {
		return LiveCase{}, false
	}
	var record struct {
		Seed          *int     `json:"seed"`
		Score         *float64 `json:"score"`
		ExecutionTime float64  `json:"execution_time"`
		ErrorMessage  string   `json:"error_message"`
	}
	if json.Unmarshal([]byte(line), &record) != nil || record.Seed == nil || record.Score == nil {
		return LiveCase{}, false
	}
	return LiveCase{Seed: *record.Seed, Score: *record.Score, ExecutionTime: record.ExecutionTime, ErrorMessage: record.ErrorMessage}, true
}

// eachLine は 1 行ずつ渡す。長すぎる行は途中で切り、残りは読み捨てる。
func eachLine(source io.Reader, handle func(string)) {
	reader := bufio.NewReaderSize(source, 64<<10)
	var line []byte
	for {
		part, isPrefix, err := reader.ReadLine()
		if err != nil {
			if len(line) > 0 {
				handle(string(line))
			}
			return
		}
		if len(line) < maxLineBytes {
			line = append(line, part...)
		}
		if !isPrefix {
			handle(string(line))
			line = line[:0]
		}
	}
}
