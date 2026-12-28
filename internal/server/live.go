package server

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

// 実行の段階。
const (
	livePreparing = "preparing"
	liveCompiling = "compiling"
	liveCases     = "cases"
	liveSaving    = "saving"
)

const (
	// 経過を知らせる間隔。1 秒に何百ケース終わっても、画面はこれより忙しくならない。
	liveInterval = 150 * time.Millisecond
	// 画面に出す、終わったばかりのケースの数。
	liveRecentCases = 8
	liveOutputLines = 6
)

// RunLogName は、最後の実行で pahcer やコンパイラが表示したものを残すファイル。
var RunLogName = filepath.Join(liveDir, "output.log")

// LiveSeed は終わったケースと、前の実行からの変化。
type LiveSeed struct {
	nativeadapter.LiveCase
	RelativeScore     float64           `json:"relativeScore"`
	BaseRelativeScore float64           `json:"baseRelativeScore"`
	Change            domain.SeedChange `json:"change"`
}

// LiveState は、いま走っている (または最後に走った) 実行の様子。
type LiveState struct {
	Running         bool   `json:"running"`
	Phase           string `json:"phase"`
	StartTimeMillis int64  `json:"startTimeMillis"`
	Comment         string `json:"comment"`
	Total           int    `json:"total"`
	Done            int    `json:"done"`
	Failed          int    `json:"failed"`
	// 終わったケースだけの平均。
	AverageScore         float64 `json:"averageScore"`
	AverageRelativeScore float64 `json:"averageRelativeScore"`
	// VersusPrevious は、終わったケースだけを前の実行と比べたもの。
	VersusPrevious *application.OverviewDifference `json:"versusPrevious"`
	// RecentCases は新しい順。
	RecentCases []LiveSeed `json:"recentCases"`
	// OutputTail は、ケースの結果でない表示の最後の数行。
	OutputTail []string `json:"outputTail"`

	// 以下は終わってから入る。
	Stopping bool `json:"stopping"`
	Stopped  bool `json:"stopped"`
	// ExecutionID はできた実行。スコアが残らなかったときは空。
	ExecutionID string   `json:"executionId"`
	Messages    []string `json:"messages"`
	Error       string   `json:"error"`
}

// live は 1 つのワークスペースの実行を、画面とは別に進める。
type live struct {
	h *handler
	// overview は比べる相手を選ぶ。
	overview application.Overview
	// notify は様子が変わるたびに呼ばれる。続けて呼ばれすぎないようにしてある。
	notify func(LiveState)

	mutex    sync.Mutex
	state    LiveState
	stop     chan struct{}
	ended    chan struct{}
	baseline application.RunBaseline
	scores   []domain.SeedScore
	output   *os.File
	timer    *time.Timer
	// inherited は、最後の実行がほかのプロセスのものだったときの、その様子。
	inherited *LiveState
}

type liveRunRequest struct {
	StartSeed        *int   `json:"startSeed"`
	EndSeed          *int   `json:"endSeed"`
	FreezeBestScores bool   `json:"freezeBestScores"`
	Comment          string `json:"comment"`
}

func (l *live) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/live", api(func(*http.Request) (any, error) {
		if _, err := l.follow(); err != nil {
			return nil, err
		}
		return l.current(), nil
	}))
	mux.HandleFunc("POST /api/live", api(func(r *http.Request) (any, error) {
		request, err := decode[liveRunRequest](r)
		if err != nil {
			return nil, err
		}
		return l.start(request)
	}))
	mux.HandleFunc("POST /api/live/stop", api(func(*http.Request) (any, error) {
		if record, err := readLiveRecord(l.h.root); err != nil {
			return nil, err
		} else if record != nil && record.State.Running {
			return record.State, stopRecorded(record)
		}
		return l.requestStop(), nil
	}))
	mux.HandleFunc("POST /api/live/comment", api(func(r *http.Request) (any, error) {
		body, err := decode[struct {
			Comment string `json:"comment"`
		}](r)
		if err != nil {
			return nil, err
		}
		l.mutex.Lock()
		defer l.mutex.Unlock()
		if !l.state.Running {
			return nil, &httpError{http.StatusConflict, "実行はもう終わっています"}
		}
		l.state.Comment = body.Comment
		return l.snapshot(), nil
	}))
}

// start は実行を始め、終わるのを待たずに返す。
func (l *live) start(request liveRunRequest) (LiveState, error) {
	config, err := l.h.config.FindNormal()
	if err != nil {
		return LiveState{}, err
	}
	if config == nil {
		return LiveState{}, &httpError{http.StatusConflict, "pahcer_config.toml がありません。先に初期化してください"}
	}
	chosen, err := config.WithSeedRange(request.StartSeed, request.EndSeed)
	if err != nil {
		return LiveState{}, badRequest("%v", err)
	}
	if chosen.EndSeed == chosen.StartSeed {
		return LiveState{}, badRequest("走らせる seed がありません。終わりの seed は始まりより大きくしてください")
	}
	running := &httpError{http.StatusConflict, "すでに実行しています。終わるのを待つか、止めてからもう一度実行してください"}
	if record, err := readLiveRecord(l.h.root); err != nil {
		return LiveState{}, err
	} else if record != nil && record.State.Running {
		return LiveState{}, running
	}
	// ほかのアプリの実行は様子を見せられないので、始める前に断る。
	if err := (nativeadapter.RunLock{Root: l.h.root}).Check(); err != nil && !l.current().Running {
		return LiveState{}, &httpError{http.StatusConflict, err.Error()}
	}
	baseline, err := l.overview.Baseline(chosen.StartSeed, chosen.EndSeed)
	if err != nil {
		return LiveState{}, err
	}
	logPath := filepath.Join(l.h.root, RunLogName)
	if err := nativeadapter.MakeUntrackedDir(filepath.Dir(logPath)); err != nil {
		return LiveState{}, err
	}

	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.state.Running {
		return LiveState{}, running
	}
	if l.output, err = os.Create(logPath); err != nil {
		return LiveState{}, err
	}
	l.baseline, l.scores = baseline, nil
	l.stop, l.ended = make(chan struct{}), make(chan struct{})
	l.state = LiveState{
		Running:         true,
		Phase:           livePreparing,
		StartTimeMillis: time.Now().UnixMilli(),
		Comment:         request.Comment,
		Total:           chosen.EndSeed - chosen.StartSeed,
	}
	l.inherited = nil
	if err := writeLiveRecord(l.h.root, l.state); err != nil {
		l.state.Running = false
		return LiveState{}, errors.Join(err, l.output.Close())
	}
	go l.record(l.ended)
	go l.run(request)
	return l.snapshot(), nil
}

func (l *live) run(request liveRunRequest) {
	before := map[string]bool{}
	executions, err := l.h.executions.FindAll()
	for _, execution := range executions {
		before[execution.ID] = true
	}
	result := application.RunResult{}
	if err == nil {
		run := l.h.run
		run.Pahcer = livePahcer{live: l}
		result, err = run.Handle(application.RunRequest{
			StartSeed:        request.StartSeed,
			EndSeed:          request.EndSeed,
			FreezeBestScores: request.FreezeBestScores,
			ConfirmGitIntegration: func() (bool, error) {
				return false, errors.New("Git 連携を使うかどうかを先に設定してください")
			},
		})
	}
	id, comment := "", ""
	if executions, findErr := l.h.executions.FindAll(); findErr != nil {
		err = errors.Join(err, findErr)
	} else {
		for _, execution := range executions {
			if !before[execution.ID] && !execution.OutputOnly {
				id = execution.ID
				break
			}
		}
	}

	// メモは走っている間も書き換えられるので、できた実行に最後につける。
	for id != "" {
		l.mutex.Lock()
		if l.state.Comment == comment {
			break // ロックしたまま終わりにするので、書き換えを取りこぼさない
		}
		comment = l.state.Comment
		l.mutex.Unlock()
		if _, updateErr := application.UpdateComment(l.h.executions, id, comment); updateErr != nil {
			err = errors.Join(err, updateErr)
			l.mutex.Lock()
			break
		}
	}
	if id == "" {
		l.mutex.Lock()
	}
	defer l.mutex.Unlock()
	l.state.Running, l.state.Stopping = false, false
	l.state.ExecutionID, l.state.Messages = id, result.Messages
	if err != nil {
		l.state.Error = err.Error()
	}
	l.state.Stopped = errors.Is(err, nativeadapter.ErrStopped)
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	if closeErr := l.output.Close(); closeErr != nil && l.state.Error == "" {
		l.state.Error = closeErr.Error()
	}
	if recordErr := writeLiveRecord(l.h.root, l.snapshot()); recordErr != nil && l.state.Error == "" {
		l.state.Error = recordErr.Error()
	}
	l.notify(l.snapshot())
	close(l.ended)
}

// record は、走っている間の様子をファイルに書き続ける。
func (l *live) record(ended <-chan struct{}) {
	ticker := time.NewTicker(recordInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ended:
			return
		case <-ticker.C:
		}
		l.mutex.Lock()
		if l.state.Running {
			if err := writeLiveRecord(l.h.root, l.snapshot()); err != nil {
				log.Printf("live: %v", err)
			}
		}
		l.mutex.Unlock()
	}
}

// follow は、ほかのプロセスが走らせた実行の様子を取り込み、知らせるべき変化があれば
// 返す。初めて見たときにもう終わっていた実行は、取り込むだけで知らせない。
func (l *live) follow() (*LiveState, error) {
	record, err := readLiveRecord(l.h.root)
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if err != nil || record == nil || l.state.Running {
		return nil, err
	}
	wasRunning := l.inherited != nil && l.inherited.Running
	l.inherited = &record.State
	if !record.State.Running && !wasRunning {
		return nil, nil
	}
	return l.inherited, nil
}

// livePahcer は、走っている間の様子を live に伝える Pahcer。
type livePahcer struct {
	live *live
}

func (p livePahcer) IsInstalled() (bool, error) { return p.live.h.pahcer.IsInstalled() }

func (p livePahcer) Init(request application.InitRequest) error {
	return p.live.h.pahcer.Init(request)
}

func (p livePahcer) Run(settingFile string, freezeBestScores bool) error {
	l := p.live
	l.change(func() { l.state.Phase = liveCompiling })
	err := nativeadapter.LivePahcer{
		Pahcer:   l.h.pahcer,
		OnCase:   func(c nativeadapter.LiveCase) { l.change(func() { l.addCase(c) }) },
		OnOutput: func(line string) { l.change(func() { l.addOutput(line) }) },
		Stop:     l.stop,
	}.Run(settingFile, freezeBestScores)
	l.change(func() { l.state.Phase = liveSaving })
	return err
}

func (l *live) addCase(c nativeadapter.LiveCase) {
	s := &l.state
	s.Phase = liveCases
	base, hasBase := l.baseline.Scores[c.Seed]
	// 最良を更新したケースは、終わればそれ自身が最良になる。
	best, hasBest := l.baseline.BestScores[c.Seed]
	if c.Score > 0 && (!hasBest || domain.CompareSeed(c.Score, best, true, l.baseline.Objective) == domain.ChangeBetter) {
		l.baseline.BestScores[c.Seed] = c.Score
		best, hasBest = c.Score, true
	}
	relative := domain.RelativeScore(c.Score, best, hasBest, l.baseline.Objective)
	s.AverageScore += (c.Score - s.AverageScore) / float64(s.Done+1)
	s.AverageRelativeScore += (relative - s.AverageRelativeScore) / float64(s.Done+1)
	s.Done++
	if c.Score <= 0 {
		s.Failed++
	}
	l.scores = append(l.scores, domain.SeedScore{Seed: c.Seed, Score: c.Score})
	change := domain.CompareSeed(c.Score, base, hasBase, l.baseline.Objective)
	s.RecentCases = append([]LiveSeed{{
		LiveCase:          c,
		RelativeScore:     relative,
		BaseRelativeScore: domain.RelativeScore(base, best, hasBest, l.baseline.Objective),
		Change:            change,
	}}, s.RecentCases[:min(len(s.RecentCases), liveRecentCases-1)]...)
}

func (l *live) addOutput(line string) {
	l.output.WriteString(line + "\n")
	if line = strings.TrimRight(line, " \t\r"); line == "" {
		return
	}
	s := &l.state
	s.OutputTail = append(s.OutputTail[max(0, len(s.OutputTail)-liveOutputLines+1):len(s.OutputTail):len(s.OutputTail)], line)
}

// change は様子を変え、少し置いてからまとめて知らせる。
func (l *live) change(apply func()) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	apply()
	if l.timer == nil {
		l.timer = time.AfterFunc(liveInterval, func() {
			l.mutex.Lock()
			defer l.mutex.Unlock()
			if l.state.Running && l.timer != nil {
				l.timer = nil
				l.notify(l.snapshot())
			}
		})
	}
}

// snapshot はロックを持って呼ぶ。
func (l *live) snapshot() LiveState {
	state := l.state
	if previous := l.baseline.Previous; previous != nil && len(l.scores) > 0 {
		difference := domain.CompareRuns(l.scores, l.baseline.Scores, l.baseline.BestScores, l.baseline.Objective)
		if difference.CommonSeeds > 0 {
			state.VersusPrevious = &application.OverviewDifference{Base: *previous, RunDifference: difference}
		}
	}
	return state
}

func (l *live) current() LiveState {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.inherited != nil {
		return *l.inherited
	}
	return l.snapshot()
}

func (l *live) requestStop() LiveState {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.state.Running && !l.state.Stopping {
		l.state.Stopping = true
		close(l.stop)
	}
	return l.snapshot()
}

// wait は、自分が走らせている実行が終わるのを待つ。
func (l *live) wait() {
	l.mutex.Lock()
	running, ended := l.state.Running, l.ended
	l.mutex.Unlock()
	if running {
		<-ended
	}
}
