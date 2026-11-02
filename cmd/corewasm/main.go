//go:build js && wasm

// Command corewasm exposes the use cases to JavaScript. All I/O goes back to
// the host object passed to createPahcerCore, so the ports are implemented in
// TypeScript.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

// await blocks this goroutine until the promise settles. It must not run on
// a JS callback's own goroutine, which entry guarantees.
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
		done <- settled{err: errors.New(args[0].Call("toString").String())}
		return nil
	})
	defer reject.Release()
	promise.Call("then", resolve, reject)
	result := <-done
	return result.value, result.err
}

// host calls one port method. Results cross the boundary as JSON.
type host struct{ object js.Value }

func (h host) call(result any, method string, args ...any) error {
	value, err := await(h.object.Call(method, args...))
	if err != nil {
		return fmt.Errorf("host.%s: %w", method, err)
	}
	if err := json.Unmarshal([]byte(value.String()), result); err != nil {
		return fmt.Errorf("host.%s: %w", method, err)
	}
	return nil
}

func (h host) FindAll() ([]domain.Execution, error) {
	var found []struct {
		ID              string  `json:"id"`
		StartTimeMillis int64   `json:"startTimeMillis"`
		Comment         string  `json:"comment"`
		TagName         *string `json:"tagName"`
		CommitHash      string  `json:"commitHash"`
	}
	if err := h.call(&found, "findAllExecutions"); err != nil {
		return nil, err
	}
	executions := make([]domain.Execution, 0, len(found))
	for _, f := range found {
		execution, err := domain.NewExecution(f.ID, time.UnixMilli(f.StartTimeMillis).Local(), f.Comment, f.TagName, f.CommitHash)
		if err != nil {
			return nil, err
		}
		executions = append(executions, execution)
	}
	return executions, nil
}

func (h host) FindNormal() (*domain.PahcerConfig, error) {
	var found *struct {
		Objective domain.Objective `json:"objective"`
	}
	if err := h.call(&found, "findNormalConfig"); err != nil || found == nil {
		return nil, err
	}
	return &domain.PahcerConfig{Objective: found.Objective}, nil
}

func (h host) FindByExecutionID(id string) ([]application.TreeTestCaseSummary, error) {
	found := []application.TreeTestCaseSummary{}
	err := h.call(&found, "findTestCaseSummaries", id)
	return found, err
}

// entry runs a use case on its own goroutine and returns a promise of its JSON
// result. Every failure, panics included, becomes a rejection: an uncaught
// panic would kill the whole instance.
func entry(run func() (any, error)) js.Value {
	executor := js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			defer func() {
				if r := recover(); r != nil {
					reject.Invoke(js.Global().Get("Error").New(fmt.Sprintf("panic: %v", r)))
				}
			}()
			result, err := run()
			if err == nil {
				var encoded []byte
				if encoded, err = json.Marshal(result); err == nil {
					resolve.Invoke(string(encoded))
					return
				}
			}
			reject.Invoke(js.Global().Get("Error").New(err.Error()))
		}()
		return nil
	})
	defer executor.Release()
	return js.Global().Get("Promise").New(executor)
}

func main() {
	js.Global().Set("createPahcerCore", js.FuncOf(func(_ js.Value, args []js.Value) any {
		h := host{object: args[0]}
		useCase := application.LoadTreeData{Executions: h, Config: h, Summaries: h}
		return js.ValueOf(map[string]any{
			"loadTree": js.FuncOf(func(js.Value, []js.Value) any {
				return entry(func() (any, error) { return useCase.Load() })
			}),
		})
	}))
	select {}
}
