package application

import (
	"cmp"
	"slices"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type TreeExecutionSummary struct {
	ID              string  `json:"id"`
	ShortTitle      string  `json:"shortTitle"`
	LongTitle       string  `json:"longTitle"`
	TitleWithHash   string  `json:"titleWithHash"`
	StartTimeMillis int64   `json:"startTimeMillis"`
	Comment         string  `json:"comment"`
	TagName         *string `json:"tagName"`
	CommitHash      string  `json:"commitHash,omitempty"`
	// OutputOnly の実行にはスコアがない。ケースのスコアは 0 だが、意味を持たない。
	OutputOnly bool `json:"outputOnly,omitempty"`
	// Problem は pahcer の結果を読めない理由。あれば OutputOnly も true。
	Problem string `json:"problem,omitempty"`
}

type TreeTestCaseSummary struct {
	ExecutionID   string  `json:"executionId"`
	Seed          int     `json:"seed"`
	Score         float64 `json:"score"`
	ExecutionTime float64 `json:"executionTime"`
	ErrorMessage  string  `json:"errorMessage"`
}

type TreeTestCase struct {
	ExecutionID   string  `json:"executionId"`
	Seed          int     `json:"seed"`
	Score         float64 `json:"score"`
	ExecutionTime float64 `json:"executionTime"`
	ErrorMessage  string  `json:"errorMessage"`
	FoundOutput   bool    `json:"foundOutput"`
}

type TreeExecutionStats struct {
	Execution            TreeExecutionSummary `json:"execution"`
	CaseCount            int                  `json:"caseCount"`
	ACCount              int                  `json:"acCount"`
	TotalScore           float64              `json:"totalScore"`
	AverageScore         float64              `json:"averageScore"`
	AverageRelativeScore float64              `json:"averageRelativeScore"`
	MaxExecutionTime     float64              `json:"maxExecutionTime"`
	WASeeds              []int                `json:"waSeeds"`
}

// TreeData is everything the tree view needs at its top level.
type TreeData struct {
	Executions         []TreeExecutionSummary `json:"executions"`
	TestCases          []TreeTestCaseSummary  `json:"testCases"`
	Objective          domain.Objective       `json:"objective"`
	BestScores         map[int]float64        `json:"bestScores"`
	ExecutionStatsList []TreeExecutionStats   `json:"executionStatsList"`
}

type TreeExecutionCase struct {
	TestCase      TreeTestCase `json:"testCase"`
	RelativeScore float64      `json:"relativeScore"`
}

type TreeExecutionCases struct {
	ExecutionStats TreeExecutionStats  `json:"executionStats"`
	Cases          []TreeExecutionCase `json:"cases"`
}

type TreeSeedStats struct {
	Seed                 int     `json:"seed"`
	Count                int     `json:"count"`
	AverageScore         float64 `json:"averageScore"`
	AverageRelativeScore float64 `json:"averageRelativeScore"`
	BestScore            float64 `json:"bestScore"`
}

type TreeSeedExecution struct {
	Execution     TreeExecutionSummary `json:"execution"`
	TestCase      TreeTestCase         `json:"testCase"`
	RelativeScore float64              `json:"relativeScore"`
	IsLatest      bool                 `json:"isLatest"`
}

// Tree prepares the data of the tree view.
type Tree struct {
	Executions ExecutionRepository
	TestCases  TestCaseRepository
	Summaries  TestCaseSummaryQuery
	Config     PahcerConfigRepository
}

type treeSnapshot struct {
	data       TreeData
	executions []domain.Execution
}

func (t Tree) snapshot() (treeSnapshot, error) {
	executions, err := t.Executions.FindAll()
	if err != nil {
		return treeSnapshot{}, err
	}
	config, err := requireConfig(t.Config)
	if err != nil {
		return treeSnapshot{}, err
	}

	summaries := []TreeTestCaseSummary{}
	for _, execution := range executions {
		found, err := t.Summaries.FindByExecutionID(execution.ID)
		if err != nil {
			return treeSnapshot{}, err
		}
		summaries = append(summaries, found...)
	}

	scores := make([]domain.SeedScore, 0, len(summaries))
	results := make([]domain.CaseResult, 0, len(summaries))
	for _, s := range summaries {
		scores = append(scores, domain.SeedScore{Seed: s.Seed, Score: s.Score})
		results = append(results, domain.CaseResult{ExecutionID: s.ExecutionID, Seed: s.Seed, Score: s.Score, ExecutionTime: s.ExecutionTime})
	}
	best := domain.BestScores(scores, config.Objective)
	stats := domain.CalculateExecutionStats(executions, results, best, config.Objective)

	data := TreeData{
		Executions:         make([]TreeExecutionSummary, 0, len(executions)),
		TestCases:          summaries,
		Objective:          config.Objective,
		BestScores:         best,
		ExecutionStatsList: make([]TreeExecutionStats, 0, len(stats)),
	}
	for _, execution := range executions {
		data.Executions = append(data.Executions, toSummary(execution))
	}
	for _, s := range stats {
		data.ExecutionStatsList = append(data.ExecutionStatsList, toTreeStats(s))
	}
	return treeSnapshot{data: data, executions: executions}, nil
}

// Load returns the top level of the tree.
func (t Tree) Load() (TreeData, error) {
	snapshot, err := t.snapshot()
	return snapshot.data, err
}

// LoadCases returns an execution's cases, or nil if the execution does not exist.
func (t Tree) LoadCases(executionID string, order domain.CaseSortOrder) (*TreeExecutionCases, error) {
	snapshot, err := t.snapshot()
	if err != nil {
		return nil, err
	}
	data := snapshot.data
	index := slices.IndexFunc(data.ExecutionStatsList, func(s TreeExecutionStats) bool { return s.Execution.ID == executionID })
	if index < 0 {
		return nil, nil
	}

	cases, err := t.TestCases.FindByExecutionID(executionID)
	if err != nil {
		return nil, err
	}
	relative := make(map[int]float64, len(cases))
	for _, c := range cases {
		relative[c.Seed] = relativeScore(data, c.Seed, c.Score)
	}
	sorted, err := domain.SortCases(cases, order, relative)
	if err != nil {
		return nil, err
	}
	result := TreeExecutionCases{ExecutionStats: data.ExecutionStatsList[index], Cases: make([]TreeExecutionCase, 0, len(sorted))}
	for _, c := range sorted {
		result.Cases = append(result.Cases, TreeExecutionCase{TestCase: toTreeTestCase(c), RelativeScore: relative[c.Seed]})
	}
	return &result, nil
}

// LoadSeeds returns the stats of every seed, in ascending order.
func (t Tree) LoadSeeds() ([]TreeSeedStats, error) {
	snapshot, err := t.snapshot()
	if err != nil {
		return nil, err
	}
	data := snapshot.data

	type accumulator struct {
		count                int
		totalScore, relative float64
	}
	bySeed := map[int]*accumulator{}
	for _, c := range data.TestCases {
		a := bySeed[c.Seed]
		if a == nil {
			a = &accumulator{}
			bySeed[c.Seed] = a
		}
		a.count++
		a.totalScore += c.Score
		a.relative += relativeScore(data, c.Seed, c.Score)
	}

	seeds := make([]TreeSeedStats, 0, len(bySeed))
	for seed, a := range bySeed {
		seeds = append(seeds, TreeSeedStats{
			Seed:                 seed,
			Count:                a.count,
			AverageScore:         a.totalScore / float64(a.count),
			AverageRelativeScore: a.relative / float64(a.count),
			BestScore:            data.BestScores[seed],
		})
	}
	slices.SortFunc(seeds, func(a, b TreeSeedStats) int { return cmp.Compare(a.Seed, b.Seed) })
	return seeds, nil
}

// LoadSeedExecutions returns a seed's result in each execution that has it.
func (t Tree) LoadSeedExecutions(seed int, order domain.SeedRunSortOrder) ([]TreeSeedExecution, error) {
	snapshot, err := t.snapshot()
	if err != nil {
		return nil, err
	}
	data := snapshot.data

	runs := []domain.SeedRun{}
	latest := ""
	for _, execution := range snapshot.executions {
		// Seed ごとの一覧はスコアを比べるもの。
		if execution.OutputOnly {
			continue
		}
		found, err := t.TestCases.FindByID(execution.ID, seed)
		if err != nil {
			return nil, err
		}
		if found == nil {
			continue
		}
		runs = append(runs, domain.SeedRun{Execution: execution, TestCase: *found})
		latest = max(latest, execution.ID)
	}
	sorted, err := domain.SortSeedRuns(runs, order)
	if err != nil {
		return nil, err
	}

	// In score order the position no longer shows which run is the newest.
	scoreOrder := order == domain.SeedRunAbsoluteScoreAsc || order == domain.SeedRunAbsoluteScoreDesc
	result := make([]TreeSeedExecution, 0, len(sorted))
	for _, run := range sorted {
		result = append(result, TreeSeedExecution{
			Execution:     toSummary(run.Execution),
			TestCase:      toTreeTestCase(run.TestCase),
			RelativeScore: relativeScore(data, seed, run.TestCase.Score),
			IsLatest:      scoreOrder && run.Execution.ID == latest,
		})
	}
	return result, nil
}

func relativeScore(data TreeData, seed int, score float64) float64 {
	best, ok := data.BestScores[seed]
	return domain.RelativeScore(score, best, ok, data.Objective)
}

func toSummary(e domain.Execution) TreeExecutionSummary {
	return TreeExecutionSummary{
		ID:              e.ID,
		ShortTitle:      e.ShortTitle(),
		LongTitle:       e.LongTitle(),
		TitleWithHash:   e.TitleWithHash(),
		StartTimeMillis: e.StartTime.UnixMilli(),
		Comment:         e.Comment,
		TagName:         e.TagName,
		CommitHash:      e.CommitHash,
		OutputOnly:      e.OutputOnly,
		Problem:         e.Problem,
	}
}

func toTreeStats(s domain.ExecutionStats) TreeExecutionStats {
	return TreeExecutionStats{
		Execution:            toSummary(s.Execution),
		CaseCount:            s.CaseCount,
		ACCount:              s.ACCount,
		TotalScore:           s.TotalScore,
		AverageScore:         s.AverageScore,
		AverageRelativeScore: s.AverageRelativeScore,
		MaxExecutionTime:     s.MaxExecutionTime,
		WASeeds:              s.WASeeds,
	}
}

func toTreeTestCase(c domain.TestCase) TreeTestCase {
	return TreeTestCase{
		ExecutionID:   c.ExecutionID,
		Seed:          c.Seed,
		Score:         c.Score,
		ExecutionTime: c.ExecutionTime,
		ErrorMessage:  c.ErrorMessage,
		FoundOutput:   c.FoundOutput,
	}
}
