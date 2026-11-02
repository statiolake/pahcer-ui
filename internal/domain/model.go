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
