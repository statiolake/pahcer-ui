package application

import (
	"cmp"
	"slices"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// ComparisonConfig is the comparison view's saved settings.
type ComparisonConfig struct {
	FeatureString      string `json:"featureString"`
	XAxis              string `json:"xAxis"`
	YAxis              string `json:"yAxis"`
	ChartType          string `json:"chartType"`
	SkipFailed         bool   `json:"skipFailed"`
	Filter             string `json:"filter"`
	BestRankingInclude string `json:"bestRankingInclude"`
	BestRankingExclude string `json:"bestRankingExclude"`
}

// DefaultComparisonConfig returns the settings used until the user saves any.
func DefaultComparisonConfig() ComparisonConfig {
	return ComparisonConfig{FeatureString: "N M K", XAxis: "seed", YAxis: "avg(absScore)", ChartType: "line", SkipFailed: true}
}

type ComparisonCase struct {
	Seed          int     `json:"seed"`
	Score         float64 `json:"score"`
	RelativeScore float64 `json:"relativeScore"`
	ExecutionTime float64 `json:"executionTime"`
}

type ComparisonResult struct {
	ID    string           `json:"id"`
	Time  string           `json:"time"`
	Cases []ComparisonCase `json:"cases"`
}

// ComparisonData is the raw data the comparison view derives everything from.
type ComparisonData struct {
	Results    []ComparisonResult                    `json:"results"`
	Seeds      []int                                 `json:"seeds"`
	InputData  map[int]string                        `json:"inputData"`
	StderrData map[string]map[int]map[string]float64 `json:"stderrData"`
	Config     ComparisonConfig                      `json:"config"`
	// RankingPool holds all executions, for #Best, #Unique and ranks.
	RankingPool []domain.RankedSubmission `json:"rankingPool"`
	Objective   domain.Objective          `json:"objective"`
}

// Comparison loads and saves what the comparison view needs.
type Comparison struct {
	Executions ExecutionRepository
	TestCases  TestCaseRepository
	Summaries  TestCaseSummaryQuery
	Configs    ComparisonConfigRepository
	Config     PahcerConfigRepository
}

// Load returns the data of the given executions, or nil if none of them exists.
// スコアのない (OutputOnly の) 実行は、比べるものがないので除く。
func (c Comparison) Load(executionIDs []string) (*ComparisonData, error) {
	executions := []domain.Execution{}
	for _, id := range executionIDs {
		execution, err := c.Executions.FindByID(id)
		if err != nil {
			return nil, err
		}
		if execution != nil && !execution.OutputOnly {
			executions = append(executions, *execution)
		}
	}
	if len(executions) == 0 {
		return nil, nil
	}
	config, err := requireConfig(c.Config)
	if err != nil {
		return nil, err
	}

	// Best scores come from all executions so that relative scores stay
	// comparable regardless of the selection.
	all, err := c.Executions.FindAll()
	if err != nil {
		return nil, err
	}
	pool := make([]domain.RankedSubmission, 0, len(all))
	for _, execution := range all {
		if execution.OutputOnly {
			continue
		}
		summaries, err := c.Summaries.FindByExecutionID(execution.ID)
		if err != nil {
			return nil, err
		}
		cases := make([]domain.SeedScore, 0, len(summaries))
		for _, s := range summaries {
			cases = append(cases, domain.SeedScore{Seed: s.Seed, Score: s.Score})
		}
		pool = append(pool, domain.RankedSubmission{ID: execution.ID, Comment: execution.Comment, Cases: cases})
	}
	best := domain.BestScores(domain.FlatCases(pool), config.Objective)

	data := ComparisonData{
		Results:     make([]ComparisonResult, 0, len(executions)),
		Seeds:       []int{},
		InputData:   map[int]string{},
		StderrData:  map[string]map[int]map[string]float64{},
		RankingPool: pool,
		Objective:   config.Objective,
	}
	if data.Config, err = c.Configs.Find(); err != nil {
		return nil, err
	}
	for _, execution := range executions {
		testCases, err := c.TestCases.FindByExecutionID(execution.ID)
		if err != nil {
			return nil, err
		}
		result := ComparisonResult{ID: execution.ID, Time: execution.LongTitle(), Cases: make([]ComparisonCase, 0, len(testCases))}
		stderr := make(map[int]map[string]float64, len(testCases))
		for _, t := range testCases {
			bestScore, ok := best[t.Seed]
			result.Cases = append(result.Cases, ComparisonCase{
				Seed:          t.Seed,
				Score:         t.Score,
				RelativeScore: domain.RelativeScore(t.Score, bestScore, ok, config.Objective),
				ExecutionTime: t.ExecutionTime,
			})
			if _, seen := data.InputData[t.Seed]; !seen {
				data.InputData[t.Seed] = t.FirstInputLine
				data.Seeds = append(data.Seeds, t.Seed)
			}
			stderr[t.Seed] = t.StderrVars
			if stderr[t.Seed] == nil {
				stderr[t.Seed] = map[string]float64{}
			}
		}
		data.Results = append(data.Results, result)
		data.StderrData[execution.ID] = stderr
	}
	slices.SortFunc(data.Seeds, func(a, b int) int { return cmp.Compare(a, b) })
	return &data, nil
}

// SaveConfig saves the view's settings.
func (c Comparison) SaveConfig(config ComparisonConfig) error { return c.Configs.Upsert(config) }
