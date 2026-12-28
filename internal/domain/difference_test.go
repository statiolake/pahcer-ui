package domain

import "testing"

func TestCompareSeed(t *testing.T) {
	for _, test := range []struct {
		name        string
		score, base float64
		hasBase     bool
		objective   Objective
		want        SeedChange
	}{
		{"相手がない", 10, 0, false, ObjectiveMax, ChangeNone},
		{"最大化で増えた", 11, 10, true, ObjectiveMax, ChangeBetter},
		{"最大化で減った", 9, 10, true, ObjectiveMax, ChangeWorse},
		{"最小化で増えた", 11, 10, true, ObjectiveMin, ChangeWorse},
		{"最小化で減った", 9, 10, true, ObjectiveMin, ChangeBetter},
		{"同じ", 10, 10, true, ObjectiveMin, ChangeSame},
		{"最小化でも 0 は失敗", 0, 10, true, ObjectiveMin, ChangeFailed},
		{"失敗から復帰", 10, 0, true, ObjectiveMin, ChangeRecovered},
		{"どちらも失敗", 0, 0, true, ObjectiveMax, ChangeSame},
	} {
		if got := CompareSeed(test.score, test.base, test.hasBase, test.objective); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

func TestCompareRunsCountsCommonSeedsOnly(t *testing.T) {
	cases := []SeedScore{{0, 50}, {1, 100}, {2, 0}, {3, 1000}}
	base := map[int]float64{0: 100, 1: 50, 2: 80, 9: 1}
	best := map[int]float64{0: 100, 1: 100, 2: 80, 3: 1000}
	got := CompareRuns(cases, base, best, ObjectiveMax)
	want := RunDifference{CommonSeeds: 3, Better: 1, Worse: 1, Failed: 1, AverageScore: 50, BaseAverageScore: 230.0 / 3, AverageRelativeScore: 50, BaseAverageRelativeScore: 250.0 / 3}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
