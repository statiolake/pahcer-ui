package application

import (
	"testing"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type fakeComparisonConfigs struct {
	config   ComparisonConfig
	upserted []ComparisonConfig
}

func (f *fakeComparisonConfigs) Find() (ComparisonConfig, error) { return f.config, nil }
func (f *fakeComparisonConfigs) Upsert(c ComparisonConfig) error {
	f.upserted = append(f.upserted, c)
	return nil
}

func TestComparisonLoad(t *testing.T) {
	testCases := &fakeTestCases{items: []domain.TestCase{
		{ExecutionID: "a", Seed: 1, Score: 10, FirstInputLine: "5", StderrVars: map[string]float64{"w": 1}},
		{ExecutionID: "a", Seed: 0, Score: 0, FirstInputLine: "3"},
		{ExecutionID: "b", Seed: 1, Score: 20},
		{ExecutionID: "best", Seed: 1, Score: 40},
	}}
	configs := &fakeComparisonConfigs{config: DefaultComparisonConfig()}
	comparison := Comparison{
		Executions: &fakeExecutions{items: []domain.Execution{{ID: "best", StartTime: at(3)}, {ID: "b", StartTime: at(2)}, {ID: "a", StartTime: at(1), Comment: "c"}}},
		TestCases:  testCases,
		Summaries:  summaries{testCases},
		Configs:    configs,
		Config:     maxConfig(),
	}

	data, err := comparison.Load([]string{"b", "a", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if data.Results[0].ID != "b" || data.Results[1].ID != "a" || len(data.Results) != 2 {
		t.Errorf("results = %+v", data.Results)
	}
	// Relative scores use the best of all executions, not only the selected.
	if got := data.Results[0].Cases[0].RelativeScore; got != 50 {
		t.Errorf("relative = %v", got)
	}
	if data.Seeds[0] != 0 || data.Seeds[1] != 1 || data.InputData[0] != "3" {
		t.Errorf("seeds=%v input=%v", data.Seeds, data.InputData)
	}
	if data.StderrData["a"][1]["w"] != 1 || data.StderrData["a"][0] == nil {
		t.Errorf("stderr = %v", data.StderrData)
	}
	if len(data.RankingPool) != 3 || data.RankingPool[2].Comment != "c" {
		t.Errorf("pool = %+v", data.RankingPool)
	}

	if none, err := comparison.Load([]string{"missing"}); none != nil || err != nil {
		t.Errorf("none = %+v, %v", none, err)
	}
	comparison.Config = &fakeConfig{}
	if _, err := comparison.Load([]string{"a"}); err == nil {
		t.Error("missing config accepted")
	}
}

func viewData() ComparisonData {
	return ComparisonData{
		Results: []ComparisonResult{
			{ID: "a", Time: "A", Cases: []ComparisonCase{{Seed: 0, Score: 10, RelativeScore: 50, ExecutionTime: 1}, {Seed: 1, Score: 0}, {Seed: 2, Score: 30, RelativeScore: 100}}},
			{ID: "b", Time: "B", Cases: []ComparisonCase{{Seed: 0, Score: 20, RelativeScore: 100}, {Seed: 1, Score: 5, RelativeScore: 100}}},
		},
		Seeds:      []int{0, 1, 2},
		InputData:  map[int]string{0: "1 x", 1: "2 x", 2: "2 x"},
		StderrData: map[string]map[int]map[string]float64{"a": {0: {"w": 7}}},
		RankingPool: []domain.RankedSubmission{
			{ID: "a", Comment: "x", Cases: []domain.SeedScore{{Seed: 0, Score: 10}, {Seed: 1, Score: 0}, {Seed: 2, Score: 30}}},
			{ID: "b", Comment: "y", Cases: []domain.SeedScore{{Seed: 0, Score: 20}, {Seed: 1, Score: 5}}},
		},
		Objective: domain.ObjectiveMax,
	}
}

func TestViewChartPerSeedAndAggregated(t *testing.T) {
	view := BuildComparisonView(viewData(), ComparisonViewOptions{FeatureString: "N", XAxis: "seed", YAxis: "absScore * 2", SkipFailed: true})
	a := view.Chart.Datasets[0].Data
	if len(a) != 2 || a[0].Y != 20 || a[1].X != 2 || a[0].Variables["absScore"] != 10 {
		t.Errorf("per seed = %+v", a)
	}
	// ツールチップには、入力の特徴量と標準エラーの変数も出す。
	if a[0].Variables["N"] != 1 || a[0].Variables["$w"] != 7 {
		t.Errorf("variables = %v", a[0].Variables)
	}

	view = BuildComparisonView(viewData(), ComparisonViewOptions{FeatureString: "N", XAxis: "N", YAxis: "avg(absScore)", SkipFailed: false})
	a = view.Chart.Datasets[0].Data
	if len(a) != 2 || a[1].X != 2 || a[1].Y != 15 || len(a[1].Group) != 2 || a[1].Group[1].Y != 30 {
		t.Errorf("aggregated = %+v", a)
	}
}

func TestViewStats(t *testing.T) {
	view := BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore"})
	a, b := view.Stats[0], view.Stats[1]
	if a.TotalScore != 40 || a.Mean != 20 || a.SD != 10 || a.FailCount != 1 || a.BestCount != 1 || a.UniqueBestCount != 1 || a.TotalCount != 3 {
		t.Errorf("a = %+v", a)
	}
	if b.BestCount != 2 || b.FailCount != 1 {
		t.Errorf("b = %+v", b)
	}
	if *a.Rank != 1 || *b.Rank != 2 || a.SubRank != nil {
		t.Errorf("ranks: %v %v %v", *a.Rank, *b.Rank, a.SubRank)
	}

	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore", BestRankingInclude: "x"})
	if view.Stats[1].Rank != nil || view.Stats[0].BestCount != 2 {
		t.Errorf("pool filter: %+v", view.Stats)
	}
}

func TestViewFilterAndSubRank(t *testing.T) {
	view := BuildComparisonView(viewData(), ComparisonViewOptions{FeatureString: "N", XAxis: "seed", YAxis: "absScore", Filter: "seed == 0"})
	if view.Stats[0].FilteredCount != 1 || *view.Stats[0].SubRank != 2 || *view.Stats[1].SubRank != 1 {
		t.Errorf("stats = %+v", view.Stats)
	}
	if len(view.Chart.Datasets[0].Data) != 1 {
		t.Errorf("chart = %+v", view.Chart.Datasets[0].Data)
	}
	// b は Seed 2 を実行していない。すべて残すフィルタは、フィルタなしと同じ結果になる。
	all := BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore"}).Stats
	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore", Filter: "seed >= 0"})
	for i, row := range view.Stats {
		if row.FilteredCount != 3 || row.FailCount != all[i].FailCount || row.SubRank == nil || *row.SubRank != *all[i].Rank {
			t.Errorf("row = %+v, want like %+v", row, all[i])
		}
	}
	// スコアで決まるフィルタでは残る Seed が実行ごとに違うので、順位を比べられない。
	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore", Filter: "absScore >= 20"})
	if view.Stats[0].SubRank != nil {
		t.Errorf("subRank = %v", *view.Stats[0].SubRank)
	}
	// 比較の和は「または」になる。両方が成り立って 2 になる Seed も、グラフと表の両方に残す。
	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore", Filter: "(seed >= 0) + (seed == 0)"})
	if len(view.Chart.Datasets[0].Data) != 3 || view.Stats[0].FilteredCount != 3 {
		t.Errorf("or = %+v", view)
	}
	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "absScore", Filter: "$w > 0"})
	if len(view.EvaluationErrors) != 1 || view.Stats[0].FilteredCount != 1 || view.Stats[1].FilteredCount != 0 {
		t.Errorf("view = %+v", view)
	}
}

func TestViewInvalidExpressions(t *testing.T) {
	view := BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "1 +", YAxis: "absScore", Filter: "("})
	if view.Validation.XAxis || !view.Validation.YAxis || view.Validation.Filter {
		t.Errorf("validation = %+v", view.Validation)
	}
	if len(view.Chart.Datasets[0].Data) != 0 || view.Stats[0].FilteredCount != 0 {
		t.Errorf("view = %+v", view)
	}
}

func TestViewReportsEvaluationFailures(t *testing.T) {
	view := BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "nope"})
	if len(view.EvaluationErrors) != 1 || len(view.Chart.Datasets[0].Data) != 0 {
		t.Errorf("errors = %v", view.EvaluationErrors)
	}
	// Non-finite values cannot be plotted or encoded as JSON.
	view = BuildComparisonView(viewData(), ComparisonViewOptions{XAxis: "seed", YAxis: "0 ^ (0 - 1)"})
	if len(view.Chart.Datasets[0].Data) != 0 {
		t.Errorf("points = %+v", view.Chart.Datasets[0].Data)
	}
}
