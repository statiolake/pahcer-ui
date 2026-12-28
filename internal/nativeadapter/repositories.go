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

	startTime time.Time
	// problem は pahcer の結果を読めない理由。domain.Execution を参照。
	problem string
}

// hasScores は Cases のスコアが pahcer の付けたものかどうか。
func (r resultJSON) hasScores(executionID string) bool {
	_, outputOnly := domain.ParseOutputOnlyID(executionID)
	return !outputOnly && r.problem == ""
}

func resultPath(root, executionID string) string {
	return filepath.Join(root, "pahcer", "json", "result_"+executionID+".json")
}

func resultDir(root, executionID string) string {
	return filepath.Join(root, ".pahcer-ui", "results", "result_"+executionID)
}

// readResult は実行の結果を読む。実行がなければ fs.ErrNotExist を返す。出力だけの
// 実行には pahcer の結果がないので、保存した出力から組み立てる。結果が壊れて
// いるときも同じにして理由を添える。1 つ読めないだけで、ほかまで隠さない。
func readResult(root, executionID string) (resultJSON, error) {
	if lastOutput, ok := domain.ParseOutputOnlyID(executionID); ok {
		if _, err := os.Stat(resultDir(root, executionID)); err != nil {
			return resultJSON{}, err
		}
		return resultFromOutputs(root, executionID, lastOutput)
	}
	result, problem := readPahcerResult(root, executionID)
	if problem == nil || errors.Is(problem, fs.ErrNotExist) {
		return result, problem
	}
	startTime, ok := domain.ParseResultID(executionID)
	if !ok {
		if info, err := os.Stat(resultPath(root, executionID)); err == nil {
			startTime = info.ModTime()
		}
	}
	result, err := resultFromOutputs(root, executionID, startTime)
	result.problem = problem.Error()
	return result, err
}

func readPahcerResult(root, executionID string) (resultJSON, error) {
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
	if result.startTime, err = parseStartTime(*result.StartTime); err != nil {
		return resultJSON{}, fmt.Errorf("%s: %w", path, err)
	}
	return result, nil
}

func resultFromOutputs(root, executionID string, startTime time.Time) (resultJSON, error) {
	files, err := listCaseFiles(resultDir(root, executionID))
	if err != nil {
		return resultJSON{}, err
	}
	metadata, err := readExecutionMetadata(root, executionID)
	if err != nil {
		return resultJSON{}, err
	}
	result := resultJSON{startTime: startTime, Comment: &metadata.Comment, Cases: []resultCase{}}
	for _, seed := range slices.Sorted(maps.Keys(files)) {
		result.Cases = append(result.Cases, resultCase{Seed: &seed, Score: new(float64), ExecutionTime: new(float64), ErrorMessage: new(string)})
	}
	return result, nil
}

var seedFilePattern = regexp.MustCompile(`^(\d{4,})\.txt$`)

// listCaseFiles は dir の out と err にファイルがある Seed を返す。
func listCaseFiles(dir string) (map[int]bool, error) {
	seeds := map[int]bool{}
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
			seeds[seed] = true
		}
	}
	return seeds, nil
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
	// 書いている途中で止まっても、元の中身を失わないように置き換える。
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, 0o644); err != nil {
		return errors.Join(err, os.RemoveAll(temporary))
	}
	if os.Rename(temporary, path) == nil {
		return nil
	}
	// Windows では、ほかのプログラムが開いているファイルを置き換えられない。
	return errors.Join(os.WriteFile(path, content, 0o644), os.Remove(temporary))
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
	metadata, err := readExecutionMetadata(r.Root, id)
	if err != nil {
		return nil, err
	}
	execution, err := domain.NewExecution(id, result.startTime, *result.Comment, result.TagName, metadata.CommitHash)
	if err != nil {
		return nil, err
	}
	execution.OutputOnly, execution.Problem = !result.hasScores(id), result.problem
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
		// 書き込める pahcer の結果がないので、コメントもこちらで持つ。
		metadata.Comment = execution.Comment
		return writeJSON(metadataPath, metadata)
	}
	path := resultPath(r.Root, execution.ID)
	writtenAt, err := r.ResultWrittenAt(execution.ID)
	if err != nil {
		return err
	}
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
	// ファイルの時刻は、pahcer が結果を書いた時刻のままにする。
	if err := os.Chtimes(path, writtenAt, writtenAt); err != nil {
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
	// Comment は pahcer の結果がないか読めない実行でだけ使う。それ以外では結果が持つ。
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
		logUnreadableMetadata(path, err)
	}
	return metadata, nil
}

// legacyMetadata は、古い版が実行ごとに 1 つ書いていた meta.json。今は書かない。
type legacyMetadata struct {
	CommitHash string                  `json:"commitHash"`
	Analysis   map[string]caseAnalysis `json:"analysis"`
}

// logUnreadableMetadata は壊れたメタデータを記録に残す。作り直す手段がなく、結果
// そのものは読めるので、読めた分だけを使って先へ進む。
func logUnreadableMetadata(path string, err error) {
	log.Printf("%s の一部を読めないため、この実行のコミットや変数が表示されないことがあります: %v", path, err)
}

// readLegacyMetadata は meta.json を読む。なければ空を返す。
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
		logUnreadableMetadata(path, err)
	}
	return legacy, nil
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
	// スコアがなければ、集計に含めるものがない。
	if !result.hasScores(id) {
		return []application.TreeTestCaseSummary{}, nil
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
			logUnreadableMetadata(path, err)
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

// outputEntries は tools/ の out か err にある出力を返す。`.gitkeep` のような隠し
// ファイルは、フォルダを残すために利用者が置いたものなので含めない。
func (f CaseFiles) outputEntries(name string) ([]fs.DirEntry, error) {
	entries, err := readDir(filepath.Join(f.Root, "tools", name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), ".") }), err
}

func (f CaseFiles) PendingOutputs() (*application.PendingOutputs, error) {
	pending := application.PendingOutputs{}
	names := map[string]bool{}
	for _, dir := range []string{"out", "err"} {
		entries, err := f.outputEntries(dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			names[entry.Name()] = true
			written := info.ModTime()
			if pending.First.IsZero() || written.Before(pending.First) {
				pending.First = written
			}
			if written.After(pending.Last) {
				pending.Last = written
			}
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	pending.CaseCount = len(names)
	return &pending, nil
}

// ArchiveOutputs は tools/out と tools/err 自体を残すので、別のディスクへの
// シンボリックリンクにしてあってもそのまま使える。
func (f CaseFiles) ArchiveOutputs(executionID string) error {
	type move struct {
		from, to string
		isDir    bool
	}
	moves := []move{}
	for _, dir := range []string{"out", "err"} {
		entries, err := f.outputEntries(dir)
		if err != nil {
			return err
		}
		destination := filepath.Join(resultDir(f.Root, executionID), dir)
		existing, err := readDir(destination)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, entry := range entries {
			from, to := filepath.Join(f.Root, "tools", dir, entry.Name()), filepath.Join(destination, entry.Name())
			if slices.ContainsFunc(existing, func(e fs.DirEntry) bool { return e.Name() == entry.Name() }) {
				return &application.ArchiveConflictError{Source: from, Destination: to}
			}
			moves = append(moves, move{from, to, entry.IsDir()})
		}
	}
	// 1 つ移せなくても残りは移す。移せなかったものは元の場所にそのまま残る。
	failed := 0
	var first error
	for _, m := range moves {
		err := os.MkdirAll(filepath.Dir(m.to), 0o755)
		if err == nil {
			err = moveEntry(m.from, m.to, m.isDir)
		}
		if err != nil {
			if failed++; first == nil {
				first = err
			}
		}
	}
	if first != nil {
		// 何も移せなかったときに、空の実行を残さない。空でなければ消えない。
		for _, dir := range []string{"out", "err", "."} {
			_ = os.Remove(filepath.Join(resultDir(f.Root, executionID), dir))
		}
		return fmt.Errorf("%d 個のファイルを保存先へ移せず、tools/ に残しました。次の実行の前にもう一度移します: %w", failed, first)
	}
	return nil
}

// moveEntry は from を to へ移す。失敗したら from をそのまま残す。
func moveEntry(from, to string, isDir bool) error {
	renameErr := os.Rename(from, to)
	if renameErr == nil {
		return nil
	}
	// 別のファイルシステムへは改名できないので、コピーしてから消す。
	if err := copyEntry(from, to, isDir); err != nil {
		return errors.Join(renameErr, err, os.RemoveAll(to))
	}
	err := os.RemoveAll(from)
	if err != nil && !isDir {
		// 両方に残すと、次に移すとき別の実行の出力に見える。
		return errors.Join(err, os.Remove(to))
	}
	return err
}

// gitArchiveBytes は、1 つの実行の出力と標準エラーそれぞれの合計を Git に含める上限。
// GitHub は 100 MiB を超えるファイルを 1 つでも含むと受け付けないので、合計を
// これ以下にしておけば必ず送れる。
const gitArchiveBytes = 100 << 20

func (f CaseFiles) KeepLargeArchivesOutOfGit(executionID string) (application.LargeArchives, error) {
	large := application.LargeArchives{}
	ignored := ""
	for _, dir := range []string{"out", "err"} {
		entries, err := readDir(filepath.Join(resultDir(f.Root, executionID), dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return large, err
		}
		size := int64(0)
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				return large, err
			}
			if !entry.IsDir() {
				size += info.Size()
			}
		}
		if size > gitArchiveBytes {
			large.Bytes += size
			ignored += "/" + dir + "/\n"
		}
	}
	if ignored == "" {
		return large, nil
	}
	large.IgnoreFile = filepath.Join(resultDir(f.Root, executionID), ".gitignore")
	return large, os.WriteFile(large.IgnoreFile, []byte("# Pahcer UI: 大きいため Git に含めません。含めるにはこのファイルを消してください。\n"+ignored), 0o644)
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

func (f CaseFiles) Open(kind application.CaseFileKind, executionID string, seed int) (io.ReadCloser, error) {
	file, err := os.Open(f.Path(kind, executionID, seed))
	if errors.Is(err, fs.ErrNotExist) {
		return io.NopCloser(strings.NewReader("")), nil
	}
	return file, err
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
