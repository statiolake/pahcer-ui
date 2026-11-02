// Package application holds the use cases. Everything external is reached
// through the ports below, implemented natively in Go and in TypeScript for
// the WASM build.
package application

import (
	"fmt"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type ExecutionRepository interface {
	// FindAll returns all executions, newest first.
	FindAll() ([]domain.Execution, error)
}

type PahcerConfigRepository interface {
	// FindNormal returns nil when pahcer_config.toml does not exist.
	FindNormal() (*domain.PahcerConfig, error)
}

type TestCaseSummaryQuery interface {
	FindByExecutionID(executionID string) ([]TreeTestCaseSummary, error)
}

// ResourceNotFoundError means a resource the use case requires does not exist.
type ResourceNotFoundError struct{ Resource string }

func (e *ResourceNotFoundError) Error() string {
	return fmt.Sprintf("%s が見つかりませんでした", e.Resource)
}

type TreeExecutionSummary struct {
	ID              string  `json:"id"`
	ShortTitle      string  `json:"shortTitle"`
	LongTitle       string  `json:"longTitle"`
	TitleWithHash   string  `json:"titleWithHash"`
	StartTimeMillis int64   `json:"startTimeMillis"`
	Comment         string  `json:"comment"`
	TagName         *string `json:"tagName"`
	CommitHash      string  `json:"commitHash,omitempty"`
}

type TreeTestCaseSummary struct {
	ExecutionID   string  `json:"executionId"`
	Seed          int     `json:"seed"`
	Score         float64 `json:"score"`
	ExecutionTime float64 `json:"executionTime"`
	ErrorMessage  string  `json:"errorMessage"`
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

// LoadTreeData prepares the data of the tree view.
type LoadTreeData struct {
	Executions ExecutionRepository
	Config     PahcerConfigRepository
	Summaries  TestCaseSummaryQuery
}

func (u LoadTreeData) Load() (TreeData, error) {
	executions, err := u.Executions.FindAll()
	if err != nil {
		return TreeData{}, err
	}
	config, err := u.Config.FindNormal()
	if err != nil {
		return TreeData{}, err
	}
	if config == nil {
		return TreeData{}, &ResourceNotFoundError{Resource: "pahcer 設定"}
	}

	summaries := []TreeTestCaseSummary{}
	results := []domain.CaseResult{}
	for _, execution := range executions {
		found, err := u.Summaries.FindByExecutionID(execution.ID)
		if err != nil {
			return TreeData{}, err
		}
		summaries = append(summaries, found...)
		for _, s := range found {
			results = append(results, domain.CaseResult{ExecutionID: s.ExecutionID, Seed: s.Seed, Score: s.Score, ExecutionTime: s.ExecutionTime})
		}
	}

	best := domain.BestScores(results, config.Objective)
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
		data.ExecutionStatsList = append(data.ExecutionStatsList, TreeExecutionStats{
			Execution:            toSummary(s.Execution),
			CaseCount:            s.CaseCount,
			ACCount:              s.ACCount,
			TotalScore:           s.TotalScore,
			AverageScore:         s.AverageScore,
			AverageRelativeScore: s.AverageRelativeScore,
			MaxExecutionTime:     s.MaxExecutionTime,
			WASeeds:              s.WASeeds,
		})
	}
	return data, nil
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
	}
}
