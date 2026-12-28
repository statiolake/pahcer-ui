//go:build js && wasm

// Command corewasm exposes the use cases to the VS Code extension. File access
// is the same code as the native app: Go's os package uses Node's fs under
// js/wasm. Only what Go cannot do there (running commands) and what is the
// editor's (settings, dialogs) comes from the host object.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"syscall/js"
	"time"
	_ "time/tzdata"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

// await blocks this goroutine until the promise settles. It must not run on a
// JS callback's own goroutine, which entry guarantees.
func await(promise js.Value) (js.Value, error) {
	type settled struct {
		value js.Value
		err   error
	}
	done := make(chan settled, 1)
	resolve := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- settled{value: args[0]}
		return nil
	})
	defer resolve.Release()
	reject := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- settled{err: errors.New(jsErrorMessage(args[0]))}
		return nil
	})
	defer reject.Release()
	promise.Call("then", resolve, reject)
	result := <-done
	return result.value, result.err
}

func jsErrorMessage(value js.Value) string {
	if value.Type() == js.TypeObject && value.Get("message").Type() == js.TypeString {
		return value.Get("message").String()
	}
	return value.Call("toString").String()
}

// host calls the TypeScript side. Values cross as JSON text.
type host struct{ object js.Value }

func (h host) call(result any, method string, args ...any) error {
	if args == nil {
		args = []any{}
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		return err
	}
	value, err := await(h.object.Call(method, string(encoded)))
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal([]byte(value.String()), result)
}

type pahcerPort struct{ host }

func (p pahcerPort) IsInstalled() (installed bool, err error) {
	err = p.call(&installed, "pahcerIsInstalled")
	return
}
func (p pahcerPort) Run(settingFile string, freeze bool) error {
	return p.call(nil, "pahcerRun", settingFile, freeze)
}
func (p pahcerPort) Init(r application.InitRequest) error { return p.call(nil, "pahcerInit", r) }

type gitPort struct{ host }

func (g gitPort) IsRepository() (is bool, err error) {
	err = g.call(&is, "gitIsRepository")
	return
}
func (g gitPort) CommitAll(message string) (hash string, err error) {
	err = g.call(&hash, "gitCommitAll", message)
	return
}
func (g gitPort) FilesAt(hash string) (files []string, err error) {
	err = g.call(&files, "gitFilesAt", hash)
	return
}
func (g gitPort) FileContentAt(hash, file string) (content string, err error) {
	err = g.call(&content, "gitFileContentAt", hash, file)
	return
}
func (g gitPort) ChangedTextFiles(older, newer string) (files []string, err error) {
	err = g.call(&files, "gitChangedTextFiles", older, newer)
	return
}
func (g gitPort) Patch(older, newer, file string) (patch string, err error) {
	err = g.call(&patch, "gitPatch", older, newer, file)
	return
}

type settingPort struct{ host }

func (s settingPort) Get() (enabled *bool, err error) {
	err = s.call(&enabled, "gitIntegrationGet")
	return
}
func (s settingPort) Set(enabled bool) error { return s.call(nil, "gitIntegrationSet", enabled) }

type core struct {
	root       string
	files      nativeadapter.CaseFiles
	visualizer nativeadapter.Visualizer
	executions nativeadapter.ExecutionRepository
	config     nativeadapter.PahcerConfigRepository
	pahcer     pahcerPort
	tree       application.Tree
	comparison application.Comparison
	run        application.Run
	initialize application.Initialize
	source     application.Source
	diff       application.Diff
	h          host
}

func newCore(root, workspaceName string, h host) *core {
	executions := nativeadapter.ExecutionRepository{Root: root}
	testCases := nativeadapter.TestCaseRepository{Root: root}
	summaries := nativeadapter.TestCaseSummaryQuery{Root: root}
	config := nativeadapter.PahcerConfigRepository{Root: root}
	files := nativeadapter.CaseFiles{Root: root}
	pahcer := pahcerPort{h}
	git := gitPort{h}
	return &core{
		root:       root,
		h:          h,
		files:      files,
		visualizer: nativeadapter.Visualizer{Root: root},
		executions: executions,
		config:     config,
		pahcer:     pahcer,
		tree:       application.Tree{Executions: executions, TestCases: testCases, Summaries: summaries, Config: config},
		comparison: application.Comparison{Executions: executions, TestCases: testCases, Summaries: summaries, Configs: nativeadapter.ComparisonConfigRepository{Root: root}, Config: config},
		run:        application.Run{Pahcer: pahcer, Git: git, Setting: settingPort{h}, Files: files, Executions: executions, TestCases: testCases, Config: config, Running: new(atomic.Bool)},
		initialize: application.Initialize{Tester: nativeadapter.TesterDownloader{Root: root}, GitIgnore: nativeadapter.GitIgnore{Root: root}, Pahcer: pahcer, Config: config, WorkspaceName: workspaceName},
		source:     application.Source{Executions: executions, Git: git},
		diff:       application.Diff{Executions: executions, Git: git},
	}
}

func (c *core) confirmGit() (enabled bool, err error) {
	err = c.h.call(&enabled, "confirmGitIntegration")
	return
}

// dispatch runs one use case from its JSON arguments.
func (c *core) dispatch(method, argument string) (any, error) {
	parse := func(target any) error { return json.Unmarshal([]byte(argument), target) }
	switch method {
	case "status":
		return application.CheckStatus(c.pahcer, c.config)
	case "defaultProjectName":
		return c.initialize.DefaultProjectName()
	case "tree":
		return c.tree.Load()
	case "treeCases":
		var a struct {
			ExecutionID string               `json:"executionId"`
			Order       domain.CaseSortOrder `json:"order"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.tree.LoadCases(a.ExecutionID, a.Order)
	case "treeSeeds":
		return c.tree.LoadSeeds()
	case "treeSeedExecutions":
		var a struct {
			Seed  int                     `json:"seed"`
			Order domain.SeedRunSortOrder `json:"order"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.tree.LoadSeedExecutions(a.Seed, a.Order)
	case "comparisonConfig":
		return c.comparison.Configs.Find()
	case "comparisonSaveConfig":
		config := application.DefaultComparisonConfig()
		if err := parse(&config); err != nil {
			return nil, err
		}
		return nil, c.comparison.SaveConfig(config)
	case "comparisonView":
		var a struct {
			ExecutionIDs []string                          `json:"executionIds"`
			Options      application.ComparisonViewOptions `json:"options"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		data, err := c.comparison.Load(a.ExecutionIDs)
		if err != nil || data == nil {
			return nil, err
		}
		return application.BuildComparisonView(*data, a.Options), nil
	case "updateComment":
		var a struct {
			ExecutionID string `json:"executionId"`
			Comment     string `json:"comment"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return application.UpdateComment(c.executions, a.ExecutionID, a.Comment)
	case "caseFilePath":
		var a struct {
			Kind        application.CaseFileKind `json:"kind"`
			ExecutionID string                   `json:"executionId"`
			Seed        int                      `json:"seed"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.files.Path(a.Kind, a.ExecutionID, a.Seed), nil
	case "sourcePrepare":
		var a struct {
			ExecutionID string `json:"executionId"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.source.Prepare(a.ExecutionID)
	case "sourceContent":
		var a struct {
			ExecutionID string `json:"executionId"`
			File        string `json:"file"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.source.LoadContent(a.ExecutionID, a.File)
	case "diffResolve":
		var ids []string
		if err := parse(&ids); err != nil {
			return nil, err
		}
		return c.diff.Resolve(ids)
	case "diffChangedFiles":
		var resolved application.ResolvedDiff
		if err := parse(&resolved); err != nil {
			return nil, err
		}
		return c.diff.ChangedSourceFiles(resolved)
	case "run":
		var a struct {
			StartSeed        *int `json:"startSeed"`
			EndSeed          *int `json:"endSeed"`
			FreezeBestScores bool `json:"freezeBestScores"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return c.run.Handle(application.RunRequest{StartSeed: a.StartSeed, EndSeed: a.EndSeed, FreezeBestScores: a.FreezeBestScores, ConfirmGitIntegration: c.confirmGit})
	case "initialize":
		var a struct {
			application.InitRequest
			TesterURL string `json:"testerUrl"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return nil, c.initialize.Handle(application.InitializeRequest{
			InitRequest: a.InitRequest,
			TesterURL:   a.TesterURL,
			ConfirmUseDetected: func(userSelected, detected bool) (use bool, err error) {
				err = c.h.call(&use, "confirmUseDetected", userSelected, detected)
				return
			},
		})
	case "visualizerCached":
		return c.visualizer.CachedHTML()
	case "visualizerDownload":
		var target string
		if err := parse(&target); err != nil {
			return nil, err
		}
		return c.visualizer.Download(target)
	case "visualizerDir":
		return c.visualizer.Dir(), nil
	case "visualizerHtml":
		var name string
		if err := parse(&name); err != nil {
			return nil, err
		}
		return c.visualizer.ReadHTML(name)
	case "visualizerCase":
		var a struct {
			Seed        int    `json:"seed"`
			ExecutionID string `json:"executionId"`
		}
		if err := parse(&a); err != nil {
			return nil, err
		}
		return application.LoadVisualizerCase(c.files, c.executions, a.Seed, a.ExecutionID)
	}
	return nil, fmt.Errorf("unknown core method: %s", method)
}

// entry returns a promise of the use case's JSON result. Every failure, panics
// included, becomes a rejection: an uncaught panic would kill the instance.
func (c *core) entry(method, argument string) js.Value {
	executor := js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		fail := func(message string) { reject.Invoke(js.Global().Get("Error").New(message)) }
		go func() {
			defer func() {
				if r := recover(); r != nil {
					fail(fmt.Sprintf("内部エラー: %v", r))
				}
			}()
			result, err := c.dispatch(method, argument)
			if err != nil {
				fail(err.Error())
				return
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				fail(err.Error())
				return
			}
			resolve.Invoke(string(encoded))
		}()
		return nil
	})
	defer executor.Release()
	return js.Global().Get("Promise").New(executor)
}

func main() {
	// Go's js/wasm zone has only today's fixed offset, which would misdate
	// executions across daylight saving changes.
	zone := js.Global().Get("Intl").Call("DateTimeFormat").Call("resolvedOptions").Get("timeZone").String()
	if location, err := time.LoadLocation(zone); err == nil {
		time.Local = location
	}

	js.Global().Call("__pahcerCoreReady", js.FuncOf(func(_ js.Value, args []js.Value) any {
		root := filepath.Clean(args[0].String())
		c := newCore(root, args[1].String(), host{object: args[2]})
		return js.FuncOf(func(_ js.Value, call []js.Value) any {
			return c.entry(call[0].String(), call[1].String())
		})
	}))
	select {}
}
