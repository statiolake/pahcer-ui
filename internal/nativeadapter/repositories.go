// Package nativeadapter implements the application ports with the local OS.
package nativeadapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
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

// readResult は実行の結果を読む。実行がなければ fs.ErrNotExist を返す。出力だけの
// 実行には pahcer の結果がないので、保存した出力から組み立てる。
func readResult(root, executionID string) (resultJSON, error) {
	if lastOutput, ok := domain.ParseOutputOnlyID(executionID); ok {
		return outputOnlyResult(root, executionID, lastOutput)
	}
	return readResults.read(resultPath(root, executionID), parseResult)
}

func parseResult(path string) (resultJSON, error) {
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

func outputOnlyResult(root, executionID string, lastOutput time.Time) (resultJSON, error) {
	dir := resultDir(root, executionID)
	if _, err := os.Stat(dir); err != nil {
		return resultJSON{}, err
	}
	files, err := listCaseFiles(dir)
	if err != nil {
		return resultJSON{}, err
	}
	metadata, err := readExecutionMetadata(root, executionID)
	if err != nil {
		return resultJSON{}, err
	}
	startTime := lastOutput.Format(time.RFC3339)
	result := resultJSON{StartTime: &startTime, Comment: &metadata.Comment, Cases: []resultCase{}}
	for _, seed := range slices.Sorted(maps.Keys(files)) {
		result.Cases = append(result.Cases, resultCase{Seed: &seed, Score: new(float64), ExecutionTime: new(float64), ErrorMessage: new(string)})
	}
	return result, nil
}

var seedFilePattern = regexp.MustCompile(`^(\d{4,})\.txt$`)

// listCaseFiles は dir の out と err にあるケースのファイルを Seed ごとに返す。
func listCaseFiles(dir string) (map[int][]fs.DirEntry, error) {
	files := map[int][]fs.DirEntry{}
	for _, name := range []string{"out", "err"} {
		entries, err := readDir(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			match := seedFilePattern.FindStringSubmatch(entry.Name())
			if match == nil || entry.IsDir() {
				continue
			}
			seed, err := strconv.Atoi(match[1])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Join(dir, name, entry.Name()), err)
			}
			files[seed] = append(files[seed], entry)
		}
	}
	return files, nil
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
	metadata, err := readExecutionMetadata(r.Root, id)
	if err != nil {
		return nil, err
	}
	execution, err := domain.NewExecution(id, startTime, *result.Comment, result.TagName, metadata.CommitHash)
	if err != nil {
		return nil, err
	}
	_, execution.OutputOnly = domain.ParseOutputOnlyID(id)
	return &execution, nil
}

func (r ExecutionRepository) FindAll() ([]domain.Execution, error) {
	ids := []string{}
	collect := func(dir, suffix string, keep func(id string) bool) error {
		entries, err := readDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, entry := range entries {
			name, isResult := strings.CutPrefix(entry.Name(), "result_")
			id, hasSuffix := strings.CutSuffix(name, suffix)
			if isResult && hasSuffix && keep(id) {
				ids = append(ids, id)
			}
		}
		return nil
	}
	isOutputOnly := func(id string) bool { _, ok := domain.ParseOutputOnlyID(id); return ok }
	if err := collect(filepath.Join(r.Root, "pahcer", "json"), ".json", func(id string) bool { return !isOutputOnly(id) }); err != nil {
		return nil, err
	}
	if err := collect(filepath.Join(r.Root, ".pahcer-ui", "results"), "", isOutputOnly); err != nil {
		return nil, err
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
	metadata := executionMetadata{CommitHash: execution.CommitHash}
	metadataPath := filepath.Join(resultDir(r.Root, execution.ID), "meta", "execution.json")
	if execution.OutputOnly {
		// pahcer の結果がないので、コメントもこちらで持つ。
		metadata.Comment = execution.Comment
		return writeJSON(metadataPath, metadata)
	}
	path := resultPath(r.Root, execution.ID)
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// 数値は float64 にせず、書かれていたとおりに書き戻す。
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	result["comment"] = execution.Comment
	if err := writeJSON(path, result); err != nil {
		return err
	}
	return writeJSON(metadataPath, metadata)
}

func (r ExecutionRepository) ResultWrittenAt(id string) (time.Time, error) {
	info, err := os.Stat(resultPath(r.Root, id))
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

type executionMetadata struct {
	CommitHash string `json:"commitHash"`
	// Comment は出力だけの実行でだけ使う。それ以外では pahcer の結果が持つ。
	Comment string `json:"comment,omitempty"`
}

// readExecutionMetadata reads the current metadata file, then the legacy one.
func readExecutionMetadata(root, id string) (executionMetadata, error) {
	path := filepath.Join(resultDir(root, id), "meta", "execution.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		legacy, err := readLegacyMetadata(root, id)
		return executionMetadata{CommitHash: legacy.CommitHash}, err
	}
	if err != nil {
		return executionMetadata{}, err
	}
	var metadata executionMetadata
	if err := json.Unmarshal(content, &metadata); err != nil {
		return executionMetadata{}, fmt.Errorf("%s: %w", path, err)
	}
	return metadata, nil
}

// legacyMetadata は、古い版が実行ごとに 1 つ書いていた meta.json。今は書かない。
type legacyMetadata struct {
	CommitHash string                  `json:"commitHash"`
	Analysis   map[string]caseAnalysis `json:"analysis"`
}

// readLegacyMetadata は meta.json を読む。なければ空を返す。壊れた meta.json は
// 作り直す手段がなく、結果そのものは読めるので、記録に残して読めた分だけを使う。
func readLegacyMetadata(root, id string) (legacyMetadata, error) {
	path := filepath.Join(resultDir(root, id), "meta.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return legacyMetadata{}, nil
	}
	if err != nil {
		return legacyMetadata{}, err
	}
	var legacy legacyMetadata
	if err := json.Unmarshal(content, &legacy); err != nil {
		log.Printf("%s の一部を読めないため、この実行のコミットや変数が表示されないことがあります: %v", path, err)
	}
	return legacy, nil
}

// TestCaseSummaryQuery reads the cases of result_*.json.
type TestCaseSummaryQuery struct{ Root string }

func (q TestCaseSummaryQuery) FindByExecutionID(id string) ([]application.TreeTestCaseSummary, error) {
	// 出力だけの実行にはスコアがないので、集計に含めるものがない。
	if _, ok := domain.ParseOutputOnlyID(id); ok {
		return []application.TreeTestCaseSummary{}, nil
	}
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
	legacy, err := readLegacyMetadata(r.Root, executionID)
	if err != nil {
		return nil, err
	}
	if legacy.Analysis == nil {
		return map[string]caseAnalysis{}, nil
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
	missing := []string{}
	for _, field := range []struct {
		name  string
		match [][]byte
	}{{"problem_name", problemName}, {"start_seed", startSeed}, {"end_seed", endSeed}, {"objective", objective}} {
		if field.match == nil {
			missing = append(missing, field.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s から %s を読み取れません。ファイルを直してから、結果を更新してください", path, strings.Join(missing, ", "))
	}
	start, err := strconv.Atoi(string(startSeed[2]))
	if err != nil {
		return nil, fmt.Errorf("%s が不正です: %w", path, err)
	}
	end, err := strconv.Atoi(string(endSeed[2]))
	if err != nil {
		return nil, fmt.Errorf("%s が不正です: %w", path, err)
	}
	config, err := domain.NewPahcerConfig(string(problemName[1]), start, end, domain.Objective(strings.ToLower(string(objective[1]))))
	if err != nil {
		return nil, fmt.Errorf("%s が不正です: %w", path, err)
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

func (f CaseFiles) PendingOutputs() (*application.PendingOutputs, error) {
	files, err := listCaseFiles(filepath.Join(f.Root, "tools"))
	if err != nil || len(files) == 0 {
		return nil, err
	}
	pending := application.PendingOutputs{CaseCount: len(files)}
	for _, entries := range files {
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			written := info.ModTime()
			if pending.First.IsZero() || written.Before(pending.First) {
				pending.First = written
			}
			if written.After(pending.Last) {
				pending.Last = written
			}
		}
	}
	return &pending, nil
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
	entries, err := readDir(source)
	if err != nil {
		return err
	}
	existing, err := readDir(destination)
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
		if err := os.MkdirAll(to, 0o755); err != nil {
			return err
		}
		entries, err := readDir(from)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyEntry(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name()), entry.IsDir()); err != nil {
				return err
			}
		}
		return nil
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

// readDir は os.ReadDir と同じく、dir の中身を名前順に返す。os.ReadDir と、それを
// 使う os.DirFS は、Windows の Node 上の WASM では O_DIRECTORY がなく失敗するので
// 使わない。
func readDir(dir string) ([]fs.DirEntry, error) {
	file, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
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
