// Package nativeadapter implements the application ports with the local OS.
package nativeadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type resultJSON struct {
	StartTime *string `json:"start_time"`
	Comment   *string `json:"comment"`
	TagName   *string `json:"tag_name"`
	Cases     []struct {
		Seed          *int     `json:"seed"`
		Score         *float64 `json:"score"`
		ExecutionTime *float64 `json:"execution_time"`
		ErrorMessage  *string  `json:"error_message"`
	} `json:"cases"`
}

func readResult(workspaceRoot, executionID string) (resultJSON, error) {
	path := filepath.Join(workspaceRoot, "pahcer", "json", "result_"+executionID+".json")
	content, err := os.ReadFile(path)
	if err != nil {
		return resultJSON{}, err
	}
	var result resultJSON
	if err := json.Unmarshal(content, &result); err != nil {
		return resultJSON{}, fmt.Errorf("%s: %w", path, err)
	}
	if result.StartTime == nil || result.Comment == nil {
		return resultJSON{}, fmt.Errorf("%s: start_time and comment are required", path)
	}
	return result, nil
}

// parseStartTime accepts pahcer's RFC 3339 and the local format the UI writes back.
func parseStartTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t.Local(), nil
	}
	return time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
}

// ExecutionRepository reads pahcer/json/result_*.json and the UI's metadata.
type ExecutionRepository struct{ WorkspaceRoot string }

func (r ExecutionRepository) FindAll() ([]domain.Execution, error) {
	entries, err := os.ReadDir(filepath.Join(r.WorkspaceRoot, "pahcer", "json"))
	if errors.Is(err, fs.ErrNotExist) {
		return []domain.Execution{}, nil
	}
	if err != nil {
		return nil, err
	}

	ids := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "result_") && strings.HasSuffix(name, ".json") {
			ids = append(ids, strings.TrimSuffix(strings.TrimPrefix(name, "result_"), ".json"))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))

	executions := make([]domain.Execution, 0, len(ids))
	for _, id := range ids {
		execution, err := r.find(id)
		if err != nil {
			return nil, err
		}
		executions = append(executions, execution)
	}
	return executions, nil
}

func (r ExecutionRepository) find(id string) (domain.Execution, error) {
	result, err := readResult(r.WorkspaceRoot, id)
	if err != nil {
		return domain.Execution{}, err
	}
	startTime, err := parseStartTime(*result.StartTime)
	if err != nil {
		return domain.Execution{}, fmt.Errorf("result %s: %w", id, err)
	}
	commitHash, err := r.commitHash(id)
	if err != nil {
		return domain.Execution{}, err
	}
	return domain.NewExecution(id, startTime, *result.Comment, result.TagName, commitHash)
}

// commitHash reads the current metadata file, then the legacy one.
func (r ExecutionRepository) commitHash(id string) (string, error) {
	dir := filepath.Join(r.WorkspaceRoot, ".pahcer-ui", "results", "result_"+id)
	for _, path := range []string{filepath.Join(dir, "meta", "execution.json"), filepath.Join(dir, "meta.json")} {
		content, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		var metadata struct {
			CommitHash string `json:"commitHash"`
		}
		if err := json.Unmarshal(content, &metadata); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		return metadata.CommitHash, nil
	}
	return "", nil
}

// TestCaseSummaryQuery reads the cases of result_*.json.
type TestCaseSummaryQuery struct{ WorkspaceRoot string }

func (q TestCaseSummaryQuery) FindByExecutionID(id string) ([]application.TreeTestCaseSummary, error) {
	result, err := readResult(q.WorkspaceRoot, id)
	if errors.Is(err, fs.ErrNotExist) {
		return []application.TreeTestCaseSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	summaries := make([]application.TreeTestCaseSummary, 0, len(result.Cases))
	for _, c := range result.Cases {
		if c.Seed == nil || c.Score == nil || c.ExecutionTime == nil || c.ErrorMessage == nil {
			return nil, fmt.Errorf("result %s: case is missing required fields", id)
		}
		summaries = append(summaries, application.TreeTestCaseSummary{
			ExecutionID:   id,
			Seed:          *c.Seed,
			Score:         *c.Score,
			ExecutionTime: *c.ExecutionTime,
			ErrorMessage:  *c.ErrorMessage,
		})
	}
	return summaries, nil
}

var objectivePattern = regexp.MustCompile(`(?i)objective\s*=\s*['"](max|min)['"]`)

// PahcerConfigRepository reads pahcer_config.toml.
type PahcerConfigRepository struct{ WorkspaceRoot string }

func (r PahcerConfigRepository) FindNormal() (*domain.PahcerConfig, error) {
	path := filepath.Join(r.WorkspaceRoot, "pahcer_config.toml")
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	match := objectivePattern.FindSubmatch(content)
	if match == nil {
		return nil, fmt.Errorf("invalid pahcer config %s: objective is missing", path)
	}
	return &domain.PahcerConfig{Objective: domain.Objective(strings.ToLower(string(match[1])))}, nil
}
