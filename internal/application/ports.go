// Package application holds the use cases. Everything external is reached
// through the ports below, implemented natively in Go and in TypeScript for
// the WASM build.
//
// Find* methods report a missing resource as nil or an empty result, never as
// an error. Any other failure is an error.
package application

import (
	"fmt"
	"io"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type ExecutionRepository interface {
	FindByID(id string) (*domain.Execution, error)
	// FindAll returns all executions, newest first. 結果を読めない実行も、
	// Problem に理由を入れて含める。
	FindAll() ([]domain.Execution, error)
	Upsert(execution domain.Execution) error
	// ResultWrittenAt は pahcer が結果を書いた時刻を返す。
	ResultWrittenAt(id string) (time.Time, error)
}

type TestCaseRepository interface {
	FindByID(executionID string, seed int) (*domain.TestCase, error)
	FindByExecutionID(executionID string) ([]domain.TestCase, error)
	Upsert(testCase domain.TestCase) error
}

// TestCaseSummaryQuery reads cases without their per-case metadata, which is
// enough for the tree's top level and much cheaper.
type TestCaseSummaryQuery interface {
	FindByExecutionID(executionID string) ([]TreeTestCaseSummary, error)
}

type PahcerConfigRepository interface {
	// FindNormal returns nil when pahcer_config.toml does not exist.
	FindNormal() (*domain.PahcerConfig, error)
	// SaveTemporary writes a copy of the normal settings file with the given
	// config applied, and returns a setting file to pass to pahcer.
	SaveTemporary(config domain.PahcerConfig) (settingFile string, err error)
	DeleteTemporary() error
}

type ComparisonConfigRepository interface {
	// Find returns the defaults when nothing is saved.
	Find() (ComparisonConfig, error)
	Upsert(config ComparisonConfig) error
}

// CaseFileKind is one of the files of a test case.
type CaseFileKind string

const (
	CaseFileInput  CaseFileKind = "input"
	CaseFileOutput CaseFileKind = "output"
	CaseFileError  CaseFileKind = "error"
)

// PendingOutputs は tools/ に残っている pahcer の出力の概要。
type PendingOutputs struct {
	CaseCount int
	// First と Last は最初と最後に書かれたファイルの時刻。
	First, Last time.Time
}

// LargeArchives は、大きいため Git に含めないことにした出力。
type LargeArchives struct {
	Bytes int64
	// IgnoreFile は含めないように書いた .gitignore。なければ空。
	IgnoreFile string
}

type CaseFiles interface {
	// PendingOutputs は、まだどの実行にも移していない pahcer の出力を返す。
	// なければ nil。
	PendingOutputs() (*PendingOutputs, error)
	// ArchiveOutputs は pahcer の最新の出力を実行の下へ移す。コピーしないので、
	// 手間はファイルの大きさによらない。同じ名前の出力を既に持つ実行には
	// ArchiveConflictError を返し、何も変えない。途中で失敗したら、もう一度呼べば残りを移す。
	ArchiveOutputs(executionID string) error
	// KeepLargeArchivesOutOfGit は、実行の下へ移した出力が大きければ、Git に
	// 含めないようにする。
	KeepLargeArchivesOutOfGit(executionID string) (LargeArchives, error)
	// ReadInput returns "" when the file does not exist.
	ReadInput(seed int) (string, error)
	// ReadArchived returns "" when the file does not exist. kind is output or error.
	ReadArchived(kind CaseFileKind, executionID string, seed int) (string, error)
	// Open は、大きさによらず少しずつ読めるように開く。ファイルがなければ空。
	Open(kind CaseFileKind, executionID string, seed int) (io.ReadCloser, error)
	// ReadExcerpt はファイルの大きさによらず一定量だけ読む。ファイルがなければ
	// 空の抜粋を返す。executionID は入力では使わない。
	ReadExcerpt(kind CaseFileKind, executionID string, seed int) (domain.Excerpt, error)
	// Path returns where the file is; executionID is ignored for inputs.
	Path(kind CaseFileKind, executionID string, seed int) string
}

// RunLock は、1 つのワークスペースで同時に 1 つしか実行しないようにする。別の
// ウィンドウや別のアプリの実行とも重ならない。
type RunLock interface {
	// Acquire は、ほかで実行中なら PreconditionFailedError を返す。
	Acquire() (release func(), err error)
}

type Pahcer interface {
	IsInstalled() (bool, error)
	// Run runs `pahcer run`. settingFile is "" for the normal settings.
	Run(settingFile string, freezeBestScores bool) error
	Init(request InitRequest) error
}

// DiffFile is one file's unified diff.
type DiffFile struct {
	File  string `json:"file"`
	Patch string `json:"patch"`
}

type Git interface {
	IsRepository() (bool, error)
	// CommitAll stages everything, commits, and returns the commit hash.
	CommitAll(message string) (string, error)
	// FilesAt lists every file of a commit.
	FilesAt(commitHash string) ([]string, error)
	FileContentAt(commitHash, file string) (string, error)
	// ChangedTextFiles lists the non-binary files changed between two commits.
	ChangedTextFiles(olderHash, newerHash string) ([]string, error)
	Patch(olderHash, newerHash, file string) (string, error)
}

type GitIgnore interface {
	AddEntry(entry string) error
}

type TesterDownloader interface {
	// Download extracts the tester and reports whether it looks interactive.
	Download(url string) (seemsInteractive bool, err error)
}

type GitIntegrationSetting interface {
	// Get returns nil until the user has decided.
	Get() (*bool, error)
	Set(enabled bool) error
}

// ArchiveConflictError は、移そうとした出力と同じ名前の出力が既にあることを表す。
type ArchiveConflictError struct{ Source, Destination string }

func (e *ArchiveConflictError) Error() string {
	return fmt.Sprintf("%s には既に別の出力が保存されているため、%s を移せません。どちらも変更していません。残したい方を別の場所へ移してから、もう一度実行してください", e.Destination, e.Source)
}

// ResourceNotFoundError means a resource the use case requires does not exist.
type ResourceNotFoundError struct{ Resource string }

func (e *ResourceNotFoundError) Error() string {
	return fmt.Sprintf("%s が見つかりませんでした", e.Resource)
}

// PreconditionFailedError means the workflow cannot continue from this state.
type PreconditionFailedError struct{ Message string }

func (e *PreconditionFailedError) Error() string { return e.Message }

func requireConfig(repository PahcerConfigRepository) (domain.PahcerConfig, error) {
	config, err := repository.FindNormal()
	if err != nil {
		return domain.PahcerConfig{}, err
	}
	if config == nil {
		return domain.PahcerConfig{}, &ResourceNotFoundError{Resource: "pahcer 設定"}
	}
	return *config, nil
}
