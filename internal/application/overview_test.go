package application

import (
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// overviewOf は、実行ごとの seed→スコアから Overview を作る。runs は新しい順。
func overviewOf(objective domain.Objective, runs []string, scores map[string]map[int]float64) Overview {
	executions := &fakeExecutions{}
	testCases := &fakeTestCases{}
	for i, id := range runs {
		executions.items = append(executions.items, domain.Execution{ID: id, StartTime: time.Unix(int64(1000-i), 0), OutputOnly: scores[id] == nil})
		for seed, score := range scores[id] {
			testCases.items = append(testCases.items, domain.TestCase{ExecutionID: id, Seed: seed, Score: score})
		}
	}
	config := &fakeConfig{config: &domain.PahcerConfig{ProblemName: "p", EndSeed: 2, Objective: objective}}
	return Overview{Tree: Tree{Executions: executions, TestCases: testCases, Summaries: summaries{testCases}, Config: config}}
}

func TestOverviewComparesWithTheLastRunOfTheSameSeeds(t *testing.T) {
	overview := overviewOf(domain.ObjectiveMax, []string{"d", "broken", "c", "b", "a"}, map[string]map[int]float64{
		"a": {0: 100, 1: 100},
		"b": {0: 90, 1: 50},
		"c": {0: 200}, // 1 ケースだけの試し
		"d": {0: 100, 1: 0},
	})
	data, err := overview.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := data.Runs[0].VersusPrevious; got == nil || got.Base.ID != "b" || got.CommonSeeds != 2 || got.Better != 1 || got.Failed != 1 {
		t.Errorf("d は同じ seed の b と比べる: %+v", got)
	}
	if got := data.Runs[1].VersusPrevious; got != nil {
		t.Errorf("スコアのない実行は比べない: %+v", got)
	}
	if got := data.Runs[2].VersusPrevious; got == nil || got.Base.ID != "b" || got.CommonSeeds != 1 {
		t.Errorf("c は共通の seed がある b と比べる: %+v", got)
	}
	if data.Runs[4].VersusPrevious != nil {
		t.Error("最初の実行に比べる相手はない")
	}
	best := []string{}
	for _, run := range data.Runs {
		if run.IsBest {
			best = append(best, run.Execution.ID)
		}
	}
	if len(best) != 1 || best[0] != "a" {
		t.Errorf("最良の実行: %v", best)
	}
}

func TestOverviewRunDetail(t *testing.T) {
	overview := overviewOf(domain.ObjectiveMin, []string{"c", "b", "a"}, map[string]map[int]float64{
		"a": {0: 100, 1: 100},
		"b": {0: 200, 1: 50},
		"c": {0: 150, 1: 0},
	})
	detail, err := overview.LoadRun("c", RunBasePrevious)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Base.Base.ID != "b" || detail.Seeds[0].Change != domain.ChangeBetter || detail.Seeds[1].Change != domain.ChangeFailed {
		t.Errorf("前の実行と比べる: %+v", detail)
	}
	if detail, _ = overview.LoadRun("c", RunBaseBest); detail.Base.Base.ID != "a" || detail.Seeds[0].Change != domain.ChangeWorse {
		t.Errorf("最良の実行と比べる: %+v", detail)
	}
	if detail, _ = overview.LoadRun("a", "c"); detail.Base.Base.ID != "c" || !detail.Run.IsBest || detail.VersusBest.Base.ID != "b" {
		t.Errorf("選んだ実行と比べる: %+v", detail)
	}
	if detail, err = overview.LoadRun("missing", RunBasePrevious); detail != nil || err != nil {
		t.Errorf("ない実行は nil: %+v, %v", detail, err)
	}
}

func TestOverviewBaseline(t *testing.T) {
	overview := overviewOf(domain.ObjectiveMax, []string{"b", "a"}, map[string]map[int]float64{"a": {0: 10, 1: 20}, "b": {0: 30}})
	baseline, err := overview.Baseline(0, 2)
	if err != nil || baseline.Previous == nil || baseline.Previous.ID != "a" || baseline.Scores[1] != 20 || baseline.BestScores[0] != 30 {
		t.Errorf("同じ範囲の a と比べる: %+v, %v", baseline, err)
	}
	if baseline, err = overview.Baseline(5, 9); err != nil || baseline.Previous != nil {
		t.Errorf("共通の seed がなければ相手はない: %+v, %v", baseline, err)
	}
}
