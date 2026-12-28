package application

import (
	"errors"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

func at(day int) time.Time { return time.Date(2026, 1, day, 1, 1, 1, 0, time.UTC) }

func TestTreeLoad(t *testing.T) {
	testCases := &fakeTestCases{items: []domain.TestCase{
		{ExecutionID: "b", Seed: 0, Score: 20, ExecutionTime: 1.1},
		{ExecutionID: "b", Seed: 1, Score: 5, ExecutionTime: 2},
		{ExecutionID: "a", Seed: 0, Score: 10, ExecutionTime: 1.2, FoundOutput: true},
		{ExecutionID: "a", Seed: 1, Score: 0, ExecutionTime: 2.5},
	}}
	tree := Tree{
		Executions: &fakeExecutions{items: []domain.Execution{{ID: "b", StartTime: at(2)}, {ID: "a", StartTime: at(1), CommitHash: "abcdef123"}}},
		TestCases:  testCases,
		Summaries:  summaries{testCases},
		Config:     maxConfig(),
	}

	data, err := tree.Load()
	if err != nil {
		t.Fatal(err)
	}
	if data.Executions[1].TitleWithHash != "01/01 01:01@abcdef1" {
		t.Errorf("title = %s", data.Executions[1].TitleWithHash)
	}
	if data.BestScores[0] != 20 || data.BestScores[1] != 5 {
		t.Errorf("best = %v", data.BestScores)
	}
	a := data.ExecutionStatsList[1]
	if !slices.Equal(a.WASeeds, []int{1}) || a.AverageRelativeScore != 25 {
		t.Errorf("a = %+v", a)
	}

	cases, err := tree.LoadCases("a", domain.CaseRelativeScoreDesc)
	if err != nil {
		t.Fatal(err)
	}
	if cases.Cases[0].TestCase.Seed != 0 || cases.Cases[0].RelativeScore != 50 || !cases.Cases[0].TestCase.FoundOutput {
		t.Errorf("cases = %+v", cases.Cases)
	}
	if missing, err := tree.LoadCases("nope", domain.CaseSeedAsc); missing != nil || err != nil {
		t.Errorf("missing = %+v, %v", missing, err)
	}

	seeds, err := tree.LoadSeeds()
	if err != nil {
		t.Fatal(err)
	}
	want := []TreeSeedStats{
		{Seed: 0, Count: 2, AverageScore: 15, AverageRelativeScore: 75, BestScore: 20},
		{Seed: 1, Count: 2, AverageScore: 2.5, AverageRelativeScore: 50, BestScore: 5},
	}
	if !reflect.DeepEqual(seeds, want) {
		t.Errorf("seeds = %+v", seeds)
	}

	runs, err := tree.LoadSeedExecutions(0, domain.SeedRunAbsoluteScoreAsc)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Execution.ID != "a" || runs[0].IsLatest || !runs[1].IsLatest {
		t.Errorf("runs = %+v", runs)
	}
	runs, _ = tree.LoadSeedExecutions(0, domain.SeedRunExecutionAsc)
	if runs[1].IsLatest {
		t.Error("execution order must not mark the latest")
	}
}

func TestTreeRequiresConfig(t *testing.T) {
	testCases := &fakeTestCases{}
	_, err := Tree{Executions: &fakeExecutions{}, TestCases: testCases, Summaries: summaries{testCases}, Config: &fakeConfig{}}.Load()
	var notFound *ResourceNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckStatus(t *testing.T) {
	log := []string{}
	tests := []struct {
		installed bool
		config    *fakeConfig
		want      PahcerStatus
	}{
		{false, maxConfig(), StatusNotInstalled},
		{true, &fakeConfig{}, StatusNotInitialized},
		{true, maxConfig(), StatusReady},
	}
	for _, test := range tests {
		got, err := CheckStatus(&fakePahcer{log: &log, installed: test.installed}, test.config)
		if err != nil || got != test.want {
			t.Errorf("got %v, %v; want %v", got, err, test.want)
		}
	}
}

func TestUpdateComment(t *testing.T) {
	executions := &fakeExecutions{items: []domain.Execution{{ID: "a"}}}
	if ok, err := UpdateComment(executions, "a", "hi"); !ok || err != nil || executions.upserted[0].Comment != "hi" {
		t.Errorf("ok=%v err=%v upserted=%+v", ok, err, executions.upserted)
	}
	if ok, err := UpdateComment(executions, "nope", "hi"); ok || err != nil {
		t.Errorf("missing: ok=%v err=%v", ok, err)
	}
}

type runFixture struct {
	log        []string
	run        Run
	pahcer     *fakePahcer
	git        *fakeGit
	setting    *fakeSetting
	config     *fakeConfig
	executions *fakeExecutions
	testCases  *fakeTestCases
}

func newRunFixture() *runFixture {
	f := &runFixture{}
	f.pahcer = &fakePahcer{log: &f.log}
	f.git = &fakeGit{log: &f.log, repository: true}
	f.setting = &fakeSetting{}
	f.config = maxConfig()
	f.executions = &fakeExecutions{items: []domain.Execution{{ID: "old"}}}
	f.pahcer.onRun = func() { f.executions.items = []domain.Execution{{ID: "new"}, {ID: "old"}} }
	f.testCases = &fakeTestCases{items: []domain.TestCase{{ExecutionID: "new", Seed: 0, Score: 12163593}, {ExecutionID: "old", Seed: 0, Score: 99}}}
	f.run = Run{
		Pahcer:     f.pahcer,
		Git:        f.git,
		Setting:    f.setting,
		Files:      fakeFiles{log: &f.log, inputs: map[int]string{0: "1 2\nrest"}, stderr: map[int]string{0: "$x = 5"}},
		Executions: f.executions,
		TestCases:  f.testCases,
		Config:     f.config,
		Running:    new(atomic.Bool),
	}
	return f
}

func confirm(answer bool, asked *int) func() (bool, error) {
	return func() (bool, error) {
		*asked++
		return answer, nil
	}
}

func TestRunOrchestratesWithGit(t *testing.T) {
	f := newRunFixture()
	asked := 0
	start, end := 2, 5
	result, err := f.run.Handle(RunRequest{StartSeed: &start, EndSeed: &end, ConfirmGitIntegration: confirm(true, &asked)})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"commit", "run", "archive:new", "commit"}
	if !slices.Equal(f.log, want) {
		t.Errorf("log = %v", f.log)
	}
	if asked != 1 || f.setting.value == nil || !*f.setting.value {
		t.Errorf("asked=%d setting=%v", asked, f.setting.value)
	}
	if f.config.saved[0].StartSeed != 2 || f.config.saved[0].EndSeed != 5 || f.pahcer.settings[0] != "temp.toml" || f.config.deleted != 1 {
		t.Errorf("config = %+v settings=%v", f.config, f.pahcer.settings)
	}
	if f.executions.upserted[0].CommitHash != "abcdef123456" {
		t.Errorf("upserted = %+v", f.executions.upserted)
	}
	analyzed := f.testCases.upserted[0]
	if analyzed.FirstInputLine != "1 2" || analyzed.StderrVars["x"] != 5 || len(f.testCases.upserted) != 1 {
		t.Errorf("analyzed = %+v", f.testCases.upserted)
	}
	// Stats use this execution's cases alone.
	if f.git.messages[1] != "Results - 1 cases, total score: 12163593, avg: 12163593.00" {
		t.Errorf("message = %q", f.git.messages[1])
	}
	if !slices.Equal(result.Messages, []string{"コミット作成: abcdef1", "結果コミット作成: abcdef1"}) {
		t.Errorf("messages = %v", result.Messages)
	}
}

func TestRunWithoutGitOrSeedRange(t *testing.T) {
	f := newRunFixture()
	disabled := false
	f.setting.value = &disabled
	if _, err := f.run.Handle(RunRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(f.git.messages) != 0 || f.pahcer.settings[0] != "" || len(f.config.saved) != 0 || f.config.deleted != 0 {
		t.Errorf("git=%v settings=%v config=%+v", f.git.messages, f.pahcer.settings, f.config)
	}
}

func TestGitIntegrationUndecided(t *testing.T) {
	f := newRunFixture()
	if undecided, err := f.run.GitIntegrationUndecided(); !undecided || err != nil {
		t.Errorf("repository: %v, %v", undecided, err)
	}
	f.git.repository = false
	if undecided, _ := f.run.GitIntegrationUndecided(); undecided {
		t.Error("outside a repository there is nothing to decide")
	}
	f.git.repository = true
	enabled := true
	f.setting.value = &enabled
	if undecided, _ := f.run.GitIntegrationUndecided(); undecided {
		t.Error("decided")
	}
}

func TestRunDoesNotAskOutsideARepository(t *testing.T) {
	f := newRunFixture()
	f.git.repository = false
	asked := 0
	if _, err := f.run.Handle(RunRequest{ConfirmGitIntegration: confirm(true, &asked)}); err != nil {
		t.Fatal(err)
	}
	if asked != 0 || f.setting.value != nil || len(f.git.messages) != 0 {
		t.Errorf("asked=%d setting=%v git=%v", asked, f.setting.value, f.git.messages)
	}
}

func TestRunCleansTemporaryConfigOnFailure(t *testing.T) {
	f := newRunFixture()
	disabled := false
	f.setting.value = &disabled
	f.pahcer.runErr = errBoom
	f.config.deleteErr = errors.New("delete failed")
	start := 2
	_, err := f.run.Handle(RunRequest{StartSeed: &start})
	if !errors.Is(err, errBoom) || !errors.Is(err, f.config.deleteErr) || f.config.deleted != 1 {
		t.Errorf("err = %v deleted=%d", err, f.config.deleted)
	}
}

func TestRunRejectsInvalidSeedRangeBeforeRunning(t *testing.T) {
	f := newRunFixture()
	disabled := false
	f.setting.value = &disabled
	start := 99
	if _, err := f.run.Handle(RunRequest{StartSeed: &start}); err == nil || len(f.pahcer.settings) != 0 {
		t.Errorf("err = %v settings=%v", err, f.pahcer.settings)
	}
}

func TestRunFailsWithoutExecution(t *testing.T) {
	f := newRunFixture()
	disabled := false
	f.setting.value = &disabled
	f.pahcer.onRun = nil
	var precondition *PreconditionFailedError
	if _, err := f.run.Handle(RunRequest{}); !errors.As(err, &precondition) {
		t.Errorf("err = %v", err)
	}
}

func TestRunReportsFailedCommitsAndContinues(t *testing.T) {
	f := newRunFixture()
	enabled := true
	f.setting.value = &enabled
	f.git.commitErr = errBoom
	result, err := f.run.Handle(RunRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.Messages, []string{"コミット作成に失敗しました: boom", "結果コミット作成に失敗しました: boom"}) {
		t.Errorf("messages = %v", result.Messages)
	}
	if len(f.executions.upserted) != 0 {
		t.Errorf("upserted = %+v", f.executions.upserted)
	}
}

type fakeTester struct {
	interactive bool
	err         error
}

func (f fakeTester) Download(string) (bool, error) { return f.interactive, f.err }

type fakeIgnore struct {
	entries []string
	err     error
}

func (f *fakeIgnore) AddEntry(entry string) error {
	f.entries = append(f.entries, entry)
	return f.err
}

func TestInitialize(t *testing.T) {
	log := []string{}
	pahcer := &fakePahcer{log: &log}
	ignore := &fakeIgnore{}
	initialize := Initialize{Tester: fakeTester{interactive: true}, GitIgnore: ignore, Pahcer: pahcer, Config: &fakeConfig{}, WorkspaceName: "ws"}

	request := InitializeRequest{TesterURL: "url"}
	request.ConfirmUseDetected = func(userSelected, detected bool) (bool, error) {
		if userSelected || !detected {
			t.Errorf("confirm(%v, %v)", userSelected, detected)
		}
		return true, nil
	}
	if err := initialize.Handle(request); err != nil {
		t.Fatal(err)
	}
	if !pahcer.inits[0].IsInteractive || ignore.entries[0] != "tools/target" {
		t.Errorf("inits=%+v ignore=%v", pahcer.inits, ignore.entries)
	}

	request.ConfirmUseDetected = func(bool, bool) (bool, error) { return false, nil }
	if err := initialize.Handle(request); err != nil {
		t.Fatal(err)
	}
	if pahcer.inits[1].IsInteractive {
		t.Error("the user's choice should stand")
	}

	if name, err := initialize.DefaultProjectName(); name != "ws" || err != nil {
		t.Errorf("name = %s, %v", name, err)
	}
	initialize.Config = maxConfig()
	if name, err := initialize.DefaultProjectName(); name != "p" || err != nil {
		t.Errorf("name = %s, %v", name, err)
	}
}

func TestInitializeSurfacesFailures(t *testing.T) {
	log := []string{}
	if err := (Initialize{Tester: fakeTester{err: errBoom}, GitIgnore: &fakeIgnore{}, Pahcer: &fakePahcer{log: &log}}).Handle(InitializeRequest{TesterURL: "u"}); !errors.Is(err, errBoom) {
		t.Errorf("tester: %v", err)
	}
	if err := (Initialize{GitIgnore: &fakeIgnore{err: errBoom}, Pahcer: &fakePahcer{log: &log}}).Handle(InitializeRequest{}); !errors.Is(err, errBoom) {
		t.Errorf("gitignore: %v", err)
	}
	if err := (Initialize{GitIgnore: &fakeIgnore{}, Pahcer: &fakePahcer{log: &log, initErr: errBoom}}).Handle(InitializeRequest{}); !errors.Is(err, errBoom) {
		t.Errorf("init: %v", err)
	}
}

func TestSource(t *testing.T) {
	log := []string{}
	executions := &fakeExecutions{items: []domain.Execution{{ID: "a", CommitHash: "h"}, {ID: "b"}}}
	source := Source{Executions: executions, Git: &fakeGit{log: &log, files: []string{"main.rs"}}}
	tests := map[string]SourceStatus{"a": SourceReady, "b": SourceMissingCommitHash, "c": SourceNotFound}
	for id, want := range tests {
		if got, err := source.Prepare(id); got.Status != want || err != nil {
			t.Errorf("%s: %+v, %v", id, got, err)
		}
	}
	if content, err := source.LoadContent("a", "main.rs"); err != nil || *content != "h:main.rs" {
		t.Errorf("content = %v, %v", content, err)
	}
	if content, err := source.LoadContent("b", "main.rs"); err != nil || content != nil {
		t.Errorf("no hash: %v, %v", content, err)
	}
	source.Git = &fakeGit{log: &log}
	if got, _ := source.Prepare("a"); got.Status != SourceNoFiles {
		t.Errorf("no files: %+v", got)
	}
}

func TestDiff(t *testing.T) {
	log := []string{}
	executions := &fakeExecutions{items: []domain.Execution{
		{ID: "new", StartTime: at(2), CommitHash: "bbb"},
		{ID: "old", StartTime: at(1), CommitHash: "aaa"},
		{ID: "nohash", StartTime: at(3)},
	}}
	diff := Diff{Executions: executions, Git: &fakeGit{log: &log, files: []string{"a.rs", "tools/x", "b.rs", "c.rs", "d.rs"}}}

	result, err := diff.Load([]string{"new", "old"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != DiffShown || result.Older.CommitHash != "aaa" || result.Files[0].Patch != "aaa..bbb:a.rs" || len(result.Files) != MaxDiffFiles {
		t.Errorf("result = %+v", result)
	}
	if got, _ := diff.Load([]string{"new"}); got.Status != DiffInvalidSelection {
		t.Errorf("one: %+v", got)
	}
	if got, _ := diff.Load([]string{"new", "nohash"}); got.Status != DiffMissingCommitHash {
		t.Errorf("no hash: %+v", got)
	}
	if got, _ := diff.Load([]string{"nohash", "new", "old"}); got.Status != DiffShown || got.Newer.CommitHash != "bbb" {
		t.Errorf("two of three have a hash: %+v", got)
	}
}
