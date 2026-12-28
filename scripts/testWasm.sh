#!/bin/sh
# コアのテストを、VS Code 拡張と同じ js/wasm (Node) で動かす。
# Go の実行環境は引数と環境変数の合計が長いと起動しないので、必要なものだけ渡す。
set -e
cd "$(dirname "$0")/.."
exec env -i PATH="$PATH" HOME="$HOME" TMPDIR="${TMPDIR:-/tmp}" GOOS=js GOARCH=wasm \
  go test -exec "bash $(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
  ./internal/domain ./internal/expr ./internal/application ./internal/nativeadapter
