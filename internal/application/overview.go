package application

import (
	"cmp"
	"slices"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// OverviewDifference は、ある実行を base の実行と比べた結果。
type OverviewDifference struct {
	Base TreeExecutionSummary `json:"base"`
	domain.RunDifference
}

// OverviewRun は一覧の 1 行。
type OverviewRun struct {
	TreeExecutionStats
	// FirstSeed と LastSeed は走らせた seed の最小と最大。
	FirstSeed int `json:"firstSeed"`
	LastSeed  int `json:"lastSeed"`
	// IsBest は、同じ seed で走らせた 2 つ以上の実行の中で、相対スコアの平均が
	// 最も高いことを表す。
	IsBest bool `json:"isBest"`
	// VersusPrevious は 1 つ前の実行との差。比べる相手がなければ nil。
	VersusPrevious *OverviewDifference `json:"versusPrevious"`
}

// OverviewData は、実行の一覧と、それぞれが前よりどうなったか。
type OverviewData struct {
	ProblemName string           `json:"problemName"`
	Objective   domain.Objective `json:"objective"`
	// StartSeed と EndSeed は、設定で走らせる範囲 [StartSeed, EndSeed)。
	StartSeed int `json:"startSeed"`
	EndSeed   int `json:"endSeed"`
	// Runs は新しい順。
	Runs []OverviewRun `json:"runs"`
}

// RunDetailSeed は 1 つの seed の結果と、比べる相手からの変化。
type RunDetailSeed struct {
	Seed          int               `json:"seed"`
	Score         float64           `json:"score"`
	RelativeScore float64           `json:"relativeScore"`
	ExecutionTime float64           `json:"executionTime"`
	ErrorMessage  string            `json:"errorMessage"`
	FoundOutput   bool              `json:"foundOutput"`
	Change        domain.SeedChange `json:"change"`
	// BaseScore と BaseRelativeScore は Change が none のとき意味を持たない。
	BaseScore         float64 `json:"baseScore"`
	BaseRelativeScore float64 `json:"baseRelativeScore"`
}

// RunDetail は 1 つの実行を、前の実行と最良の実行に比べたもの。
type RunDetail struct {
	Run OverviewRun `json:"run"`
	// VersusBest は、同じ seed で走らせたほかの実行のうち最良のものとの差。
	VersusBest *OverviewDifference `json:"versusBest"`
	// Base は Seeds の変化が何と比べたものか。相手がなければ nil。
	Base  *OverviewDifference `json:"base"`
	Seeds []RunDetailSeed     `json:"seeds"`
}

// RunBase は、詳細で seed ごとの変化を何と比べるか。空か実行の ID でもよい。
const (
	RunBasePrevious = "previous"
	RunBaseBest     = "best"
)

// Overview は、実行を互いに比べて見せるためのユースケース。
type Overview struct{ Tree Tree }

type overviewIndex struct {
	data   TreeData
	config domain.PahcerConfig
	scores map[string][]domain.SeedScore
	// seedSets は、同じ seed の集まりを走らせた実行どうしで等しい文字列。
	seedSets map[string]string
}

func (o Overview) index() (overviewIndex, error) {
	config, err := requireConfig(o.Tree.Config)
	if err != nil {
		return overviewIndex{}, err
	}
	data, err := o.Tree.Load()
	if err != nil {
		return overviewIndex{}, err
	}
	index := overviewIndex{data: data, config: config, scores: map[string][]domain.SeedScore{}, seedSets: map[string]string{}}
	for _, c := range data.TestCases {
		index.scores[c.ExecutionID] = append(index.scores[c.ExecutionID], domain.SeedScore{Seed: c.Seed, Score: c.Score})
	}
	for id, scores := range index.scores {
		index.seedSets[id] = domain.SeedSetKey(scores)
	}
	return index, nil
}

// previous は、比べる相手とする 1 つ前の実行を返す。seed の集まりが同じ実行を
// 優先し、なければ共通の seed がある最も新しいものにする。いつもの範囲の実行の
// 合間に数ケースだけ試しても、次の比較が数ケースになってしまわない。
func (x overviewIndex) previous(at int) *TreeExecutionStats {
	list := x.data.ExecutionStatsList
	id := list[at].Execution.ID
	var overlapping *TreeExecutionStats
	for i := at + 1; i < len(list); i++ {
		candidate := &list[i]
		if candidate.Execution.OutputOnly {
			continue
		}
		if x.seedSets[candidate.Execution.ID] == x.seedSets[id] {
			return candidate
		}
		if overlapping == nil && domain.HaveCommonSeed(x.scores[id], x.scores[candidate.Execution.ID]) {
			overlapping = candidate
		}
	}
	return overlapping
}

// best は同じ seed で走らせた実行のうち最良のものを返す。同点なら古いほう。
// except の実行は除く。
func (x overviewIndex) best(seedSet, except string) *TreeExecutionStats {
	var best *TreeExecutionStats
	for i := range x.data.ExecutionStatsList {
		candidate := &x.data.ExecutionStatsList[i]
		id := candidate.Execution.ID
		if candidate.Execution.OutputOnly || id == except || x.seedSets[id] != seedSet {
			continue
		}
		if best == nil || candidate.AverageRelativeScore >= best.AverageRelativeScore {
			best = candidate
		}
	}
	return best
}

func (x overviewIndex) difference(id string, base *TreeExecutionStats) *OverviewDifference {
	if base == nil {
		return nil
	}
	difference := domain.CompareRuns(x.scores[id], domain.ScoresBySeed(x.scores[base.Execution.ID]), x.data.BestScores, x.data.Objective)
	if difference.CommonSeeds == 0 {
		return nil
	}
	return &OverviewDifference{Base: base.Execution, RunDifference: difference}
}

func (x overviewIndex) run(at int) OverviewRun {
	stats := x.data.ExecutionStatsList[at]
	id := stats.Execution.ID
	run := OverviewRun{TreeExecutionStats: stats}
	for i, s := range x.scores[id] {
		if i == 0 || s.Seed < run.FirstSeed {
			run.FirstSeed = s.Seed
		}
		run.LastSeed = max(run.LastSeed, s.Seed)
	}
	if !stats.Execution.OutputOnly {
		run.VersusPrevious = x.difference(id, x.previous(at))
	}
	return run
}

// Load は実行の一覧を返す。
func (o Overview) Load() (OverviewData, error) {
	x, err := o.index()
	if err != nil {
		return OverviewData{}, err
	}
	result := OverviewData{
		ProblemName: x.config.ProblemName,
		Objective:   x.config.Objective,
		StartSeed:   x.config.StartSeed,
		EndSeed:     x.config.EndSeed,
		Runs:        make([]OverviewRun, 0, len(x.data.ExecutionStatsList)),
	}
	sizes := map[string]int{}
	for i, stats := range x.data.ExecutionStatsList {
		result.Runs = append(result.Runs, x.run(i))
		if !stats.Execution.OutputOnly {
			sizes[x.seedSets[stats.Execution.ID]]++
		}
	}
	for seedSet, size := range sizes {
		if size < 2 {
			continue
		}
		best := x.best(seedSet, "").Execution.ID
		at := slices.IndexFunc(result.Runs, func(r OverviewRun) bool { return r.Execution.ID == best })
		result.Runs[at].IsBest = true
	}
	return result, nil
}

// LoadRun は 1 つの実行の詳細を返す。実行がなければ nil。base は
// RunBasePrevious、RunBaseBest、または比べる実行の ID。
func (o Overview) LoadRun(id, base string) (*RunDetail, error) {
	x, err := o.index()
	if err != nil {
		return nil, err
	}
	list := x.data.ExecutionStatsList
	find := func(id string) int {
		return slices.IndexFunc(list, func(s TreeExecutionStats) bool { return s.Execution.ID == id })
	}
	at := find(id)
	if at < 0 {
		return nil, nil
	}
	cases, err := o.Tree.TestCases.FindByExecutionID(id)
	if err != nil {
		return nil, err
	}

	detail := RunDetail{Run: x.run(at), Seeds: make([]RunDetailSeed, 0, len(cases))}
	if !list[at].Execution.OutputOnly {
		seedSet := x.seedSets[id]
		others := x.best(seedSet, id)
		detail.VersusBest = x.difference(id, others)
		detail.Run.IsBest = others != nil && x.best(seedSet, "").Execution.ID == id
		switch base {
		case RunBasePrevious:
			detail.Base = detail.Run.VersusPrevious
		case RunBaseBest:
			detail.Base = detail.VersusBest
		default:
			if chosen := find(base); chosen >= 0 {
				detail.Base = x.difference(id, &list[chosen])
			}
		}
	}

	baseScores := map[int]float64{}
	if detail.Base != nil {
		baseScores = domain.ScoresBySeed(x.scores[detail.Base.Base.ID])
	}
	for _, c := range cases {
		baseScore, hasBase := baseScores[c.Seed]
		detail.Seeds = append(detail.Seeds, RunDetailSeed{
			Seed:              c.Seed,
			Score:             c.Score,
			RelativeScore:     relativeScore(x.data, c.Seed, c.Score),
			ExecutionTime:     c.ExecutionTime,
			ErrorMessage:      c.ErrorMessage,
			FoundOutput:       c.FoundOutput,
			Change:            domain.CompareSeed(c.Score, baseScore, hasBase, x.data.Objective),
			BaseScore:         baseScore,
			BaseRelativeScore: relativeScore(x.data, c.Seed, baseScore),
		})
	}
	slices.SortFunc(detail.Seeds, func(a, b RunDetailSeed) int { return cmp.Compare(a.Seed, b.Seed) })
	return &detail, nil
}

// RunBaseline は、これから走らせる seed の範囲を何と比べるか。走っている間、
// 終わったケースから順に前の実行と比べるのに使う。
type RunBaseline struct {
	// Previous は 1 つ前の実行。なければ nil。
	Previous   *TreeExecutionSummary
	Scores     map[int]float64
	BestScores map[int]float64
	Objective  domain.Objective
}

// Baseline は [startSeed, endSeed) を走らせるときの比べる相手を返す。
func (o Overview) Baseline(startSeed, endSeed int) (RunBaseline, error) {
	x, err := o.index()
	if err != nil {
		return RunBaseline{}, err
	}
	baseline := RunBaseline{Scores: map[int]float64{}, BestScores: x.data.BestScores, Objective: x.data.Objective}
	// まだない実行を先頭に置けば、一覧と同じ選び方になる。
	const upcoming = ""
	for seed := startSeed; seed < endSeed; seed++ {
		x.scores[upcoming] = append(x.scores[upcoming], domain.SeedScore{Seed: seed})
	}
	x.seedSets[upcoming] = domain.SeedSetKey(x.scores[upcoming])
	x.data.ExecutionStatsList = slices.Insert(x.data.ExecutionStatsList, 0, TreeExecutionStats{})
	if previous := x.previous(0); previous != nil {
		baseline.Previous = &previous.Execution
		baseline.Scores = domain.ScoresBySeed(x.scores[previous.Execution.ID])
	}
	return baseline, nil
}
