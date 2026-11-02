package domain

// BestScores returns the best score per seed. Scores of 0 or less are wrong
// answers and never count as best.
func BestScores(cases []CaseResult, objective Objective) map[int]float64 {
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
			if c.ExecutionTime > s.MaxExecutionTime {
				s.MaxExecutionTime = c.ExecutionTime
			}
			if c.Score <= 0 {
				s.WASeeds = append(s.WASeeds, c.Seed)
				continue
			}
			bestScore, ok := best[c.Seed]
			switch {
			case !ok:
				totalRelative += 100
			case objective == ObjectiveMax:
				// float64() stops arm64 from fusing this into FMA, which would
				// round differently from WASM and from the other platforms.
				totalRelative += float64(c.Score / bestScore * 100)
			default:
				totalRelative += float64(bestScore / c.Score * 100)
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
