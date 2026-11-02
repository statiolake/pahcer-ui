// Command coredump prints use case results as JSON, to compare the Go core
// against other implementations on real workspaces.
//
//	coredump <workspace> tree | seeds | cases <id> <order> |
//	  seedruns <seed> <order> | comparison <id,id,...> | view (ComparisonData + options on stdin)
package main

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

func main() {
	root, command, args := os.Args[1], os.Args[2], os.Args[3:]
	executions := nativeadapter.ExecutionRepository{Root: root}
	testCases := nativeadapter.TestCaseRepository{Root: root}
	summaries := nativeadapter.TestCaseSummaryQuery{Root: root}
	config := nativeadapter.PahcerConfigRepository{Root: root}
	tree := application.Tree{Executions: executions, TestCases: testCases, Summaries: summaries, Config: config}

	var result any
	var err error
	switch command {
	case "tree":
		result, err = tree.Load()
	case "seeds":
		result, err = tree.LoadSeeds()
	case "cases":
		result, err = tree.LoadCases(args[0], domain.CaseSortOrder(args[1]))
	case "seedruns":
		var seed int
		if seed, err = strconv.Atoi(args[0]); err == nil {
			result, err = tree.LoadSeedExecutions(seed, domain.SeedRunSortOrder(args[1]))
		}
	case "comparison":
		comparison := application.Comparison{Executions: executions, TestCases: testCases, Summaries: summaries, Configs: nativeadapter.ComparisonConfigRepository{Root: root}, Config: config}
		result, err = comparison.Load(strings.Split(args[0], ","))
	case "view":
		var input struct {
			Data    application.ComparisonData        `json:"data"`
			Options application.ComparisonViewOptions `json:"options"`
		}
		if err = json.NewDecoder(os.Stdin).Decode(&input); err == nil {
			result = application.BuildComparisonView(input.Data, input.Options)
		}
	default:
		log.Fatalf("unknown command: %s", command)
	}
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		log.Fatal(err)
	}
}
