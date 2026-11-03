package application

import (
	"errors"
	"fmt"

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
type Run struct {
	Pahcer     Pahcer
	Git        Git
	Setting    GitIntegrationSetting
	Files      CaseFiles
	Executions ExecutionRepository
	TestCases  TestCaseRepository
	Config     PahcerConfigRepository
}

func (r Run) Handle(request RunRequest) (RunResult, error) {
	result := RunResult{Messages: []string{}}
	if err := r.Files.RemoveOutputs(); err != nil {
		return result, err
	}

	sourceCommit, err := r.commitSource(request, &result)
	if err != nil {
		return result, err
	}
	if err := r.runPahcer(request); err != nil {
		return result, err
	}

	executions, err := r.Executions.FindAll()
	if err != nil {
		return result, err
	}
	if len(executions) == 0 {
		return result, &PreconditionFailedError{Message: "実行結果が取得できませんでした"}
	}
	latest := executions[0]

	if err := r.Files.ArchiveOutputs(latest.ID); err != nil {
		return result, err
	}
	if err := r.Files.RemoveOutputs(); err != nil {
		return result, err
	}
	if err := r.analyze(latest.ID); err != nil {
		return result, err
	}
	if sourceCommit != "" {
		latest.CommitHash = sourceCommit
		if err := r.Executions.Upsert(latest); err != nil {
			return result, err
		}
	}
	return result, r.commitResults(latest, &result)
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
	message := fmt.Sprintf("Results - %d cases, total score: %v, avg: %.2f", stats.CaseCount, stats.TotalScore, stats.AverageScore)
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
		input, err := r.Files.ReadInput(t.Seed)
		if err != nil {
			return err
		}
		stderr, err := r.Files.ReadArchived(CaseFileError, executionID, t.Seed)
		if err != nil {
			return err
		}
		t.FirstInputLine = domain.FirstLine(input)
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
