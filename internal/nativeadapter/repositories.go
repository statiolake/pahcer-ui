// Package nativeadapter implements the application ports with the local OS.
package nativeadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

type resultCase struct {
	Seed          *int     `json:"seed"`
	Score         *float64 `json:"score"`
	ExecutionTime *float64 `json:"execution_time"`
	ErrorMessage  *string  `json:"error_message"`
}

type resultJSON struct {
	StartTime *string      `json:"start_time"`
	Comment   *string      `json:"comment"`
	TagName   *string      `json:"tag_name"`
	Cases     []resultCase `json:"cases"`
}

func resultPath(root, executionID string) string {
	return filepath.Join(root, "pahcer", "json", "result_"+executionID+".json")
}

func resultDir(root, executionID string) string {
	return filepath.Join(root, ".pahcer-ui", "results", "result_"+executionID)
}

func readResult(root, executionID string) (resultJSON, error) {
	path := resultPath(root, executionID)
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
	for _, c := range result.Cases {
		if c.Seed == nil || c.Score == nil || c.ExecutionTime == nil || c.ErrorMessage == nil {
			return resultJSON{}, fmt.Errorf("%s: a case is missing required fields", path)
		}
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

func writeJSON(path string, value any) error {
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

// ExecutionRepository reads pahcer/json/result_*.json and the UI's metadata.
type ExecutionRepository struct{ Root string }

func (r ExecutionRepository) FindByID(id string) (*domain.Execution, error) {
	result, err := readResult(r.Root, id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	startTime, err := parseStartTime(*result.StartTime)
	if err != nil {
		return nil, fmt.Errorf("result %s: %w", id, err)
	}
	commitHash, err := r.commitHash(id)
	if err != nil {
		return nil, err
	}
	execution, err := domain.NewExecution(id, startTime, *result.Comment, result.TagName, commitHash)
	if err != nil {
		return nil, err
	}
	return &execution, nil
}

func (r ExecutionRepository) FindAll() ([]domain.Execution, error) {
	entries, err := os.ReadDir(filepath.Join(r.Root, "pahcer", "json"))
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
	slices.Sort(ids)
	slices.Reverse(ids)

	executions := make([]domain.Execution, 0, len(ids))
	for _, id := range ids {
		execution, err := r.FindByID(id)
		if err != nil {
			return nil, err
		}
		if execution != nil {
			executions = append(executions, *execution)
		}
	}
	return executions, nil
}

// Upsert rewrites only the fields it owns, keeping everything else pahcer wrote.
func (r ExecutionRepository) Upsert(execution domain.Execution) error {
	path := resultPath(r.Root, execution.ID)
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var result map[string]any
	if err := json.Unmarshal(content, &result); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	result["comment"] = execution.Comment
	if err := writeJSON(path, result); err != nil {
		return err
	}
	return writeJSON(filepath.Join(resultDir(r.Root, execution.ID), "meta", "execution.json"), map[string]string{"commitHash": execution.CommitHash})
}

// commitHash reads the current metadata file, then the legacy one.
func (r ExecutionRepository) commitHash(id string) (string, error) {
	dir := resultDir(r.Root, id)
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
type TestCaseSummaryQuery struct{ Root string }

func (q TestCaseSummaryQuery) FindByExecutionID(id string) ([]application.TreeTestCaseSummary, error) {
	result, err := readResult(q.Root, id)
	if errors.Is(err, fs.ErrNotExist) {
		return []application.TreeTestCaseSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	summaries := make([]application.TreeTestCaseSummary, 0, len(result.Cases))
	for _, c := range result.Cases {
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

// TestCaseRepository combines result_*.json with the per-case analysis files.
type TestCaseRepository struct{ Root string }

func (r TestCaseRepository) FindByID(executionID string, seed int) (*domain.TestCase, error) {
	result, err := readResult(r.Root, executionID)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, c := range result.Cases {
		if *c.Seed == seed {
			testCase, err := r.build(executionID, c, nil)
			if err != nil {
				return nil, err
			}
			return &testCase, nil
		}
	}
	return nil, nil
}

func (r TestCaseRepository) FindByExecutionID(executionID string) ([]domain.TestCase, error) {
	result, err := readResult(r.Root, executionID)
	if errors.Is(err, fs.ErrNotExist) {
		return []domain.TestCase{}, nil
	}
	if err != nil {
		return nil, err
	}
	legacy, err := r.legacyAnalysis(executionID)
	if err != nil {
		return nil, err
	}
	testCases := make([]domain.TestCase, 0, len(result.Cases))
	for _, c := range result.Cases {
		testCase, err := r.build(executionID, c, legacy)
		if err != nil {
			return nil, err
		}
		testCases = append(testCases, testCase)
	}
	return testCases, nil
}

func (r TestCaseRepository) Upsert(t domain.TestCase) error {
	return writeJSON(r.metaPath(t.ExecutionID, t.Seed), caseAnalysis{FirstInputLine: t.FirstInputLine, StderrVars: t.StderrVars})
}

type caseAnalysis struct {
	FirstInputLine string             `json:"firstInputLine,omitempty"`
	StderrVars     map[string]float64 `json:"stderrVars,omitempty"`
}

func (r TestCaseRepository) metaPath(executionID string, seed int) string {
	return filepath.Join(resultDir(r.Root, executionID), "meta", fmt.Sprintf("testcase_%04d.json", seed))
}

// build reads the case's analysis. legacy is the old per-execution file's
// content if already read; nil makes it read on demand.
func (r TestCaseRepository) build(executionID string, c resultCase, legacy map[string]caseAnalysis) (domain.TestCase, error) {
	testCase := domain.TestCase{
		ExecutionID:   executionID,
		Seed:          *c.Seed,
		Score:         *c.Score,
		ExecutionTime: *c.ExecutionTime,
		ErrorMessage:  *c.ErrorMessage,
	}
	_, err := os.Stat(filepath.Join(resultDir(r.Root, executionID), "out", seedFile(*c.Seed)))
	switch {
	case err == nil:
		testCase.FoundOutput = true
	case !errors.Is(err, fs.ErrNotExist):
		return testCase, err
	}

	path := r.metaPath(executionID, *c.Seed)
	content, err := os.ReadFile(path)
	var analysis caseAnalysis
	switch {
	case err == nil:
		if err := json.Unmarshal(content, &analysis); err != nil {
			return testCase, fmt.Errorf("%s: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist):
		if legacy == nil {
			if legacy, err = r.legacyAnalysis(executionID); err != nil {
				return testCase, err
			}
		}
		analysis = legacy[strconv.Itoa(*c.Seed)]
	default:
		return testCase, err
	}
	testCase.FirstInputLine = analysis.FirstInputLine
	testCase.StderrVars = analysis.StderrVars
	return testCase, nil
}

func (r TestCaseRepository) legacyAnalysis(executionID string) (map[string]caseAnalysis, error) {
	path := filepath.Join(resultDir(r.Root, executionID), "meta.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]caseAnalysis{}, nil
	}
	if err != nil {
		return nil, err
	}
	var legacy struct {
		Analysis map[string]caseAnalysis `json:"analysis"`
	}
	if err := json.Unmarshal(content, &legacy); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return legacy.Analysis, nil
}

func seedFile(seed int) string { return fmt.Sprintf("%04d.txt", seed) }

var (
	problemNamePattern = regexp.MustCompile(`(?m)^problem_name\s*=\s*['"](.+)['"]`)
	startSeedPattern   = regexp.MustCompile(`(?m)^(start_seed\s*=\s*)(\d+)`)
	endSeedPattern     = regexp.MustCompile(`(?m)^(end_seed\s*=\s*)(\d+)`)
	objectivePattern   = regexp.MustCompile(`(?i)objective\s*=\s*['"](max|min)['"]`)
)

// PahcerConfigRepository reads pahcer_config.toml and writes temporary copies.
type PahcerConfigRepository struct{ Root string }

func (r PahcerConfigRepository) normalPath() string {
	return filepath.Join(r.Root, "pahcer_config.toml")
}

func (r PahcerConfigRepository) temporaryPath() string {
	return filepath.Join(r.Root, ".pahcer-ui", "temp_pahcer_config.toml")
}

func (r PahcerConfigRepository) FindNormal() (*domain.PahcerConfig, error) {
	path := r.normalPath()
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	problemName := problemNamePattern.FindSubmatch(content)
	startSeed := startSeedPattern.FindSubmatch(content)
	endSeed := endSeedPattern.FindSubmatch(content)
	objective := objectivePattern.FindSubmatch(content)
	if problemName == nil || startSeed == nil || endSeed == nil || objective == nil {
		return nil, fmt.Errorf("invalid pahcer config %s: missing required fields", path)
	}
	start, err := strconv.Atoi(string(startSeed[2]))
	if err != nil {
		return nil, fmt.Errorf("invalid pahcer config %s: %w", path, err)
	}
	end, err := strconv.Atoi(string(endSeed[2]))
	if err != nil {
		return nil, fmt.Errorf("invalid pahcer config %s: %w", path, err)
	}
	config, err := domain.NewPahcerConfig(string(problemName[1]), start, end, domain.Objective(strings.ToLower(string(objective[1]))))
	if err != nil {
		return nil, fmt.Errorf("invalid pahcer config %s: %w", path, err)
	}
	return &config, nil
}

func (r PahcerConfigRepository) SaveTemporary(config domain.PahcerConfig) (string, error) {
	content, err := os.ReadFile(r.normalPath())
	if err != nil {
		return "", err
	}
	content = startSeedPattern.ReplaceAll(content, []byte("${1}"+strconv.Itoa(config.StartSeed)))
	content = endSeedPattern.ReplaceAll(content, []byte("${1}"+strconv.Itoa(config.EndSeed)))
	path := r.temporaryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, content, 0o644)
}

func (r PahcerConfigRepository) DeleteTemporary() error {
	err := os.Remove(r.temporaryPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ComparisonConfigRepository stores the view's settings in .pahcer-ui/config.json.
type ComparisonConfigRepository struct{ Root string }

func (r ComparisonConfigRepository) path() string {
	return filepath.Join(r.Root, ".pahcer-ui", "config.json")
}

func (r ComparisonConfigRepository) Find() (application.ComparisonConfig, error) {
	config := application.DefaultComparisonConfig()
	content, err := os.ReadFile(r.path())
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(content, &config); err != nil {
		return config, fmt.Errorf("%s: %w", r.path(), err)
	}
	return config, nil
}

func (r ComparisonConfigRepository) Upsert(config application.ComparisonConfig) error {
	return writeJSON(r.path(), config)
}

// CaseFiles manages tools/{in,out,err} and their archive under .pahcer-ui/results.
type CaseFiles struct{ Root string }

func (f CaseFiles) RemoveOutputs() error {
	for _, dir := range []string{"out", "err"} {
		if err := os.RemoveAll(filepath.Join(f.Root, "tools", dir)); err != nil {
			return err
		}
	}
	return nil
}

func (f CaseFiles) ArchiveOutputs(executionID string) error {
	for _, dir := range []string{"out", "err"} {
		source := filepath.Join(f.Root, "tools", dir)
		if _, err := os.Stat(source); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := moveEntries(source, filepath.Join(resultDir(f.Root, executionID), dir)); err != nil {
			return err
		}
	}
	return nil
}

// moveEntries は source の中身を destination へ移す。source 自体は残すので、
// 別のディスクへのシンボリックリンクにしてあってもそのまま使える。既にある
// ファイルは上書きしない。
func moveEntries(source, destination string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	existing, err := os.ReadDir(destination)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(existing) > 0 {
		return fmt.Errorf("%s には既に別の出力が保存されているため、%s の出力を移せません。どちらも変更していません。残したい方を別の場所へ移してから、もう一度実行してください", destination, source)
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		from, to := filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())
		renameErr := os.Rename(from, to)
		if renameErr == nil {
			continue
		}
		// 別のファイルシステムへは改名できないので、コピーしてから消す。
		if err := copyEntry(from, to, entry.IsDir()); err != nil {
			return errors.Join(renameErr, err, os.RemoveAll(to))
		}
		if err := os.RemoveAll(from); err != nil {
			return err
		}
	}
	return nil
}

func copyEntry(from, to string, isDir bool) error {
	if isDir {
		return os.CopyFS(to, os.DirFS(from))
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

func readIfExists(path string) (string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(content), err
}

func (f CaseFiles) ReadInput(seed int) (string, error) {
	return readIfExists(f.Path(application.CaseFileInput, "", seed))
}

func (f CaseFiles) ReadArchived(kind application.CaseFileKind, executionID string, seed int) (string, error) {
	return readIfExists(f.Path(kind, executionID, seed))
}

func (f CaseFiles) ReadExcerpt(kind application.CaseFileKind, executionID string, seed int) (domain.Excerpt, error) {
	file, err := os.Open(f.Path(kind, executionID, seed))
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Excerpt{}, nil
	}
	if err != nil {
		return domain.Excerpt{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return domain.Excerpt{}, err
	}
	const side = domain.ExcerptSideBytes
	size := info.Size()
	if size <= 2*side {
		content, err := io.ReadAll(file)
		return domain.Excerpt{Head: string(content)}, err
	}
	head, tail := make([]byte, side), make([]byte, side)
	if _, err := file.ReadAt(head, 0); err != nil {
		return domain.Excerpt{}, err
	}
	if _, err := file.ReadAt(tail, size-side); err != nil {
		return domain.Excerpt{}, err
	}
	return domain.NewCutExcerpt(string(head), string(tail), size), nil
}

func (f CaseFiles) Path(kind application.CaseFileKind, executionID string, seed int) string {
	switch kind {
	case application.CaseFileOutput:
		return filepath.Join(resultDir(f.Root, executionID), "out", seedFile(seed))
	case application.CaseFileError:
		return filepath.Join(resultDir(f.Root, executionID), "err", seedFile(seed))
	default:
		return filepath.Join(f.Root, "tools", "in", seedFile(seed))
	}
}
