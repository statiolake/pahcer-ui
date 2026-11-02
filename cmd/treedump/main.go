// Command treedump prints the tree data of a workspace using the native adapters.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

func main() {
	root := os.Args[1]
	data, err := application.LoadTreeData{
		Executions: nativeadapter.ExecutionRepository{WorkspaceRoot: root},
		Config:     nativeadapter.PahcerConfigRepository{WorkspaceRoot: root},
		Summaries:  nativeadapter.TestCaseSummaryQuery{WorkspaceRoot: root},
	}.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(data); err != nil {
		log.Fatal(err)
	}
}
