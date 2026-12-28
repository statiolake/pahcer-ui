package application

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/expr"
)

// ComparisonViewOptions are the user's inputs to the derived view.
type ComparisonViewOptions struct {
	FeatureString      string `json:"featureString"`
	XAxis              string `json:"xAxis"`
	YAxis              string `json:"yAxis"`
	SkipFailed         bool   `json:"skipFailed"`
	Filter             string `json:"filter"`
	BestRankingInclude string `json:"bestRankingInclude"`
	BestRankingExclude string `json:"bestRankingExclude"`
}

type ChartGroupPoint struct {
	Seed int     `json:"seed"`
	Y    float64 `json:"y"`
}

type ChartPoint struct {
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	ResultID  string             `json:"resultId"`
	Seed      int                `json:"seed"`
	Variables map[string]float64 `json:"variables"`
	Group     []ChartGroupPoint  `json:"group,omitempty"`
}

type ChartDataset struct {
	Label    string       `json:"label"`
	ResultID string       `json:"resultId"`
	Data     []ChartPoint `json:"data"`
}

type ComparisonChart struct {
	Datasets   []ChartDataset `json:"datasets"`
	XAxisLabel string         `json:"xAxisLabel"`
	YAxisLabel string         `json:"yAxisLabel"`
}

type ComparisonStatsRow struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	TotalScore      float64 `json:"totalScore"`
	Mean            float64 `json:"mean"`
	SD              float64 `json:"sd"`
	BestCount       int     `json:"bestCount"`
	UniqueBestCount int     `json:"uniqueBestCount"`
	FailCount       int     `json:"failCount"`
	FilteredCount   int     `json:"filteredCount"`
	TotalCount      int     `json:"totalCount"`
	// Rank is over all seeds; absent when the execution is outside the pool.
	Rank *int `json:"rank,omitempty"`
	// SubRank is over the filtered seeds; absent without a filter or when the
	// selected executions' filtered seeds differ.
	SubRank *int `json:"subRank,omitempty"`
}

type ComparisonValidation struct {
	XAxis  bool `json:"xAxis"`
	YAxis  bool `json:"yAxis"`
	Filter bool `json:"filter"`
}

// ComparisonView is what the comparison view renders.
type ComparisonView struct {
	Chart      ComparisonChart      `json:"chart"`
	Stats      []ComparisonStatsRow `json:"stats"`
	Validation ComparisonValidation `json:"validation"`
	// EvaluationErrors lists, without duplicates, why points were dropped from
	// the chart or seeds were filtered out: a valid expression can still fail on
	// the data (an unknown variable, a division by zero).
	EvaluationErrors []string `json:"evaluationErrors"`
}

// BuildComparisonView derives the chart and stats from the raw data.
func BuildComparisonView(data ComparisonData, options ComparisonViewOptions) ComparisonView {
	b := viewBuilder{data: data, options: options, features: strings.Fields(options.FeatureString), inputs: map[int][]string{}}
	for _, seed := range data.Seeds {
		b.inputs[seed] = strings.Fields(data.InputData[seed])
	}
	if strings.TrimSpace(options.Filter) != "" {
		filter, err := expr.Parse(options.Filter)
		b.filter, b.filterInvalid = &filter, err != nil
	}

	return ComparisonView{
		Chart:            b.chart(),
		Stats:            b.stats(),
		Validation:       ComparisonValidation{XAxis: expr.IsValid(options.XAxis), YAxis: expr.IsValid(options.YAxis), Filter: expr.IsValid(options.Filter)},
		EvaluationErrors: b.errors,
	}
}

type viewBuilder struct {
	data          ComparisonData
	options       ComparisonViewOptions
	features      []string
	inputs        map[int][]string
	filter        *expr.Expr
	filterInvalid bool
	errors        []string
}

func (b *viewBuilder) report(err error) {
	if !slices.Contains(b.errors, err.Error()) {
		b.errors = append(b.errors, err.Error())
	}
}

type seedPoint struct {
	seed   int
	c      ComparisonCase
	inputs []string
	stderr map[string]float64
}

func toNumber(s string) float64 {
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

func (b *viewBuilder) seedVars(p seedPoint) expr.Vars {
	vars := expr.Vars{
		"seed":     {float64(p.seed)},
		"absScore": {p.c.Score},
		"relScore": {p.c.RelativeScore},
		"sec":      {p.c.ExecutionTime},
		"msec":     {float64(p.c.ExecutionTime * 1000)},
	}
	for i, name := range b.features {
		if i < len(p.inputs) {
			vars[name] = []float64{toNumber(p.inputs[i])}
		}
	}
	for name, value := range p.stderr {
		vars["$"+name] = []float64{value}
	}
	return vars
}

// scalars は 1 ケース分の変数を、ツールチップに出す値の一覧にする。
func scalars(vars expr.Vars) map[string]float64 {
	values := make(map[string]float64, len(vars))
	for name, vector := range vars {
		values[name] = vector[0]
	}
	return values
}

func (b *viewBuilder) groupVars(group []seedPoint) expr.Vars {
	column := func(value func(seedPoint) float64) []float64 {
		values := make([]float64, len(group))
		for i, p := range group {
			values[i] = value(p)
		}
		return values
	}
	vars := expr.Vars{
		"seed":     column(func(p seedPoint) float64 { return float64(p.seed) }),
		"absScore": column(func(p seedPoint) float64 { return p.c.Score }),
		"relScore": column(func(p seedPoint) float64 { return p.c.RelativeScore }),
		"sec":      column(func(p seedPoint) float64 { return p.c.ExecutionTime }),
		"msec":     column(func(p seedPoint) float64 { return float64(p.c.ExecutionTime * 1000) }),
	}
	for i, name := range b.features {
		vars[name] = column(func(p seedPoint) float64 {
			if i < len(p.inputs) {
				return toNumber(p.inputs[i])
			}
			return 0
		})
	}
	for _, p := range group {
		for name := range p.stderr {
			if _, done := vars["$"+name]; !done {
				vars["$"+name] = column(func(q seedPoint) float64 { return q.stderr[name] })
			}
		}
	}
	return vars
}

// matchesFilter is true when there is no filter or it evaluates to non-zero, so
// that `(N >= 100) + (M == 5)`, 2 when both hold, works as "or". An
// expression that does not parse matches nothing, and Validation says why.
// 実行していない Seed (ran が false) に標準エラーの変数がないのは当たり前なので、
// 評価できなくても知らせない。
func (b *viewBuilder) matchesFilter(vars expr.Vars, ran bool) bool {
	if b.filter == nil {
		return true
	}
	if b.filterInvalid {
		return false
	}
	result, err := b.filter.Eval(vars)
	if err != nil {
		if ran {
			b.report(err)
		}
		return false
	}
	return len(result) > 0 && result[0] != 0
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (b *viewBuilder) chart() ComparisonChart {
	chart := ComparisonChart{Datasets: make([]ChartDataset, 0, len(b.data.Results)), XAxisLabel: b.options.XAxis, YAxisLabel: b.options.YAxis}
	xAxis, xErr := expr.Parse(b.options.XAxis)
	yAxis, yErr := expr.Parse(b.options.YAxis)
	for _, result := range b.data.Results {
		dataset := ChartDataset{Label: result.Time, ResultID: result.ID, Data: []ChartPoint{}}
		if xErr == nil && yErr == nil {
			dataset.Data = b.points(result, xAxis, yAxis)
		}
		chart.Datasets = append(chart.Datasets, dataset)
	}
	return chart
}

func (b *viewBuilder) points(result ComparisonResult, xAxis, yAxis expr.Expr) []ChartPoint {
	cases := casesBySeed(result)
	xValues := []float64{}
	groups := map[float64][]seedPoint{}
	for _, seed := range b.data.Seeds {
		c, ok := cases[seed]
		if !ok || (b.options.SkipFailed && c.Score <= 0) {
			continue
		}
		p := seedPoint{seed: seed, c: c, inputs: b.inputs[seed], stderr: b.data.StderrData[result.ID][seed]}
		vars := b.seedVars(p)
		if !b.matchesFilter(vars, true) {
			continue
		}
		xResult, err := xAxis.Eval(vars)
		if err != nil {
			b.report(err)
			continue
		}
		x := xResult[0]
		if !isFinite(x) {
			continue
		}
		if _, seen := groups[x]; !seen {
			xValues = append(xValues, x)
		}
		groups[x] = append(groups[x], p)
	}

	points := []ChartPoint{}
	for _, x := range xValues {
		group := groups[x]
		yResult, err := yAxis.Eval(b.groupVars(group))
		if err != nil {
			b.report(err)
			continue
		}
		switch len(yResult) {
		case len(group):
			for i, p := range group {
				if isFinite(yResult[i]) {
					points = append(points, ChartPoint{X: x, Y: yResult[i], ResultID: result.ID, Seed: p.seed, Variables: scalars(b.seedVars(p))})
				}
			}
		case 1:
			if isFinite(yResult[0]) {
				point := ChartPoint{X: x, Y: yResult[0], ResultID: result.ID, Seed: group[0].seed, Variables: map[string]float64{}}
				for _, p := range group {
					point.Group = append(point.Group, ChartGroupPoint{Seed: p.seed, Y: b.singleSeedY(p, yAxis)})
				}
				points = append(points, point)
			}
		}
	}
	slices.SortStableFunc(points, func(a, c ChartPoint) int { return cmp.Compare(a.X, c.X) })
	return points
}

// singleSeedY is one seed's own value inside an aggregated point, for the
// point's details. It falls back to the score when the expression needs more
// than one seed.
func (b *viewBuilder) singleSeedY(p seedPoint, yAxis expr.Expr) float64 {
	result, err := yAxis.Eval(b.seedVars(p))
	if err != nil || !isFinite(result[0]) {
		return p.c.Score
	}
	return result[0]
}

func casesBySeed(result ComparisonResult) map[int]ComparisonCase {
	cases := make(map[int]ComparisonCase, len(result.Cases))
	for _, c := range result.Cases {
		if _, seen := cases[c.Seed]; !seen {
			cases[c.Seed] = c
		}
	}
	return cases
}

func (b *viewBuilder) stats() []ComparisonStatsRow {
	pool := domain.FilterByComment(b.data.RankingPool, b.options.BestRankingInclude, b.options.BestRankingExclude)
	best := domain.BestScores(domain.FlatCases(pool), b.data.Objective)
	achievers := domain.CountBestAchievers(pool, best)

	rows := make([]ComparisonStatsRow, 0, len(b.data.Results))
	filteredSeeds := make([][]int, 0, len(b.data.Results))
	for _, result := range b.data.Results {
		cases := casesBySeed(result)
		seeds := b.filteredSeeds(result, cases)
		filteredSeeds = append(filteredSeeds, seeds)

		row := ComparisonStatsRow{ID: result.ID, Name: result.Time, FilteredCount: len(seeds), TotalCount: len(b.data.Seeds)}
		scores := []float64{}
		for _, seed := range seeds {
			c, ok := cases[seed]
			if !ok || c.Score <= 0 {
				row.FailCount++
				continue
			}
			scores = append(scores, c.Score)
			row.TotalScore += c.Score
			if bestScore, ok := best[seed]; ok && c.Score == bestScore {
				row.BestCount++
				if achievers[seed] == 1 {
					row.UniqueBestCount++
				}
			}
		}
		if len(scores) > 0 {
			mean := row.TotalScore / float64(len(scores))
			variance := 0.0
			for _, score := range scores {
				d := score - mean
				variance += float64(d * d)
			}
			row.Mean = math.Floor(mean + 0.5)
			row.SD = math.Floor(math.Sqrt(variance/float64(len(scores))) + 0.5)
		}
		rows = append(rows, row)
	}

	ranks := domain.RankSubmissions(pool, b.data.Seeds, b.data.Objective)
	var subRanks map[string]int
	if b.filter != nil && domain.SameSeedSets(filteredSeeds) && len(filteredSeeds) > 0 {
		subRanks = domain.RankSubmissions(pool, filteredSeeds[0], b.data.Objective)
	}
	for i := range rows {
		if rank, ok := ranks[rows[i].ID]; ok {
			rows[i].Rank = &rank
		}
		if rank, ok := subRanks[rows[i].ID]; ok {
			rows[i].SubRank = &rank
		}
	}
	return rows
}

// filteredSeeds は result に効くフィルタで残る Seed を返す。result がその Seed を
// 実行していなければスコア 0 とみなす。フィルタがないときと同じく、失敗として数える。
func (b *viewBuilder) filteredSeeds(result ComparisonResult, cases map[int]ComparisonCase) []int {
	if b.filter == nil {
		return b.data.Seeds
	}
	seeds := []int{}
	for _, seed := range b.data.Seeds {
		c, ran := cases[seed]
		vars := b.seedVars(seedPoint{seed: seed, c: c, inputs: b.inputs[seed], stderr: b.data.StderrData[result.ID][seed]})
		if b.matchesFilter(vars, ran) {
			seeds = append(seeds, seed)
		}
	}
	return seeds
}
