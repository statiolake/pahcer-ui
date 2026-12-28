package domain

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestExecutionTitles(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	e, err := NewExecution("id", start, "", nil, "abcdef123")
	if err != nil {
		t.Fatal(err)
	}
	if e.ShortTitle() != "01/02 03:04" || e.LongTitle() != "2026/01/02 03:04:05" || e.TitleWithHash() != "01/02 03:04@abcdef1" {
		t.Errorf("titles: %s, %s, %s", e.ShortTitle(), e.LongTitle(), e.TitleWithHash())
	}
	e.CommitHash = ""
	if e.TitleWithHash() != "01/02 03:04" {
		t.Errorf("no hash: %s", e.TitleWithHash())
	}
	if _, err := NewExecution(" ", start, "", nil, ""); err == nil {
		t.Error("blank id accepted")
	}
}

func TestPahcerConfigValidatesSeedRange(t *testing.T) {
	if _, err := NewPahcerConfig("p", -1, 0, ObjectiveMax); err == nil {
		t.Error("negative start accepted")
	}
	config, err := NewPahcerConfig("p", 0, 10, ObjectiveMax)
	if err != nil {
		t.Fatal(err)
	}
	start, end := 5, 7
	narrowed, err := config.WithSeedRange(&start, &end)
	if err != nil || narrowed.StartSeed != 5 || narrowed.EndSeed != 7 {
		t.Errorf("narrowed = %+v, %v", narrowed, err)
	}
	high := 20
	if _, err := config.WithSeedRange(&high, nil); err == nil {
		t.Error("start past the config's end accepted")
	}
}

func TestBestScoresIgnoreWrongAnswers(t *testing.T) {
	cases := []SeedScore{{Seed: 0, Score: 10}, {Seed: 0, Score: 20}, {Seed: 1, Score: 0}, {Seed: 2, Score: 5}, {Seed: 2, Score: 3}}
	if got := BestScores(cases, ObjectiveMax); !maps.Equal(got, map[int]float64{0: 20, 2: 5}) {
		t.Errorf("max: %v", got)
	}
	if got := BestScores(cases, ObjectiveMin); !maps.Equal(got, map[int]float64{0: 10, 2: 3}) {
		t.Errorf("min: %v", got)
	}
}

func TestRelativeScore(t *testing.T) {
	tests := []struct {
		score, best float64
		hasBest     bool
		objective   Objective
		want        float64
	}{
		{5, 10, true, ObjectiveMax, 50},
		{20, 10, true, ObjectiveMin, 50},
		{0, 10, true, ObjectiveMax, 0},
		{5, 0, false, ObjectiveMax, 0},
	}
	for _, test := range tests {
		if got := RelativeScore(test.score, test.best, test.hasBest, test.objective); got != test.want {
			t.Errorf("%+v: %v", test, got)
		}
	}
}

func TestCalculateExecutionStats(t *testing.T) {
	executions := []Execution{{ID: "a"}, {ID: "empty"}}
	cases := []CaseResult{{"a", 0, 10, 1}, {"a", 1, 0, 2}, {"b", 0, 20, 9}}
	stats := CalculateExecutionStats(executions, cases, map[int]float64{0: 20}, ObjectiveMax)
	a := stats[0]
	if a.CaseCount != 2 || a.ACCount != 1 || a.TotalScore != 10 || a.AverageScore != 5 || a.AverageRelativeScore != 25 || a.MaxExecutionTime != 2 || !slices.Equal(a.WASeeds, []int{1}) {
		t.Errorf("a = %+v", a)
	}
	if empty := stats[1]; empty.CaseCount != 0 || empty.AverageScore != 0 || empty.WASeeds == nil {
		t.Errorf("empty = %+v", empty)
	}
}

func TestFilterByCommentAndAchievers(t *testing.T) {
	pool := []RankedSubmission{
		{ID: "a", Comment: "good run", Cases: []SeedScore{{Seed: 0, Score: 10}}},
		{ID: "b", Comment: "bad run", Cases: []SeedScore{{Seed: 0, Score: 10}}},
		{ID: "c", Comment: "good bad", Cases: []SeedScore{{Seed: 0, Score: 5}}},
	}
	kept := FilterByComment(pool, " good ", "bad")
	if len(kept) != 1 || kept[0].ID != "a" {
		t.Errorf("kept = %+v", kept)
	}
	if got := len(FilterByComment(pool, "", "")); got != 3 {
		t.Errorf("blank patterns kept %d", got)
	}
	if got := CountBestAchievers(pool, map[int]float64{0: 10}); got[0] != 2 {
		t.Errorf("achievers = %v", got)
	}
}

func TestRankSubmissions(t *testing.T) {
	pool := []RankedSubmission{
		{ID: "a", Cases: []SeedScore{{Seed: 0, Score: 10}, {Seed: 1, Score: 100}}},
		{ID: "b", Cases: []SeedScore{{Seed: 0, Score: 20}, {Seed: 1, Score: 0}}},
		{ID: "c", Cases: []SeedScore{{Seed: 0, Score: 20}}},
		{ID: "d", Cases: []SeedScore{{Seed: 0, Score: 5}}},
	}
	want := map[string]int{"a": 3, "b": 1, "c": 1, "d": 4}
	if got := RankSubmissions(pool, []int{0}, ObjectiveMax); !maps.Equal(got, want) {
		t.Errorf("max = %v", got)
	}
	want = map[string]int{"d": 1, "a": 2, "b": 3, "c": 3}
	if got := RankSubmissions(pool, []int{0}, ObjectiveMin); !maps.Equal(got, want) {
		t.Errorf("min = %v", got)
	}
}

func TestSameSeedSets(t *testing.T) {
	if !SameSeedSets(nil) || !SameSeedSets([][]int{{1, 2}, {2, 1}}) || SameSeedSets([][]int{{1}, {2}}) {
		t.Error("SameSeedSets is wrong")
	}
}

func TestParseStderrVariables(t *testing.T) {
	got := ParseStderrVariables(Excerpt{Head: "noise\n$a = 1\n$b=-2.5 trailing\n$a = 3\n"})
	if !maps.Equal(got, map[string]float64{"a": 3, "b": -2.5}) {
		t.Errorf("got %v", got)
	}

	lines := make([]string, 500)
	lines[0], lines[250], lines[499] = "$first = 1", "$middle = 2", "$last = 3"
	got = ParseStderrVariables(Excerpt{Head: strings.Join(lines, "\n")})
	if !maps.Equal(got, map[string]float64{"first": 1, "last": 3}) {
		t.Errorf("long: %v", got)
	}
}

func TestParseStderrVariablesOfCutExcerpt(t *testing.T) {
	// 切れ目の数は途中で終わっているので読まない。先頭と末尾の 100 行だけを見る。
	middle := strings.Repeat("noise\n", 200)
	e := NewCutExcerpt("$head = 1\n"+middle+"$far = 2\n$cut = 12.", "5\n$early = 3\n"+middle+"$tail = 4\n$head = 9\n", 1<<40)
	if got := ParseStderrVariables(e); !maps.Equal(got, map[string]float64{"head": 9, "tail": 4}) {
		t.Errorf("got %v", got)
	}
	e = NewCutExcerpt("$a = 1 $b\n$cut = 12.", "5 $c = 3", 1<<40)
	if got := ParseStderrVariables(e); !maps.Equal(got, map[string]float64{"a": 1, "c": 3}) {
		t.Errorf("one line: %v", got)
	}
}

func TestCutExcerptKeepsWholeCharacters(t *testing.T) {
	const text = "あいう"
	for cut := 0; cut <= 3; cut++ {
		e := NewCutExcerpt(text[:3+cut], text[3+cut:], int64(len(text)))
		if !utf8.ValidString(e.Head) || !utf8.ValidString(e.Tail) || len(e.Head)+len(e.Tail)+int(e.OmittedBytes) != len(text) {
			t.Errorf("cut %d: %+v", cut, e)
		}
	}
	// 文字の途中でなければ、元から壊れているバイトも 3 バイトまでしか削らない。
	if e := NewCutExcerpt("a\xff\xff\xff\xff", "", 100); e.Head != "a\xff" {
		t.Errorf("got %q", e.Head)
	}
}

func TestSourceFiles(t *testing.T) {
	got := SourceFiles([]string{"Cargo.lock", "src/lib.rs", "src/main.rs", "tools/x.rs", ".git/a", "sub/.hidden.rs", "a.TXT", "b.json", "c.html", "d.zip"})
	if !slices.Equal(got, []string{"src/main.rs", "src/lib.rs", "Cargo.lock"}) {
		t.Errorf("got %v", got)
	}
}

func TestFirstLine(t *testing.T) {
	if got := FirstLine(" 1 2 \nrest"); got != "1 2" {
		t.Errorf("got %q", got)
	}
	if got := FirstLine(""); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestSortCases(t *testing.T) {
	cases := []TestCase{{Seed: 2, Score: 1}, {Seed: 1, Score: 3}, {Seed: 3, Score: 2}}
	relative := map[int]float64{1: 50, 2: 90, 3: 10}
	tests := map[CaseSortOrder][]int{
		CaseSeedAsc:           {1, 2, 3},
		CaseSeedDesc:          {3, 2, 1},
		CaseRelativeScoreAsc:  {3, 1, 2},
		CaseRelativeScoreDesc: {2, 1, 3},
		CaseAbsoluteScoreAsc:  {2, 3, 1},
		CaseAbsoluteScoreDesc: {1, 3, 2},
	}
	for order, want := range tests {
		sorted, err := SortCases(cases, order, relative)
		if err != nil {
			t.Fatal(err)
		}
		got := []int{}
		for _, c := range sorted {
			got = append(got, c.Seed)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", order, got, want)
		}
	}
	if _, err := SortCases(cases, "nope", nil); err == nil {
		t.Error("unknown order accepted")
	}
	if cases[0].Seed != 2 {
		t.Error("input was mutated")
	}
}
