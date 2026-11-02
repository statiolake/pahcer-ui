// Package domain holds the pure business rules. It must not touch the OS, so
// it compiles unchanged for both the native binary and WASM.
package domain

import (
	"errors"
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

// PahcerConfig is the part of pahcer_config.toml the UI understands.
type PahcerConfig struct {
	Objective Objective
}

// CaseResult is the score of one seed in one execution.
type CaseResult struct {
	ExecutionID   string
	Seed          int
	Score         float64
	ExecutionTime float64
}
