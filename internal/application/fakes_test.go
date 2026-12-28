package application

import (
	"errors"
	"io"
	"strings"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type fakeExecutions struct {
	items    []domain.Execution
	upserted []domain.Execution
}

func (f *fakeExecutions) FindByID(id string) (*domain.Execution, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			found := f.items[i]
			return &found, nil
		}
	}
	return nil, nil
}
func (f *fakeExecutions) FindAll() ([]domain.Execution, error) { return f.items, nil }
func (f *fakeExecutions) Upsert(e domain.Execution) error {
	f.upserted = append(f.upserted, e)
	return nil
}

func (f *fakeExecutions) ResultWrittenAt(string) (time.Time, error) { return time.Time{}, nil }

type fakeTestCases struct {
	items    []domain.TestCase
	upserted []domain.TestCase
}

func (f *fakeTestCases) FindByID(id string, seed int) (*domain.TestCase, error) {
	for i := range f.items {
		if f.items[i].ExecutionID == id && f.items[i].Seed == seed {
			found := f.items[i]
			return &found, nil
		}
	}
	return nil, nil
}
func (f *fakeTestCases) FindByExecutionID(id string) ([]domain.TestCase, error) {
	found := []domain.TestCase{}
	for _, t := range f.items {
		if t.ExecutionID == id {
			found = append(found, t)
		}
	}
	return found, nil
}
func (f *fakeTestCases) Upsert(t domain.TestCase) error {
	f.upserted = append(f.upserted, t)
	return nil
}

// summaries derives the summary query from the same test cases.
type summaries struct{ testCases *fakeTestCases }

func (s summaries) FindByExecutionID(id string) ([]TreeTestCaseSummary, error) {
	found, _ := s.testCases.FindByExecutionID(id)
	result := []TreeTestCaseSummary{}
	for _, t := range found {
		result = append(result, TreeTestCaseSummary{ExecutionID: t.ExecutionID, Seed: t.Seed, Score: t.Score, ExecutionTime: t.ExecutionTime, ErrorMessage: t.ErrorMessage})
	}
	return result, nil
}

type fakeConfig struct {
	config    *domain.PahcerConfig
	saved     []domain.PahcerConfig
	deleted   int
	deleteErr error
}

func (f *fakeConfig) FindNormal() (*domain.PahcerConfig, error) { return f.config, nil }
func (f *fakeConfig) SaveTemporary(c domain.PahcerConfig) (string, error) {
	f.saved = append(f.saved, c)
	return "temp.toml", nil
}
func (f *fakeConfig) DeleteTemporary() error {
	f.deleted++
	return f.deleteErr
}

func maxConfig() *fakeConfig {
	return &fakeConfig{config: &domain.PahcerConfig{ProblemName: "p", StartSeed: 0, EndSeed: 10, Objective: domain.ObjectiveMax}}
}

type fakeFiles struct {
	log    *[]string
	inputs map[int]string
	stderr map[int]string
}

func (f fakeFiles) PendingOutputs() (*PendingOutputs, error) { return nil, nil }
func (f fakeFiles) ArchiveOutputs(id string) error {
	*f.log = append(*f.log, "archive:"+id)
	return nil
}
func (f fakeFiles) KeepLargeArchivesOutOfGit(string) (LargeArchives, error) {
	return LargeArchives{}, nil
}
func (f fakeFiles) Open(_ CaseFileKind, _ string, seed int) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(f.stderr[seed])), nil
}
func (f fakeFiles) ReadInput(seed int) (string, error) { return f.inputs[seed], nil }
func (f fakeFiles) ReadArchived(_ CaseFileKind, _ string, seed int) (string, error) {
	return f.stderr[seed], nil
}
func (f fakeFiles) ReadExcerpt(kind CaseFileKind, _ string, seed int) (domain.Excerpt, error) {
	if kind == CaseFileInput {
		return domain.Excerpt{Head: f.inputs[seed]}, nil
	}
	return domain.Excerpt{Head: f.stderr[seed]}, nil
}
func (f fakeFiles) Path(CaseFileKind, string, int) string { return "" }

type fakeLock struct{}

func (fakeLock) Acquire() (func(), error) { return func() {}, nil }

type fakePahcer struct {
	log       *[]string
	installed bool
	runErr    error
	onRun     func()
	settings  []string
	inits     []InitRequest
	initErr   error
}

func (f *fakePahcer) IsInstalled() (bool, error) { return f.installed, nil }
func (f *fakePahcer) Run(settingFile string, _ bool) error {
	*f.log = append(*f.log, "run")
	f.settings = append(f.settings, settingFile)
	if f.onRun != nil {
		f.onRun()
	}
	return f.runErr
}
func (f *fakePahcer) Init(r InitRequest) error {
	f.inits = append(f.inits, r)
	return f.initErr
}

type fakeGit struct {
	log        *[]string
	repository bool
	commitErr  error
	files      []string
	messages   []string
}

func (f *fakeGit) IsRepository() (bool, error) { return f.repository, nil }
func (f *fakeGit) CommitAll(message string) (string, error) {
	*f.log = append(*f.log, "commit")
	f.messages = append(f.messages, message)
	return "abcdef123456", f.commitErr
}
func (f *fakeGit) FilesAt(string) ([]string, error) { return f.files, nil }
func (f *fakeGit) FileContentAt(hash, file string) (string, error) {
	return hash + ":" + file, nil
}
func (f *fakeGit) ChangedTextFiles(string, string) ([]string, error) { return f.files, nil }
func (f *fakeGit) Patch(older, newer, file string) (string, error) {
	return older + ".." + newer + ":" + file, nil
}

type fakeSetting struct{ value *bool }

func (f *fakeSetting) Get() (*bool, error) { return f.value, nil }
func (f *fakeSetting) Set(v bool) error {
	f.value = &v
	return nil
}

var errBoom = errors.New("boom")
