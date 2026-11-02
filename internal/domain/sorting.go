package domain

import (
	"cmp"
	"fmt"
	"slices"
)

// CaseSortOrder orders the cases inside an execution.
type CaseSortOrder string

const (
	CaseSeedAsc           CaseSortOrder = "seedAsc"
	CaseSeedDesc          CaseSortOrder = "seedDesc"
	CaseRelativeScoreAsc  CaseSortOrder = "relativeScoreAsc"
	CaseRelativeScoreDesc CaseSortOrder = "relativeScoreDesc"
	CaseAbsoluteScoreAsc  CaseSortOrder = "absoluteScoreAsc"
	CaseAbsoluteScoreDesc CaseSortOrder = "absoluteScoreDesc"
)

// SortCases returns the cases in the given order; ties keep their order.
func SortCases(cases []TestCase, order CaseSortOrder, relativeScores map[int]float64) ([]TestCase, error) {
	var compare func(a, b TestCase) int
	switch order {
	case CaseSeedAsc:
		compare = func(a, b TestCase) int { return cmp.Compare(a.Seed, b.Seed) }
	case CaseSeedDesc:
		compare = func(a, b TestCase) int { return cmp.Compare(b.Seed, a.Seed) }
	case CaseRelativeScoreAsc:
		compare = func(a, b TestCase) int { return cmp.Compare(relativeScores[a.Seed], relativeScores[b.Seed]) }
	case CaseRelativeScoreDesc:
		compare = func(a, b TestCase) int { return cmp.Compare(relativeScores[b.Seed], relativeScores[a.Seed]) }
	case CaseAbsoluteScoreAsc:
		compare = func(a, b TestCase) int { return cmp.Compare(a.Score, b.Score) }
	case CaseAbsoluteScoreDesc:
		compare = func(a, b TestCase) int { return cmp.Compare(b.Score, a.Score) }
	default:
		return nil, fmt.Errorf("unknown case sort order: %q", order)
	}
	sorted := slices.Clone(cases)
	slices.SortStableFunc(sorted, compare)
	return sorted, nil
}

// SeedRunSortOrder orders the runs of one seed.
type SeedRunSortOrder string

const (
	SeedRunExecutionAsc      SeedRunSortOrder = "executionAsc"
	SeedRunExecutionDesc     SeedRunSortOrder = "executionDesc"
	SeedRunAbsoluteScoreAsc  SeedRunSortOrder = "absoluteScoreAsc"
	SeedRunAbsoluteScoreDesc SeedRunSortOrder = "absoluteScoreDesc"
)

// SeedRun is one seed's result in one execution.
type SeedRun struct {
	Execution Execution
	TestCase  TestCase
}

// SortSeedRuns returns the runs in the given order; ties keep their order.
func SortSeedRuns(runs []SeedRun, order SeedRunSortOrder) ([]SeedRun, error) {
	var compare func(a, b SeedRun) int
	switch order {
	case SeedRunExecutionAsc:
		compare = func(a, b SeedRun) int { return cmp.Compare(a.Execution.ID, b.Execution.ID) }
	case SeedRunExecutionDesc:
		compare = func(a, b SeedRun) int { return cmp.Compare(b.Execution.ID, a.Execution.ID) }
	case SeedRunAbsoluteScoreAsc:
		compare = func(a, b SeedRun) int { return cmp.Compare(a.TestCase.Score, b.TestCase.Score) }
	case SeedRunAbsoluteScoreDesc:
		compare = func(a, b SeedRun) int { return cmp.Compare(b.TestCase.Score, a.TestCase.Score) }
	default:
		return nil, fmt.Errorf("unknown seed run sort order: %q", order)
	}
	sorted := slices.Clone(runs)
	slices.SortStableFunc(sorted, compare)
	return sorted, nil
}
