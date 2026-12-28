package application

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// PahcerStatus says whether pahcer can be used in the workspace.
type PahcerStatus string

const (
	StatusNotInstalled   PahcerStatus = "notInstalled"
	StatusNotInitialized PahcerStatus = "notInitialized"
	StatusReady          PahcerStatus = "ready"
)

// CheckStatus resolves the pahcer status. A config that exists but cannot be
// read is an error, not "not initialized".
func CheckStatus(pahcer Pahcer, config PahcerConfigRepository) (PahcerStatus, error) {
	installed, err := pahcer.IsInstalled()
	if err != nil {
		return "", err
	}
	if !installed {
		return StatusNotInstalled, nil
	}
	found, err := config.FindNormal()
	if err != nil {
		return "", err
	}
	if found == nil {
		return StatusNotInitialized, nil
	}
	return StatusReady, nil
}

// InitRequest holds the arguments of `pahcer init`.
type InitRequest struct {
	ProblemName   string           `json:"problemName"`
	Objective     domain.Objective `json:"objective"`
	Language      string           `json:"language"`
	IsInteractive bool             `json:"isInteractive"`
}

// InitializeRequest describes a workspace initialization.
type InitializeRequest struct {
	InitRequest
	// TesterURL is the local tester's ZIP; "" skips the download.
	TesterURL string
	// ConfirmUseDetected asks whether to follow the downloaded tester's type
	// when it differs from what the user selected.
	ConfirmUseDetected func(userSelected, detected bool) (bool, error)
}

// Initialize sets a workspace up for pahcer.
type Initialize struct {
	Tester        TesterDownloader
	GitIgnore     GitIgnore
	Pahcer        Pahcer
	Config        PahcerConfigRepository
	WorkspaceName string
}

func (i Initialize) Handle(request InitializeRequest) error {
	init := request.InitRequest
	if request.TesterURL != "" {
		detected, err := i.Tester.Download(request.TesterURL)
		if err != nil {
			return fmt.Errorf("テスターのダウンロードに失敗しました: %w", err)
		}
		if detected != init.IsInteractive {
			useDetected, err := request.ConfirmUseDetected(init.IsInteractive, detected)
			if err != nil {
				return err
			}
			if useDetected {
				init.IsInteractive = detected
			}
		}
	}
	if err := i.GitIgnore.AddEntry("tools/target"); err != nil {
		return err
	}
	if err := i.Pahcer.Init(init); err != nil {
		return fmt.Errorf("初期化処理に失敗しました: %w", err)
	}
	return nil
}

// DefaultProjectName is the configured problem name, else the workspace's name.
func (i Initialize) DefaultProjectName() (string, error) {
	config, err := i.Config.FindNormal()
	if err != nil {
		return "", err
	}
	if config != nil {
		return config.ProblemName, nil
	}
	return i.WorkspaceName, nil
}

// UpdateComment sets an execution's comment; false means it does not exist.
func UpdateComment(executions ExecutionRepository, id, comment string) (bool, error) {
	execution, err := executions.FindByID(id)
	if err != nil || execution == nil {
		return false, err
	}
	execution.Comment = comment
	return true, executions.Upsert(*execution)
}

// SourceStatus is the outcome of looking up an execution's source.
type SourceStatus string

const (
	SourceReady             SourceStatus = "ready"
	SourceNotFound          SourceStatus = "notFound"
	SourceMissingCommitHash SourceStatus = "missingCommitHash"
	SourceNoFiles           SourceStatus = "noFiles"
)

// SourcePreparation lists the source files when Status is ready.
type SourcePreparation struct {
	Status SourceStatus `json:"status"`
	Files  []string     `json:"files,omitempty"`
}

// Source reads the source code as it was at an execution.
type Source struct {
	Executions ExecutionRepository
	Git        Git
}

func (s Source) Prepare(executionID string) (SourcePreparation, error) {
	execution, err := s.Executions.FindByID(executionID)
	if err != nil {
		return SourcePreparation{}, err
	}
	if execution == nil {
		return SourcePreparation{Status: SourceNotFound}, nil
	}
	if execution.CommitHash == "" {
		return SourcePreparation{Status: SourceMissingCommitHash}, nil
	}
	all, err := s.Git.FilesAt(execution.CommitHash)
	if err != nil {
		return SourcePreparation{}, err
	}
	files := domain.SourceFiles(all)
	if len(files) == 0 {
		return SourcePreparation{Status: SourceNoFiles}, nil
	}
	return SourcePreparation{Status: SourceReady, Files: files}, nil
}

// LoadContent returns nil when the execution has no recorded source.
func (s Source) LoadContent(executionID, file string) (*string, error) {
	execution, err := s.Executions.FindByID(executionID)
	if err != nil || execution == nil || execution.CommitHash == "" {
		return nil, err
	}
	content, err := s.Git.FileContentAt(execution.CommitHash, file)
	if err != nil {
		return nil, err
	}
	return &content, nil
}

// DiffStatus is the outcome of resolving two executions to compare.
type DiffStatus string

const (
	DiffShown             DiffStatus = "shown"
	DiffInvalidSelection  DiffStatus = "invalidSelection"
	DiffMissingCommitHash DiffStatus = "missingCommitHash"
)

// DiffSide is one side of a diff.
type DiffSide struct {
	CommitHash string `json:"commitHash"`
	Title      string `json:"title"`
}

// ResolvedDiff has its sides set when Status is shown.
type ResolvedDiff struct {
	Status DiffStatus `json:"status"`
	Older  *DiffSide  `json:"older,omitempty"`
	Newer  *DiffSide  `json:"newer,omitempty"`
}

// DiffResult adds the patches to a resolved diff.
type DiffResult struct {
	ResolvedDiff
	Files []DiffFile `json:"files,omitempty"`
}

// Diff compares the source of two executions.
type Diff struct {
	Executions ExecutionRepository
	Git        Git
}

// Resolve orders two executions by time. Editors with their own diff UI use
// this directly; others call Load.
// ソースの記録がない実行は比べようがないので数えない。比較のために 3 つ以上選んで
// いても、記録があるのが 2 つなら、その 2 つの差分を出せる。
func (d Diff) Resolve(executionIDs []string) (ResolvedDiff, error) {
	found := 0
	executions := []domain.Execution{}
	for _, id := range executionIDs {
		execution, err := d.Executions.FindByID(id)
		if err != nil {
			return ResolvedDiff{}, err
		}
		if execution == nil {
			continue
		}
		found++
		if execution.CommitHash != "" {
			executions = append(executions, *execution)
		}
	}
	if len(executions) != 2 {
		if found == 2 {
			return ResolvedDiff{Status: DiffMissingCommitHash}, nil
		}
		return ResolvedDiff{Status: DiffInvalidSelection}, nil
	}
	slices.SortStableFunc(executions, func(a, b domain.Execution) int { return cmp.Compare(a.StartTime.UnixMilli(), b.StartTime.UnixMilli()) })
	older, newer := executions[0], executions[1]
	return ResolvedDiff{
		Status: DiffShown,
		Older:  &DiffSide{CommitHash: older.CommitHash, Title: older.TitleWithHash()},
		Newer:  &DiffSide{CommitHash: newer.CommitHash, Title: newer.TitleWithHash()},
	}, nil
}

// MaxDiffFiles limits how many files a diff view renders at once.
const MaxDiffFiles = 3

// ChangedSourceFiles lists the source files that differ in a shown diff.
func (d Diff) ChangedSourceFiles(resolved ResolvedDiff) ([]string, error) {
	changed, err := d.Git.ChangedTextFiles(resolved.Older.CommitHash, resolved.Newer.CommitHash)
	if err != nil {
		return nil, err
	}
	return domain.SourceFiles(changed), nil
}

// Load returns the patches between two executions.
func (d Diff) Load(executionIDs []string) (DiffResult, error) {
	resolved, err := d.Resolve(executionIDs)
	if err != nil || resolved.Status != DiffShown {
		return DiffResult{ResolvedDiff: resolved}, err
	}
	changed, err := d.ChangedSourceFiles(resolved)
	if err != nil {
		return DiffResult{}, err
	}
	files := []DiffFile{}
	for _, file := range changed[:min(len(changed), MaxDiffFiles)] {
		patch, err := d.Git.Patch(resolved.Older.CommitHash, resolved.Newer.CommitHash, file)
		if err != nil {
			return DiffResult{}, err
		}
		files = append(files, DiffFile{File: file, Patch: patch})
	}
	return DiffResult{ResolvedDiff: resolved, Files: files}, nil
}

// VisualizerCase is what a visualizer shows for one case.
type VisualizerCase struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	// ExecutionTitle is "" when the execution no longer exists.
	ExecutionTitle string `json:"executionTitle"`
}

// LoadVisualizerCase reads a case's input and archived output.
func LoadVisualizerCase(files CaseFiles, executions ExecutionRepository, seed int, executionID string) (VisualizerCase, error) {
	input, err := files.ReadInput(seed)
	if err != nil {
		return VisualizerCase{}, err
	}
	output, err := files.ReadArchived(CaseFileOutput, executionID, seed)
	if err != nil {
		return VisualizerCase{}, err
	}
	execution, err := executions.FindByID(executionID)
	if err != nil {
		return VisualizerCase{}, err
	}
	title := ""
	if execution != nil {
		title = execution.LongTitle()
	}
	return VisualizerCase{Input: input, Output: output, ExecutionTitle: title}, nil
}
