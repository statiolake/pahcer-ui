package application

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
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
	// Lock は、1 つしかない tools/ を同時に使わないようにする。
	Lock RunLock
}

func (r Run) Handle(request RunRequest) (RunResult, error) {
	result := RunResult{Messages: []string{}}
	release, err := r.Lock.Acquire()
	if err != nil {
		return result, err
	}
	defer release()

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
	for _, execution := range before {
		waitUntilNextSecond(execution.StartTime)
	}
	runErr := r.runPahcer(request)

	// pahcer の終了コードは、結果があるかどうかを教えてくれない (VS Code は
	// ターミナルを閉じられると終了コードを返さない)。結果が増えたかで判断する。
	execution, err := r.findNew(before)
	if err != nil {
		return result, errors.Join(runErr, err)
	}
	if execution == nil {
		err := r.keepInterrupted(sourceCommit, runErr, &result)
		return result, err
	}
	if err := r.putAway(execution, sourceCommit, &result); err != nil {
		return result, errors.Join(runErr, err)
	}
	if execution.Problem != "" {
		return result, errors.Join(runErr, &PreconditionFailedError{Message: "pahcer が書いた結果を読めませんでした。終わっていたケースの出力は保存しました: " + execution.Problem})
	}
	err = r.commitResults(*execution, &result)
	return result, errors.Join(runErr, err)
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

// putAway は tools/ の出力を実行の下へ移し、比較に使う値を読み取っておく。途中で
// 失敗しても、できるところまで進める。
func (r Run) putAway(execution *domain.Execution, commitHash string, result *RunResult) error {
	if commitHash != "" {
		execution.CommitHash = commitHash
		if err := r.Executions.Upsert(*execution); err != nil {
			return err
		}
	}
	return errors.Join(r.Files.ArchiveOutputs(execution.ID), r.analyze(execution.ID), r.keepLargeArchivesOutOfGit(execution.ID, result))
}

func (r Run) keepLargeArchivesOutOfGit(executionID string, result *RunResult) error {
	large, err := r.Files.KeepLargeArchivesOutOfGit(executionID)
	if err != nil || large.IgnoreFile == "" {
		return err
	}
	setting, err := r.Setting.Get()
	if err != nil {
		return err
	}
	undecided, err := r.GitIntegrationUndecided()
	if err != nil {
		return err
	}
	if undecided || (setting != nil && *setting) {
		result.Messages = append(result.Messages, fmt.Sprintf("この実行の出力 (%d MB) は大きいため、Git のコミットには含めません。含めるには %s を消してください", large.Bytes>>20, large.IgnoreFile))
	}
	return nil
}

// putAwayOutputOnly は結果のない出力を、それだけの新しい実行として残す。
func (r Run) putAwayOutputOnly(pending PendingOutputs, commitHash string, result *RunResult) (*domain.Execution, error) {
	for sequence := 1; ; sequence++ {
		id := domain.NewOutputOnlyID(pending.Last, sequence)
		existing, err := r.Executions.FindByID(id)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			execution := domain.Execution{ID: id, StartTime: pending.Last, OutputOnly: true}
			return &execution, r.putAway(&execution, commitHash, result)
		}
	}
}

// keepInterrupted は、結果を書かずに終わった実行の出力を残し、何が残ったかを
// エラーとして伝える。
func (r Run) keepInterrupted(commitHash string, runErr error, result *RunResult) error {
	pending, err := r.Files.PendingOutputs()
	if err != nil {
		return errors.Join(runErr, err)
	}
	if pending == nil {
		if runErr != nil {
			return runErr
		}
		return &PreconditionFailedError{Message: "pahcer が終わりましたが、pahcer/json に新しい結果がなく、tools/out と tools/err にも出力がありません。pahcer の表示を確認してください。pahcer_config.toml で out_dir や出力の場所を変えていると、結果を見つけられません"}
	}
	execution, err := r.putAwayOutputOnly(*pending, commitHash, result)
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
	if err == nil && owner == nil {
		pending, owner, err = r.settledLeftovers(*pending)
	}
	if err != nil || pending == nil {
		return err
	}
	title := ""
	if owner != nil {
		title = owner.LongTitle()
		err = r.putAway(owner, "", result)
	}
	// 持ち主が同じ名前の出力を既に持っていれば、混ぜずに別に残す。
	var conflict *ArchiveConflictError
	if owner == nil || errors.As(err, &conflict) {
		if owner, err = r.putAwayOutputOnly(*pending, "", result); err == nil {
			title = owner.LongTitle() + " 出力のみ"
		}
	}
	if err != nil {
		return err
	}
	result.Messages = append(result.Messages, fmt.Sprintf("tools/ に残っていた %d ケースの出力を「%s」に保存しました", pending.CaseCount, title))
	return nil
}

// leftoverQuiet だけ新しい出力がなければ、書いていた pahcer は終わったとみなす。
const leftoverQuiet = 3 * time.Second

// settledLeftovers は、持ち主のない出力がまだ書かれている途中でないことを確かめる。
// ターミナルで実行中の pahcer の出力を移すと、1 つの実行が 2 つに割れてしまう。
func (r Run) settledLeftovers(pending PendingOutputs) (*PendingOutputs, *domain.Execution, error) {
	wait := time.Until(pending.Last.Add(leftoverQuiet))
	if wait <= 0 {
		return &pending, nil, nil
	}
	time.Sleep(min(wait, leftoverQuiet))
	now, err := r.Files.PendingOutputs()
	if err != nil || now == nil {
		return nil, nil, err
	}
	owner, err := r.leftoverOwner(*now)
	if err == nil && owner == nil && !now.Last.Equal(pending.Last) {
		err = &PreconditionFailedError{Message: "tools/ に今も出力が書き込まれています。ターミナルなど、ほかで実行している pahcer が終わるのを待つか、止めてから、もう一度実行してください"}
	}
	return now, owner, err
}

// leftoverOwner は残っていた出力を書いた実行を返す。すべての出力が最新の結果の
// 開始から書き込みまでの間に書かれたときだけ、その実行のものとみなす。そうで
// なければ nil。結果の時刻は秒までしか当てにできないので、秒の単位で比べる。
func (r Run) leftoverOwner(pending PendingOutputs) (*domain.Execution, error) {
	executions, err := r.Executions.FindAll()
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(executions, func(e domain.Execution) bool { return !e.OutputOnly || e.Problem != "" })
	if index < 0 {
		return nil, nil
	}
	latest := executions[index]
	written, err := r.Executions.ResultWrittenAt(latest.ID)
	if err != nil {
		return nil, err
	}
	if pending.First.Before(latest.StartTime.Truncate(time.Second)) || pending.Last.Truncate(time.Second).After(written) {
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
	// 読めないケースがあっても残りは進める。理由は同じことが多いので最初の 1 つを伝える。
	var first error
	for _, t := range testCases {
		first = cmp.Or(first, r.analyzeCase(t))
	}
	return first
}

func (r Run) analyzeCase(t domain.TestCase) error {
	input, err := r.Files.ReadExcerpt(CaseFileInput, t.ExecutionID, t.Seed)
	if err != nil {
		return err
	}
	t.FirstInputLine = domain.FirstLine(input.Head)
	stderr, err := r.Files.Open(CaseFileError, t.ExecutionID, t.Seed)
	if err != nil {
		return err
	}
	defer stderr.Close()
	if t.StderrVars, err = domain.ParseStderrVariables(stderr); err != nil {
		return err
	}
	return r.TestCases.Upsert(t)
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
