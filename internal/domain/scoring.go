package domain

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SeedScore is what score comparisons need from a case.
type SeedScore struct {
	Seed  int     `json:"seed"`
	Score float64 `json:"score"`
}

// BestScores returns the best score per seed. Scores of 0 or less are wrong
// answers and never count as best.
func BestScores(cases []SeedScore, objective Objective) map[int]float64 {
	best := map[int]float64{}
	for _, c := range cases {
		if c.Score <= 0 {
			continue
		}
		current, ok := best[c.Seed]
		if !ok || (objective == ObjectiveMax && c.Score > current) || (objective == ObjectiveMin && c.Score < current) {
			best[c.Seed] = c.Score
		}
	}
	return best
}

// RelativeScore returns the score as a percentage of the best; 0 when undefined.
func RelativeScore(score float64, best float64, hasBest bool, objective Objective) float64 {
	if score <= 0 || !hasBest || best <= 0 {
		return 0
	}
	if objective == ObjectiveMax {
		return score / best * 100
	}
	return best / score * 100
}

// CaseResult is what execution stats need from a case.
type CaseResult struct {
	ExecutionID   string
	Seed          int
	Score         float64
	ExecutionTime float64
}

// ExecutionStats aggregates the cases of one execution.
type ExecutionStats struct {
	Execution            Execution
	CaseCount            int
	ACCount              int
	TotalScore           float64
	AverageScore         float64
	AverageRelativeScore float64
	MaxExecutionTime     float64
	WASeeds              []int
}

// CalculateExecutionStats returns the stats of each execution, in order.
func CalculateExecutionStats(executions []Execution, cases []CaseResult, best map[int]float64, objective Objective) []ExecutionStats {
	byExecution := map[string][]CaseResult{}
	for _, c := range cases {
		byExecution[c.ExecutionID] = append(byExecution[c.ExecutionID], c)
	}

	stats := make([]ExecutionStats, 0, len(executions))
	for _, execution := range executions {
		s := ExecutionStats{Execution: execution, WASeeds: []int{}}
		totalRelative := 0.0
		for _, c := range byExecution[execution.ID] {
			s.CaseCount++
			s.TotalScore += c.Score
			s.MaxExecutionTime = max(s.MaxExecutionTime, c.ExecutionTime)
			if c.Score <= 0 {
				s.WASeeds = append(s.WASeeds, c.Seed)
				continue
			}
			if bestScore, ok := best[c.Seed]; ok {
				totalRelative += float64(RelativeScore(c.Score, bestScore, true, objective))
			} else {
				totalRelative += 100
			}
		}
		s.ACCount = s.CaseCount - len(s.WASeeds)
		if s.CaseCount > 0 {
			s.AverageScore = s.TotalScore / float64(s.CaseCount)
			s.AverageRelativeScore = totalRelative / float64(s.CaseCount)
		}
		stats = append(stats, s)
	}
	return stats
}

// RankedSubmission is one execution as a competitor in rankings.
type RankedSubmission struct {
	ID      string      `json:"id"`
	Comment string      `json:"comment"`
	Cases   []SeedScore `json:"cases"`
}

// FilterByComment keeps submissions matching the include and exclude substrings.
// A blank pattern does not restrict.
func FilterByComment(submissions []RankedSubmission, include, exclude string) []RankedSubmission {
	include, exclude = strings.TrimSpace(include), strings.TrimSpace(exclude)
	kept := []RankedSubmission{}
	for _, s := range submissions {
		if include != "" && !strings.Contains(s.Comment, include) {
			continue
		}
		if exclude != "" && strings.Contains(s.Comment, exclude) {
			continue
		}
		kept = append(kept, s)
	}
	return kept
}

// FlatCases concatenates the cases of all submissions.
func FlatCases(submissions []RankedSubmission) []SeedScore {
	cases := []SeedScore{}
	for _, s := range submissions {
		cases = append(cases, s.Cases...)
	}
	return cases
}

// CountBestAchievers counts, per seed, the cases that reach the best score.
func CountBestAchievers(submissions []RankedSubmission, best map[int]float64) map[int]int {
	counts := map[int]int{}
	for _, s := range submissions {
		for _, c := range s.Cases {
			if b, ok := best[c.Seed]; ok && c.Score == b && c.Score > 0 {
				counts[c.Seed]++
			}
		}
	}
	return counts
}

// RankSubmissions returns competition ranks (1, 2, 2, 4, ...) by the total of
// positive scores over the given seeds.
func RankSubmissions(submissions []RankedSubmission, seeds []int, objective Objective) map[string]int {
	type total struct {
		id    string
		score float64
	}
	included := map[int]bool{}
	for _, seed := range seeds {
		included[seed] = true
	}
	totals := make([]total, 0, len(submissions))
	for _, s := range submissions {
		t := total{id: s.ID}
		for _, c := range s.Cases {
			if included[c.Seed] && c.Score > 0 {
				t.score += c.Score
			}
		}
		totals = append(totals, t)
	}
	slices.SortStableFunc(totals, func(a, b total) int {
		if objective == ObjectiveMax {
			return cmp.Compare(b.score, a.score)
		}
		return cmp.Compare(a.score, b.score)
	})

	ranks := make(map[string]int, len(totals))
	rank := 1
	for i, t := range totals {
		if i > 0 && t.score != totals[i-1].score {
			rank = i + 1
		}
		ranks[t.id] = rank
	}
	return ranks
}

// SameSeedSets reports whether all the seed lists hold the same seeds.
func SameSeedSets(seedSets [][]int) bool {
	for i := 1; i < len(seedSets); i++ {
		a, b := slices.Sorted(slices.Values(seedSets[0])), slices.Sorted(slices.Values(seedSets[i]))
		if !slices.Equal(a, b) {
			return false
		}
	}
	return true
}

var stderrVariable = regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z_0-9]*)\s*=\s*(-?\d+(?:\.\d+)?)`)

const stderrScanLines = 100

// ParseStderrVariables extracts `$name = value` lines from the first and last
// 100 lines of stderr. Later lines override earlier ones.
func ParseStderrVariables(stderr string) map[string]float64 {
	lines := strings.Split(stderr, "\n")
	scanned := lines
	if len(lines) > 2*stderrScanLines {
		scanned = append(slices.Clone(lines[:stderrScanLines]), lines[len(lines)-stderrScanLines:]...)
	}
	variables := map[string]float64{}
	for _, line := range scanned {
		if match := stderrVariable.FindStringSubmatch(line); match != nil {
			value, err := strconv.ParseFloat(match[2], 64)
			if err == nil {
				variables[match[1]] = value
			}
		}
	}
	return variables
}

var nonSourceExtensions = []string{".txt", ".json", ".html", ".zip", ".gz", ".png", ".jpg", ".jpeg", ".gif", ".pdf"}

// SourceFiles keeps what counts as source code: not tools/, not dot-paths, not
// data or binary files. The likely entry point (main.*, preferring src/) comes
// first, so it is what a source view opens.
func SourceFiles(files []string) []string {
	kept := []string{}
	for _, file := range files {
		lower := strings.ToLower(file)
		dotted := slices.ContainsFunc(strings.Split(file, "/"), func(part string) bool { return strings.HasPrefix(part, ".") })
		data := slices.ContainsFunc(nonSourceExtensions, func(extension string) bool { return strings.HasSuffix(lower, extension) })
		if !strings.HasPrefix(file, "tools/") && !dotted && !data {
			kept = append(kept, file)
		}
	}
	rank := func(file string) int {
		base := path.Base(file)
		switch {
		case strings.HasPrefix(base, "main."):
			if strings.HasPrefix(file, "src/") {
				return 0
			}
			return 1
		case strings.HasPrefix(file, "src/"):
			return 2
		}
		return 3
	}
	slices.SortStableFunc(kept, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	return kept
}

// FirstLine returns the trimmed first line of a text.
func FirstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(line)
}
