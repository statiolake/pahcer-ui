package application

import (
	"errors"
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type fakeExecutions []domain.Execution

func (f fakeExecutions) FindAll() ([]domain.Execution, error) { return f, nil }

type fakeConfig struct{ config *domain.PahcerConfig }

func (f fakeConfig) FindNormal() (*domain.PahcerConfig, error) { return f.config, nil }

type fakeSummaries map[string][]TreeTestCaseSummary

func (f fakeSummaries) FindByExecutionID(id string) ([]TreeTestCaseSummary, error) {
	return f[id], nil
}

func TestLoadBuildsTreeData(t *testing.T) {
	first, _ := domain.NewExecution("a", time.Date(2026, 1, 1, 1, 1, 1, 0, time.UTC), "base", nil, "abcdef123")
	second, _ := domain.NewExecution("b", time.Date(2026, 1, 2, 2, 2, 2, 0, time.UTC), "next", nil, "")
	useCase := LoadTreeData{
		Executions: fakeExecutions{first, second},
		Config:     fakeConfig{&domain.PahcerConfig{Objective: domain.ObjectiveMax}},
		Summaries: fakeSummaries{
			"a": {{ExecutionID: "a", Seed: 0, Score: 10}, {ExecutionID: "a", Seed: 1, Score: 0}},
			"b": {{ExecutionID: "b", Seed: 0, Score: 20}, {ExecutionID: "b", Seed: 1, Score: 5}},
		},
	}

	data, err := useCase.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := data.Executions[0].TitleWithHash; got != "01/01 01:01@abcdef1" {
		t.Errorf("TitleWithHash = %q", got)
	}
	if data.BestScores[0] != 20 || data.BestScores[1] != 5 {
		t.Errorf("BestScores = %v", data.BestScores)
	}
	stats := data.ExecutionStatsList[0]
	if len(stats.WASeeds) != 1 || stats.WASeeds[0] != 1 {
		t.Errorf("WASeeds = %v", stats.WASeeds)
	}
	if stats.AverageRelativeScore != 25 {
		t.Errorf("AverageRelativeScore = %v", stats.AverageRelativeScore)
	}
}

func TestLoadFailsWithoutConfig(t *testing.T) {
	_, err := LoadTreeData{Executions: fakeExecutions{}, Config: fakeConfig{}, Summaries: fakeSummaries{}}.Load()
	var notFound *ResourceNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v", err)
	}
}
