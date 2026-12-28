package nativeadapter

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// scriptedPahcer は pahcer と同じ順でファイルを書く。ケースごとに出力を書き、
// 結果は最後にまとめて書く。
type scriptedPahcer struct {
	application.Pahcer
	t    *testing.T
	root string
	run  func() error
}

func (p *scriptedPahcer) Run(string, bool) error { return p.run() }

func (p *scriptedPahcer) writeOutputs(label string, seeds ...int) {
	for _, seed := range seeds {
		writeFile(p.t, filepath.Join(p.root, "tools/out", seedFile(seed)), label)
		writeFile(p.t, filepath.Join(p.root, "tools/err", seedFile(seed)), fmt.Sprintf("$x = %d\n", seed+1))
	}
}

func (p *scriptedPahcer) writeResult(start time.Time, seeds ...int) string {
	cases := []string{}
	for _, seed := range seeds {
		cases = append(cases, fmt.Sprintf(`{"seed":%d,"score":%d,"execution_time":0.1,"error_message":""}`, seed, 100+seed))
	}
	id := start.Format("20060102_150405")
	writeFile(p.t, resultPath(p.root, id), fmt.Sprintf(`{"start_time":%q,"comment":"","tag_name":null,"cases":[%s]}`, start.Format(time.RFC3339Nano), strings.Join(cases, ",")))
	return id
}

type disabledGit struct{}

func (disabledGit) Get() (*bool, error) { return new(bool), nil }
func (disabledGit) Set(bool) error      { return nil }

func newRun(t *testing.T) (application.Run, *scriptedPahcer) {
	t.Helper()
	root := t.TempDir()
	pahcer := &scriptedPahcer{t: t, root: root}
	writeFile(t, filepath.Join(root, "tools/in/0000.txt"), "3 4\nbody")
	return application.Run{
		Pahcer:     pahcer,
		Setting:    disabledGit{},
		Files:      CaseFiles{Root: root},
		Executions: ExecutionRepository{Root: root},
		TestCases:  TestCaseRepository{Root: root},
		Config:     PahcerConfigRepository{Root: root},
		Running:    new(atomic.Bool),
	}, pahcer
}

// archived は実行ごとの「種類 Seed=中身」を新しい実行から順に返す。
func archived(t *testing.T, root string) []string {
	t.Helper()
	executions, err := ExecutionRepository{Root: root}.FindAll()
	if err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, execution := range executions {
		cases, err := TestCaseRepository{Root: root}.FindByExecutionID(execution.ID)
		if err != nil {
			t.Fatal(err)
		}
		labels := []string{}
		for _, c := range cases {
			output, err := CaseFiles{Root: root}.ReadArchived(application.CaseFileOutput, execution.ID, c.Seed)
			if err != nil {
				t.Fatal(err)
			}
			labels = append(labels, fmt.Sprintf("%d=%s", c.Seed, output))
		}
		kind := "結果あり"
		if execution.OutputOnly {
			kind = "出力のみ"
		}
		found = append(found, kind+" "+strings.Join(labels, " "))
	}
	return found
}

func expectArchived(t *testing.T, root string, want ...string) {
	t.Helper()
	if got := archived(t, root); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestInterruptedRunKeepsItsOutputsApart(t *testing.T) {
	for name, exit := range map[string]error{"終了コードあり": errors.New("exit 130"), "終了コードなし": nil} {
		t.Run(name, func(t *testing.T) {
			run, pahcer := newRun(t)
			pahcer.run = func() error {
				pahcer.writeOutputs("A", 0, 1, 2)
				pahcer.writeResult(time.Now().Add(-time.Hour), 0, 1, 2)
				return nil
			}
			if _, err := run.Handle(application.RunRequest{}); err != nil {
				t.Fatal(err)
			}

			pahcer.run = func() error { pahcer.writeOutputs("B", 0, 1); return exit }
			for range 2 {
				_, err := run.Handle(application.RunRequest{})
				if err == nil || !strings.Contains(err.Error(), "2 ケースの出力") || (exit != nil && !errors.Is(err, exit)) {
					t.Fatalf("err = %v", err)
				}
			}

			pahcer.run = func() error {
				pahcer.writeOutputs("C", 0)
				pahcer.writeResult(time.Now().Add(time.Hour), 0)
				return nil
			}
			if _, err := run.Handle(application.RunRequest{}); err != nil {
				t.Fatal(err)
			}
			expectArchived(t, pahcer.root, "結果あり 0=C", "出力のみ 0=B 1=B", "出力のみ 0=B 1=B", "結果あり 0=A 1=A 2=A")
		})
	}
}

func TestOutputOnlyExecution(t *testing.T) {
	run, pahcer := newRun(t)
	pahcer.run = func() error { pahcer.writeOutputs("B", 0, 12345); return nil }
	if _, err := run.Handle(application.RunRequest{}); err == nil {
		t.Fatal("interruption not reported")
	}
	executions, _ := run.Executions.FindAll()
	id := executions[0].ID
	if ok, err := application.UpdateComment(run.Executions, id, "途中まで"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	execution, err := run.Executions.FindByID(id)
	if err != nil || execution.Comment != "途中まで" || !execution.OutputOnly || time.Since(execution.StartTime) > time.Minute {
		t.Errorf("execution = %+v, %v", execution, err)
	}
	cases, err := run.TestCases.FindByExecutionID(id)
	if err != nil || len(cases) != 2 || !cases[0].FoundOutput || cases[0].FirstInputLine != "3 4" || cases[1].StderrVars["x"] != 12346 {
		t.Errorf("cases = %+v, %v", cases, err)
	}
	if missing, err := run.Executions.FindByID("20200101_000000_outputonly"); missing != nil || err != nil {
		t.Errorf("missing = %+v, %v", missing, err)
	}
	// pahcer が読む場所には何も書かない。
	if _, err := os.Stat(filepath.Join(pahcer.root, "pahcer")); !os.IsNotExist(err) {
		t.Errorf("pahcer directory: %v", err)
	}
}

func TestLeftoversAreKeptBeforeTheNextRun(t *testing.T) {
	complete := func(pahcer *scriptedPahcer) func() error {
		return func() error {
			pahcer.writeOutputs("N", 0)
			pahcer.writeResult(time.Now().Add(time.Hour), 0)
			return nil
		}
	}
	t.Run("ターミナルで最後まで実行した出力は、その実行のもの", func(t *testing.T) {
		run, pahcer := newRun(t)
		start := time.Now()
		pahcer.writeOutputs("T", 0, 1)
		pahcer.writeResult(start, 0, 1)
		pahcer.run = complete(pahcer)
		result, err := run.Handle(application.RunRequest{})
		if err != nil || len(result.Messages) != 1 || strings.Contains(result.Messages[0], "出力のみ") {
			t.Fatalf("%v, %v", result, err)
		}
		expectArchived(t, pahcer.root, "結果あり 0=N", "結果あり 0=T 1=T")
	})
	t.Run("結果のあとに書かれた出力は、別の中断した実行のもの", func(t *testing.T) {
		run, pahcer := newRun(t)
		id := pahcer.writeResult(time.Now().Add(-time.Hour), 0, 1)
		old := time.Now().Add(-30 * time.Minute)
		if err := os.Chtimes(resultPath(pahcer.root, id), old, old); err != nil {
			t.Fatal(err)
		}
		pahcer.writeOutputs("T", 0)
		pahcer.run = complete(pahcer)
		if _, err := run.Handle(application.RunRequest{}); err != nil {
			t.Fatal(err)
		}
		expectArchived(t, pahcer.root, "結果あり 0=N", "出力のみ 0=T", "結果あり 0= 1=")
	})
}

func TestRunWithoutAnyOutputReportsPahcersError(t *testing.T) {
	run, pahcer := newRun(t)
	broken := errors.New("compile error")
	pahcer.run = func() error { return broken }
	if _, err := run.Handle(application.RunRequest{}); err != broken {
		t.Errorf("err = %v", err)
	}
	expectArchived(t, pahcer.root)
}

func TestOneRunAtATime(t *testing.T) {
	run, pahcer := newRun(t)
	pahcer.run = func() error {
		pahcer.writeOutputs("A", 0)
		var precondition *application.PreconditionFailedError
		if _, err := run.Handle(application.RunRequest{}); !errors.As(err, &precondition) {
			t.Errorf("second run: %v", err)
		}
		pahcer.writeResult(time.Now(), 0)
		return nil
	}
	// 終わったあとはまた実行できる。同じ秒に始めて前の結果を上書きすることもない。
	for range 2 {
		if _, err := run.Handle(application.RunRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	expectArchived(t, pahcer.root, "結果あり 0=A", "結果あり 0=A")
}

func TestScoresIgnoreOutputOnlyExecutions(t *testing.T) {
	run, pahcer := newRun(t)
	writeFile(t, filepath.Join(pahcer.root, "pahcer_config.toml"), "problem_name = \"p\"\nobjective = \"Min\"\nstart_seed = 0\nend_seed = 1\n")
	pahcer.run = func() error { pahcer.writeOutputs("B", 0); return nil }
	if _, err := run.Handle(application.RunRequest{}); err == nil {
		t.Fatal("interruption not reported")
	}
	id := pahcer.writeResult(time.Now().Add(-time.Hour), 0)
	summaries := TestCaseSummaryQuery{Root: pahcer.root}
	tree := application.Tree{Executions: run.Executions, TestCases: run.TestCases, Summaries: summaries, Config: run.Config}
	data, err := tree.Load()
	if err != nil || len(data.Executions) != 2 || !data.Executions[0].OutputOnly || data.BestScores[0] != 100 || len(data.TestCases) != 1 {
		t.Fatalf("tree = %+v, %v", data, err)
	}
	interrupted := data.Executions[0].ID
	if cases, err := tree.LoadCases(interrupted, domain.CaseSeedAsc); err != nil || len(cases.Cases) != 1 {
		t.Errorf("cases = %+v, %v", cases, err)
	}
	if seeds, err := tree.LoadSeedExecutions(0, domain.SeedRunExecutionAsc); err != nil || len(seeds) != 1 || seeds[0].Execution.ID != id {
		t.Errorf("seed executions = %+v, %v", seeds, err)
	}
	comparison := application.Comparison{Executions: run.Executions, TestCases: run.TestCases, Summaries: summaries, Configs: ComparisonConfigRepository{Root: pahcer.root}, Config: run.Config}
	if got, err := comparison.Load([]string{interrupted, id}); err != nil || len(got.Results) != 1 || len(got.RankingPool) != 1 {
		t.Errorf("comparison = %+v, %v", got, err)
	}
	if got, err := comparison.Load([]string{interrupted}); err != nil || got != nil {
		t.Errorf("only output-only: %+v, %v", got, err)
	}
}
