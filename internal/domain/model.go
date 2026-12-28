// Package domain holds the pure business rules. It must not touch the OS, so
// it compiles unchanged for both the native binary and WASM.
//
// Floating-point note: an explicit float64() around a product stops the
// compiler from fusing it with a following addition (FMA on arm64), which would
// round differently from WASM.
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Objective is the optimization direction of a problem.
type Objective string

const (
	ObjectiveMax Objective = "max"
	ObjectiveMin Objective = "min"
)

// Execution is one `pahcer run`.
type Execution struct {
	ID         string
	StartTime  time.Time
	Comment    string
	TagName    *string
	CommitHash string
	// OutputOnly は、ケースの出力だけがありスコアのない実行であることを示す。
	// pahcer が結果を書く前に終わった実行では、StartTime は最後の出力の時刻。
	OutputOnly bool
	// Problem は pahcer の結果を読めない理由。空なら読めている。読めない実行にも
	// スコアはないので、OutputOnly も true になる。
	Problem string
}

// pahcer の ID と同じ日時で始めるので、ID の順がそのまま時刻の順になる。
// 接尾辞があるので、pahcer の ID とは重ならない。
const idTimeLayout = "20060102_150405"

var outputOnlyID = regexp.MustCompile(`^(\d{8}_\d{6})_outputonly(?:_\d+)?$`)

// NewOutputOnlyID は出力だけの実行の ID を作る。同じ秒の 2 つ目からは sequence を
// 2, 3, … と進めて区別する。
func NewOutputOnlyID(lastOutput time.Time, sequence int) string {
	id := lastOutput.Local().Format(idTimeLayout) + "_outputonly"
	if sequence > 1 {
		id += "_" + strconv.Itoa(sequence)
	}
	return id
}

// ParseResultID は pahcer が付けた ID から、実行を始めた時刻を読む。
func ParseResultID(id string) (start time.Time, ok bool) {
	start, err := time.ParseInLocation(idTimeLayout, id, time.Local)
	return start, err == nil
}

// ParseOutputOnlyID は出力だけの実行の ID から時刻を読む。それ以外の ID では
// ok が false になる。
func ParseOutputOnlyID(id string) (lastOutput time.Time, ok bool) {
	match := outputOnlyID.FindStringSubmatch(id)
	if match == nil {
		return time.Time{}, false
	}
	lastOutput, err := time.ParseInLocation(idTimeLayout, match[1], time.Local)
	return lastOutput, err == nil
}

// NewExecution validates the execution's invariants.
func NewExecution(id string, startTime time.Time, comment string, tagName *string, commitHash string) (Execution, error) {
	if strings.TrimSpace(id) == "" {
		return Execution{}, errors.New("execution id must not be empty")
	}
	return Execution{ID: id, StartTime: startTime, Comment: comment, TagName: tagName, CommitHash: commitHash}, nil
}

func (e Execution) ShortTitle() string { return e.StartTime.Format("01/02 15:04") }

func (e Execution) LongTitle() string { return e.StartTime.Format("2006/01/02 15:04:05") }

func (e Execution) TitleWithHash() string {
	if e.CommitHash == "" {
		return e.ShortTitle()
	}
	hash := e.CommitHash
	if len(hash) > 7 {
		hash = hash[:7]
	}
	return e.ShortTitle() + "@" + hash
}

// TestCase is the result of one seed in one execution.
type TestCase struct {
	ExecutionID   string
	Seed          int
	Score         float64
	ExecutionTime float64
	ErrorMessage  string
	FoundOutput   bool
	// FirstInputLine and StderrVars are analysis results saved after a run.
	FirstInputLine string
	StderrVars     map[string]float64
}

// PahcerConfig is the part of pahcer_config.toml the UI understands.
type PahcerConfig struct {
	ProblemName string
	StartSeed   int
	EndSeed     int
	Objective   Objective
}

// NewPahcerConfig validates the seed range. The range is half-open: [start, end).
func NewPahcerConfig(problemName string, startSeed, endSeed int, objective Objective) (PahcerConfig, error) {
	if startSeed < 0 {
		return PahcerConfig{}, fmt.Errorf("start_seed は非負数である必要があります: %d", startSeed)
	}
	if endSeed < startSeed {
		return PahcerConfig{}, fmt.Errorf("end_seed は start_seed 以上である必要があります: [%d, %d)", startSeed, endSeed)
	}
	return PahcerConfig{ProblemName: problemName, StartSeed: startSeed, EndSeed: endSeed, Objective: objective}, nil
}

// WithSeedRange returns a copy with the given bounds replaced; nil keeps a bound.
func (c PahcerConfig) WithSeedRange(startSeed, endSeed *int) (PahcerConfig, error) {
	start, end := c.StartSeed, c.EndSeed
	if startSeed != nil {
		start = *startSeed
	}
	if endSeed != nil {
		end = *endSeed
	}
	return NewPahcerConfig(c.ProblemName, start, end, c.Objective)
}
