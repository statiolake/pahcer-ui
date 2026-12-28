package application

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// RunRequest describes one `pahcer run`.
type RunRequest struct {
	// StartSeed and EndSeed override the config's half-open range when set.
	StartSeed, EndSeed *int
	FreezeBestScores   bool
	// ConfirmGitIntegration asks the user the first time Git integration is
	// needed.
	ConfirmGitIntegration func() (bool, error)
}

// RunResult carries the messages to show the user.
type RunResult struct {
	Messages []string `json:"messages"`
}

// Run performs a test run: commits the source if Git integration is on, runs
// pahcer, archives and analyzes the outputs, and commits the results.
//
// pahcer は出力を tools/ の決まった場所へ書き、結果は全ケースが終わってから
// まとめて書く。中断されると結果は書かれず、出力だけが残る。そこで tools/ の
// 出力は消さず、必ずどれか 1 つの実行の下へ移す。
type Run struct {
	Pahcer     Pahcer
	Git        Git
	Setting    GitIntegrationSetting
	Files      CaseFiles
	Executions ExecutionRepository
	TestCases  TestCaseRepository
	Config     PahcerConfigRepository
	// Running は実行中かどうか。tools/ は 1 つしかないので、同時には実行しない。
	Running *atomic.Bool
}

func (r Run) Handle(request RunRequest) (RunResult, error) {
	result := RunResult{Messages: []string{}}
	if !r.Running.CompareAndSwap(false, true) {
		return result, &PreconditionFailedError{Message: "前のテスト実行がまだ終わっていません。終わるのを待つか、実行中のターミナルで Ctrl+C を押して止めてから、もう一度実行してください"}
	}
	defer r.Running.Store(false)

	if err := r.putAwayLeftovers(&result); err != nil {
		return result, err
	}
	before, err := r.Executions.FindAll()
	if err != nil {
		return result, err
	}
	sourceCommit, err := r.commitSource(request, &result)
	if err != nil {
		return result, err
	}
	if len(before) > 0 {
		waitUntilNextSecond(before[0].StartTime)
	}
	runErr := r.runPahcer(request)

	// pahcer の終了コードは、結果があるかどうかを教えてくれない (VS Code は
	// ターミナルを閉じられると終了コードを返さない)。結果が増えたかで判断する。
	execution, err := r.findNew(before)
	if err != nil {
		return result, errors.Join(runErr, err)
	}
	if execution == nil {
		return result, r.keepInterrupted(sourceCommit, runErr)
	}
	if err := r.putAway(execution, sourceCommit); err != nil {
		return result, errors.Join(runErr, err)
	}
	return result, errors.Join(runErr, r.commitResults(*execution, &result))
}

// waitUntilNextSecond は previous と同じ秒のうちは待つ。pahcer は結果のファイル名を
// 開始時刻の秒で決めるので、同じ秒に始めると前の結果を上書きしてしまう。
func waitUntilNextSecond(previous time.Time) {
	if wait := time.Until(previous.Truncate(time.Second).Add(time.Second)); wait > 0 && wait <= time.Second {
		time.Sleep(wait)
	}
}

// findNew は before になかった実行のうち最新のものを返す。なければ nil。
func (r Run) findNew(before []domain.Execution) (*domain.Execution, error) {
	known := make(map[string]bool, len(before))
	for _, execution := range before {
		known[execution.ID] = true
	}
	after, err := r.Executions.FindAll()
	if err != nil {
		return nil, err
	}
	for _, execution := range after {
		if !known[execution.ID] {
			return &execution, nil
		}
	}
	return nil, nil
}

// putAway は tools/ の出力を実行の下へ移し、比較に使う値を読み取っておく。
func (r Run) putAway(execution *domain.Execution, commitHash string) error {
	if err := r.Files.ArchiveOutputs(execution.ID); err != nil {
		return err
	}
	if err := r.analyze(execution.ID); err != nil {
		return err
	}
	if commitHash == "" {
		return nil
	}
	execution.CommitHash = commitHash
	return r.Executions.Upsert(*execution)
}

// putAwayOutputOnly は結果のない出力を、それだけの新しい実行として残す。
func (r Run) putAwayOutputOnly(pending PendingOutputs, commitHash string) (*domain.Execution, error) {
	for sequence := 1; ; sequence++ {
		id := domain.NewOutputOnlyID(pending.Last, sequence)
		existing, err := r.Executions.FindByID(id)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			execution := domain.Execution{ID: id, StartTime: pending.Last, OutputOnly: true}
			return &execution, r.putAway(&execution, commitHash)
		}
	}
}

// keepInterrupted は、結果を書かずに終わった実行の出力を残し、何が残ったかを
// エラーとして伝える。
func (r Run) keepInterrupted(commitHash string, runErr error) error {
	pending, err := r.Files.PendingOutputs()
	if err != nil {
		return errors.Join(runErr, err)
	}
	if pending == nil {
		if runErr != nil {
			return runErr
		}
		return &PreconditionFailedError{Message: "pahcer が結果も出力も残さずに終わりました。pahcer の表示を確認してから、もう一度実行してください"}
	}
	execution, err := r.putAwayOutputOnly(*pending, commitHash)
	if err != nil {
		return errors.Join(runErr, err)
	}
	message := fmt.Sprintf("pahcer が結果を書く前に終わりました。終わっていた %d ケースの出力は「%s 出力のみ」として保存しました。スコアは pahcer が全ケースの終了後にまとめて書くため、残っていません", pending.CaseCount, execution.LongTitle())
	if runErr != nil {
		return fmt.Errorf("%s (%w)", message, runErr)
	}
	return &PreconditionFailedError{Message: message}
}

// putAwayLeftovers は、ターミナルから直接実行したときや、アプリが途中で終わった
// ときに tools/ へ残った出力を、次の実行に上書きされる前に移す。
func (r Run) putAwayLeftovers(result *RunResult) error {
	pending, err := r.Files.PendingOutputs()
	if err != nil || pending == nil {
		return err
	}
	owner, err := r.leftoverOwner(*pending)
	if err != nil {
		return err
	}
	title := ""
	if owner != nil {
		title = owner.LongTitle()
		err = r.putAway(owner, "")
	} else if owner, err = r.putAwayOutputOnly(*pending, ""); err == nil {
		title = owner.LongTitle() + " 出力のみ"
	}
	if err != nil {
		return err
	}
	result.Messages = append(result.Messages, fmt.Sprintf("tools/ に残っていた %d ケースの出力を「%s」に保存しました", pending.CaseCount, title))
	return nil
}

// leftoverOwner は残っていた出力を書いた実行を返す。最新の結果がまだ出力を
// 持たず、すべての出力がその開始から結果の書き込みまでに書かれたときだけ、
// その実行のものとみなす。そうでなければ nil。
func (r Run) leftoverOwner(pending PendingOutputs) (*domain.Execution, error) {
	executions, err := r.Executions.FindAll()
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(executions, func(e domain.Execution) bool { return !e.OutputOnly })
	if index < 0 {
		return nil, nil
	}
	latest := executions[index]
	written, err := r.Executions.ResultWrittenAt(latest.ID)
	if err != nil {
		return nil, err
	}
	if pending.First.Before(latest.StartTime.Truncate(time.Second)) || pending.Last.After(written) {
		return nil, nil
	}
	testCases, err := r.TestCases.FindByExecutionID(latest.ID)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(testCases, func(t domain.TestCase) bool { return t.FoundOutput }) {
		return nil, nil
	}
	return &latest, nil
}

// runPahcer uses a temporary setting file only when the seed range is overridden.
func (r Run) runPahcer(request RunRequest) (err error) {
	if request.StartSeed == nil && request.EndSeed == nil {
		return r.Pahcer.Run("", request.FreezeBestScores)
	}
	config, err := requireConfig(r.Config)
	if err != nil {
		return err
	}
	if config, err = config.WithSeedRange(request.StartSeed, request.EndSeed); err != nil {
		return err
	}
	settingFile, err := r.Config.SaveTemporary(config)
	defer func() { err = errors.Join(err, r.Config.DeleteTemporary()) }()
	if err != nil {
		return err
	}
	return r.Pahcer.Run(settingFile, request.FreezeBestScores)
}

// gitIntegrationEnabled resolves the setting, asking once. Outside a Git
// repository the question is pointless, so it stays undecided.
func (r Run) gitIntegrationEnabled(request RunRequest) (bool, error) {
	setting, err := r.Setting.Get()
	if err != nil {
		return false, err
	}
	if setting != nil {
		return *setting, nil
	}
	isRepository, err := r.Git.IsRepository()
	if err != nil || !isRepository {
		return false, err
	}
	enabled, err := request.ConfirmGitIntegration()
	if err != nil {
		return false, err
	}
	return enabled, r.Setting.Set(enabled)
}

// GitIntegrationUndecided reports whether the next run would ask the user,
// so a UI can ask before starting instead of in the middle.
func (r Run) GitIntegrationUndecided() (bool, error) {
	setting, err := r.Setting.Get()
	if err != nil || setting != nil {
		return false, err
	}
	return r.Git.IsRepository()
}

// A failed commit does not stop the run: the message tells the user, and the
// results are still worth having.
func (r Run) commitSource(request RunRequest, result *RunResult) (string, error) {
	enabled, err := r.gitIntegrationEnabled(request)
	if err != nil || !enabled {
		return "", err
	}
	hash, err := r.Git.CommitAll("Run")
	if err != nil {
		result.Messages = append(result.Messages, fmt.Sprintf("コミット作成に失敗しました: %v", err))
		return "", nil
	}
	result.Messages = append(result.Messages, "コミット作成: "+shortHash(hash))
	return hash, nil
}

func (r Run) commitResults(execution domain.Execution, result *RunResult) error {
	setting, err := r.Setting.Get()
	if err != nil || setting == nil || !*setting {
		return err
	}
	stats, err := r.executionStats(execution)
	if err != nil {
		return err
	}
	message := fmt.Sprintf("Results - %d cases, total score: %s, avg: %.2f", stats.CaseCount, strconv.FormatFloat(stats.TotalScore, 'f', -1, 64), stats.AverageScore)
	hash, err := r.Git.CommitAll(message)
	if err != nil {
		result.Messages = append(result.Messages, fmt.Sprintf("結果コミット作成に失敗しました: %v", err))
		return nil
	}
	result.Messages = append(result.Messages, "結果コミット作成: "+shortHash(hash))
	return nil
}

func (r Run) executionStats(execution domain.Execution) (domain.ExecutionStats, error) {
	config, err := requireConfig(r.Config)
	if err != nil {
		return domain.ExecutionStats{}, err
	}
	testCases, err := r.TestCases.FindByExecutionID(execution.ID)
	if err != nil {
		return domain.ExecutionStats{}, err
	}
	scores := make([]domain.SeedScore, 0, len(testCases))
	results := make([]domain.CaseResult, 0, len(testCases))
	for _, t := range testCases {
		scores = append(scores, domain.SeedScore{Seed: t.Seed, Score: t.Score})
		results = append(results, domain.CaseResult{ExecutionID: t.ExecutionID, Seed: t.Seed, Score: t.Score, ExecutionTime: t.ExecutionTime})
	}
	best := domain.BestScores(scores, config.Objective)
	return domain.CalculateExecutionStats([]domain.Execution{execution}, results, best, config.Objective)[0], nil
}

// analyze saves what comparisons need from the input and stderr files.
func (r Run) analyze(executionID string) error {
	testCases, err := r.TestCases.FindByExecutionID(executionID)
	if err != nil {
		return err
	}
	for _, t := range testCases {
		input, err := r.Files.ReadExcerpt(CaseFileInput, executionID, t.Seed)
		if err != nil {
			return err
		}
		stderr, err := r.Files.ReadExcerpt(CaseFileError, executionID, t.Seed)
		if err != nil {
			return err
		}
		t.FirstInputLine = domain.FirstLine(input.Head)
		t.StderrVars = domain.ParseStderrVariables(stderr)
		if err := r.TestCases.Upsert(t); err != nil {
			return err
		}
	}
	return nil
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
