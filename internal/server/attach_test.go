package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

type attached struct {
	t      *testing.T
	stop   chan struct{}
	in     *io.PipeWriter
	lines  chan attachLine
	ended  chan error
	nextID int
	// events は応答を待つ間に届いた様子。
	events []LiveState
}

type attachLine struct {
	Type   string          `json:"type"`
	ID     int             `json:"id"`
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
	Name   string          `json:"name"`
	Data   LiveState       `json:"data"`
}

func attach(t *testing.T, folder string) *attached {
	t.Helper()
	requests, in := io.Pipe()
	out, responses := io.Pipe()
	a := &attached{t: t, stop: make(chan struct{}), in: in, lines: make(chan attachLine, 100), ended: make(chan error, 1)}
	go func() {
		a.ended <- Attach(folder, requests, responses, a.stop)
		responses.Close()
	}()
	go func() {
		scanner := bufio.NewScanner(out)
		scanner.Buffer(nil, 1<<20)
		for scanner.Scan() {
			var line attachLine
			if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
				t.Errorf("JSON でない行: %s", scanner.Text())
			}
			a.lines <- line
		}
		close(a.lines)
	}()
	t.Cleanup(func() { in.Close() })
	if first := a.next(); first.Type != "attached" {
		t.Fatalf("最初の行: %+v", first)
	}
	return a
}

func (a *attached) next() attachLine {
	a.t.Helper()
	select {
	case line := <-a.lines:
		return line
	case <-time.After(10 * time.Second):
		a.t.Fatal("応答がない")
		return attachLine{}
	}
}

func (a *attached) request(root, method, path string, body any) (int, string) {
	a.t.Helper()
	a.nextID++
	encoded, _ := json.Marshal(map[string]any{"id": a.nextID, "root": root, "method": method, "path": path, "body": body})
	fmt.Fprintf(a.in, "%s\n", encoded)
	for {
		line := a.next()
		if line.Type == "event" {
			a.events = append(a.events, line.Data)
			continue
		}
		if line.ID != a.nextID {
			a.t.Fatalf("別の要求への応答: %+v", line)
		}
		return line.Status, string(line.Body)
	}
}

// finished は実行が終わったという知らせを待つ。
func (a *attached) finished() LiveState {
	a.t.Helper()
	for {
		if len(a.events) == 0 {
			a.events = append(a.events, a.next().Data)
		}
		state := a.events[0]
		a.events = a.events[1:]
		if !state.Running {
			return state
		}
	}
}

// installPahcer は script を pahcer として PATH に置く。
func installPahcer(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("シェルスクリプトを使う")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pahcer"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

const passingPahcer = `
if [ "$1" = --version ]; then echo pahcer 0.0.0; exit; fi
echo '   Compiling answer' >&2
mkdir -p tools/out tools/err pahcer/json
echo out > tools/out/0000.txt; echo out > tools/out/0001.txt
echo '{"progress":1,"seed":1,"score":20,"relative_score":1,"execution_time":0.5,"error_message":""}'
echo '{"progress":2,"seed":0,"score":0,"relative_score":0,"execution_time":0.5,"error_message":"RE"}'
cat > pahcer/json/result_20260102_120000.json <<'END'
{"start_time":"2026-01-02T12:00:00+00:00","comment":"","tag_name":null,
"cases":[{"seed":0,"score":0,"relative_score":0,"execution_time":0.5,"error_message":"RE"},
{"seed":1,"score":20,"relative_score":100,"execution_time":0.5,"error_message":""}]}
END
`

func TestAttachServesContestsBelowTheFolder(t *testing.T) {
	installPahcer(t, passingPahcer)
	folder := t.TempDir()
	write(t, folder, "ahc/ahc001/pahcer_config.toml", sampleConfig)
	write(t, folder, "ahc/ahc001/tools/pahcer_config.toml", sampleConfig)
	write(t, folder, "node_modules/x/pahcer_config.toml", sampleConfig)
	write(t, folder, "ahc002/pahcer_config.toml", "broken")
	a := attach(t, folder)

	status, body := a.request("", "GET", "/contests", nil)
	var found struct {
		Installed bool
		Contests  []Contest
	}
	json.Unmarshal([]byte(body), &found)
	want := []Contest{{Root: filepath.Join("ahc", "ahc001"), ProblemName: "sample"}, {Root: "ahc002", ProblemName: "ahc002"}}
	if status != 200 || !found.Installed || len(found.Contests) != 2 || found.Contests[0] != want[0] || found.Contests[1] != want[1] {
		t.Errorf("%d %s", status, body)
	}
	if status, body = a.request(want[0].Root, "GET", "/api/overview", nil); status != 200 || !strings.Contains(body, `"runs":[]`) {
		t.Errorf("%d %s", status, body)
	}
	if status, body = a.request("ahc002", "GET", "/api/overview", nil); status != 500 || !strings.Contains(body, "problem_name, start_seed, end_seed, objective を読み取れません") {
		t.Errorf("壊れた設定は理由を返す: %d %s", status, body)
	}
	if status, _ = a.request("../x", "GET", "/api/overview", nil); status != 400 {
		t.Errorf("フォルダの外は開かない: %d", status)
	}
	if status, _ = a.request(".", "GET", "/api/nothing", nil); status != 404 {
		t.Errorf("ない API: %d", status)
	}
}

func TestAttachRunsAndReportsProgress(t *testing.T) {
	installPahcer(t, passingPahcer)
	folder := t.TempDir()
	write(t, folder, "pahcer_config.toml", sampleConfig)
	write(t, folder, "pahcer/json/result_20260101_000000.json", sampleResult)
	a := attach(t, folder)

	status, body := a.request(".", "POST", "/api/live", map[string]any{"comment": "はじめ"})
	if status != 200 || !strings.Contains(body, `"running":true`) {
		t.Fatalf("%d %s", status, body)
	}
	a.request(".", "POST", "/api/live/comment", map[string]any{"comment": "書き直した"})
	state := a.finished()
	if state.Error != "" || state.ExecutionID != "20260102_120000" || state.Done != 2 || state.Total != 2 || state.Failed != 1 || state.AverageScore != 10 {
		t.Errorf("%+v", state)
	}
	if v := state.VersusPrevious; v == nil || v.Failed != 1 || v.Recovered != 1 {
		t.Errorf("前の実行との差: %+v", v)
	}
	if state.RecentCases[0].Seed != 0 || state.RecentCases[0].Change != domain.ChangeFailed {
		t.Errorf("新しい順: %+v", state.RecentCases)
	}
	if state.OutputTail[0] != "   Compiling answer" {
		t.Errorf("%q", state.OutputTail)
	}
	if log, err := os.ReadFile(filepath.Join(folder, RunLogName)); err != nil || string(log) != "   Compiling answer\n" {
		t.Errorf("%q, %v", log, err)
	}
	// 実行の様子は変わり続けるので、結果のコミットに入れない。
	if ignore, err := os.ReadFile(filepath.Join(folder, liveDir, ".gitignore")); err != nil || string(ignore) != "*\n" {
		t.Errorf("%q, %v", ignore, err)
	}

	_, body = a.request(".", "GET", "/api/overview/20260102_120000?base=previous", nil)
	var detail application.RunDetail
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Run.Execution.Comment != "書き直した" || !detail.Seeds[0].FoundOutput || detail.Base == nil || detail.Base.Base.ID != "20260101_000000" {
		t.Errorf("%s", body)
	}
}

func TestAttachReportsWhyTheRunFailed(t *testing.T) {
	installPahcer(t, "if [ \"$1\" = --version ]; then exit; fi\necho 'error: expected ;' >&2; seq 1000 >&2; echo 'error: last' >&2; exit 1\n")
	a := attach(t, sampleWorkspace(t))
	a.request(".", "POST", "/api/live", nil)
	if state := a.finished(); state.Stopped || state.ExecutionID != "" || !strings.Contains(state.Error, "error: expected ;") || !strings.Contains(state.Error, "行を省略") || !strings.HasSuffix(state.Error, "error: last") {
		t.Errorf("%+v", state)
	}
	if status, body := a.request(".", "POST", "/api/live", map[string]any{"startSeed": 5, "endSeed": 5}); status != 400 {
		t.Errorf("空の範囲: %d %s", status, body)
	}
}

const slowPahcer = `
if [ "$1" = --version ]; then exit; fi
mkdir -p tools/out; echo out > tools/out/0000.txt
echo '{"progress":1,"seed":0,"score":20,"relative_score":1,"execution_time":0.5,"error_message":""}'
sleep 98765 &
wait
`

func TestAttachStopsTheWholeRun(t *testing.T) {
	installPahcer(t, slowPahcer)
	folder := sampleWorkspace(t)
	a := attach(t, folder)
	a.request(".", "POST", "/api/live", nil)
	for len(a.events) == 0 || a.events[len(a.events)-1].Done == 0 {
		a.events = append(a.events, a.next().Data)
	}
	if status, _ := a.request(".", "POST", "/api/live", nil); status != 409 {
		t.Errorf("同時に 2 つは走らせない: %d", status)
	}
	a.request(".", "POST", "/api/live/stop", nil)
	if state := a.finished(); !state.Stopped || state.ExecutionID != "" || !strings.Contains(state.Error, "出力のみ") {
		t.Errorf("%+v", state)
	}
	if output, _ := exec.Command("ps", "-eo", "args").Output(); strings.Contains(string(output), "sleep 98765") {
		t.Error("子のプロセスが残っている")
	}

	// つながりが切れても実行は続き、止めるように頼めば止まる。
	a.request(".", "POST", "/api/live", nil)
	a.in.Close()
	select {
	case err := <-a.ended:
		t.Fatalf("実行が終わる前に返った: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(a.stop)
	select {
	case err := <-a.ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("頼んでも終わらない")
	}
}

func TestAttachEmbedsTheVisualizer(t *testing.T) {
	folder := sampleWorkspace(t)
	a := attach(t, folder)
	for range 2 { // 自分が書いたページを、取得したものと取り違えない
		if status, body := a.request(".", "POST", "/api/visualizer/embed", nil); status != 200 || !strings.Contains(body, "pahcer-ui-embedded.htm") {
			t.Fatalf("%d %s", status, body)
		}
	}
	page, err := os.ReadFile(filepath.Join(folder, ".pahcer-ui/visualizer/pahcer-ui-embedded.htm"))
	if err != nil || strings.Count(string(page), "devhub.onMessage") != 1 || !strings.Contains(string(page), `src="./vis.js"`) {
		t.Errorf("%s, %v", page, err)
	}
}

// ほかのアプリの実行中は、始める前に断る。
func TestAttachRefusesWhileAnotherAppRuns(t *testing.T) {
	folder := sampleWorkspace(t)
	release, err := nativeadapter.RunLock{Root: folder}.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	a := attach(t, folder)
	if status, body := a.request(".", "POST", "/api/live", nil); status != 409 || !strings.Contains(body, "別のアプリ") {
		t.Errorf("%d %s", status, body)
	}
	release()
	if err := (nativeadapter.RunLock{Root: folder}).Check(); err != nil {
		t.Error(err)
	}
}

// 画面とつなぎ直すと別のプロセスになる。前のプロセスの実行の続きが見える。
func TestAttachFollowsARunOfAnotherProcess(t *testing.T) {
	folder := sampleWorkspace(t)
	other := liveRecord{PID: os.Getpid() + 1, State: LiveState{Running: true, Total: 3, Done: 1}}
	record := func() {
		content, _ := json.Marshal(other)
		write(t, folder, liveRecordName, string(content))
	}
	record()
	a := attach(t, folder)
	if _, body := a.request(".", "GET", "/api/live", nil); !strings.Contains(body, `"done":1`) {
		t.Errorf("%s", body)
	}
	if status, _ := a.request(".", "POST", "/api/live", nil); status != 409 {
		t.Errorf("同時に 2 つは走らせない: %d", status)
	}
	other.State.Running, other.State.Done, other.State.ExecutionID = false, 3, "x"
	record()
	if state := a.finished(); state.ExecutionID != "x" {
		t.Errorf("%+v", state)
	}
	// 終わってからつなぎ直しても、最後の実行がどうなったかがわかる。
	if _, body := attach(t, folder).request(".", "GET", "/api/live", nil); !strings.Contains(body, `"executionId":"x"`) {
		t.Errorf("%s", body)
	}
	// その次の実行も追う。
	other.State.Running, other.State.ExecutionID = true, ""
	record()
	if _, body := a.request(".", "GET", "/api/live", nil); !strings.Contains(body, `"running":true`) {
		t.Errorf("%s", body)
	}

	// 書き手がいなくなった記録は、いつまでも実行中とはみなさない。
	other.State.Running = true
	record()
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(folder, liveRecordName), old, old); err != nil {
		t.Fatal(err)
	}
	if found, err := readLiveRecord(folder); err != nil || found.State.Running || found.State.Error == "" {
		t.Errorf("%+v, %v", found, err)
	}
}
