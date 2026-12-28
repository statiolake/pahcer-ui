package domain

import (
	"encoding/binary"
	"slices"
)

// SeedChange は、ある seed の結果が比べる相手からどう変わったかを表す。
type SeedChange string

const (
	// ChangeNone は、相手に同じ seed がなく比べられないことを表す。
	ChangeNone   SeedChange = "none"
	ChangeBetter SeedChange = "better"
	ChangeWorse  SeedChange = "worse"
	ChangeSame   SeedChange = "same"
	// ChangeFailed は、相手では通っていた seed が失敗したことを表す。
	ChangeFailed SeedChange = "failed"
	// ChangeRecovered は、相手では失敗していた seed が通ったことを表す。
	ChangeRecovered SeedChange = "recovered"
)

// CompareSeed は 1 つの seed のスコアを比べる。0 以下のスコアは失敗なので、
// スコアの大小としては比べない。
func CompareSeed(score, base float64, hasBase bool, objective Objective) SeedChange {
	switch {
	case !hasBase:
		return ChangeNone
	case score <= 0 && base <= 0, score == base:
		return ChangeSame
	case score <= 0:
		return ChangeFailed
	case base <= 0:
		return ChangeRecovered
	case (score > base) == (objective == ObjectiveMax):
		return ChangeBetter
	}
	return ChangeWorse
}

// RunDifference は 2 つの実行の差の集計。両方にある seed だけを数えるので、
// seed の範囲が違う実行どうしでも、合計や平均の意味が変わらない。
type RunDifference struct {
	CommonSeeds int `json:"commonSeeds"`
	// Better と Worse には、失敗からの復帰と新しい失敗をそれぞれ含まない。
	Better    int `json:"better"`
	Worse     int `json:"worse"`
	Same      int `json:"same"`
	Failed    int `json:"failed"`
	Recovered int `json:"recovered"`
	// 以下は両方にある seed での平均。
	AverageScore             float64 `json:"averageScore"`
	BaseAverageScore         float64 `json:"baseAverageScore"`
	AverageRelativeScore     float64 `json:"averageRelativeScore"`
	BaseAverageRelativeScore float64 `json:"baseAverageRelativeScore"`
}

// CompareRuns は cases を base と比べる。best は seed ごとの最良スコア。
func CompareRuns(cases []SeedScore, base map[int]float64, best map[int]float64, objective Objective) RunDifference {
	difference := RunDifference{}
	for _, c := range cases {
		baseScore, hasBase := base[c.Seed]
		switch CompareSeed(c.Score, baseScore, hasBase, objective) {
		case ChangeNone:
			continue
		case ChangeBetter:
			difference.Better++
		case ChangeWorse:
			difference.Worse++
		case ChangeSame:
			difference.Same++
		case ChangeFailed:
			difference.Failed++
		case ChangeRecovered:
			difference.Recovered++
		}
		bestScore, hasBest := best[c.Seed]
		difference.CommonSeeds++
		difference.AverageScore += c.Score
		difference.BaseAverageScore += baseScore
		difference.AverageRelativeScore += RelativeScore(c.Score, bestScore, hasBest, objective)
		difference.BaseAverageRelativeScore += RelativeScore(baseScore, bestScore, hasBest, objective)
	}
	if difference.CommonSeeds > 0 {
		count := float64(difference.CommonSeeds)
		difference.AverageScore /= count
		difference.BaseAverageScore /= count
		difference.AverageRelativeScore /= count
		difference.BaseAverageRelativeScore /= count
	}
	return difference
}

// ScoresBySeed は seed からスコアを引けるようにする。
func ScoresBySeed(cases []SeedScore) map[int]float64 {
	scores := make(map[int]float64, len(cases))
	for _, c := range cases {
		scores[c.Seed] = c.Score
	}
	return scores
}

// SeedSetKey は、同じ seed の集まりなら等しくなる文字列を返す。順は問わない。
func SeedSetKey(cases []SeedScore) string {
	seeds := make([]int, 0, len(cases))
	for _, c := range cases {
		seeds = append(seeds, c.Seed)
	}
	slices.Sort(seeds)
	key := make([]byte, 0, 4*len(seeds))
	for _, seed := range slices.Compact(seeds) {
		key = binary.AppendVarint(key, int64(seed))
	}
	return string(key)
}

// HaveCommonSeed は共通の seed があるかを返す。
func HaveCommonSeed(a, b []SeedScore) bool {
	seeds := make(map[int]bool, len(a))
	for _, c := range a {
		seeds[c.Seed] = true
	}
	return slices.ContainsFunc(b, func(c SeedScore) bool { return seeds[c.Seed] })
}
