#!/usr/bin/env bash
# 1 つのリリースに載せるものを、すべて DIR (既定は release/) に作る。
#   vscode-pahcer-ui-<版>.vsix   VS Code 拡張
#   devhub-extension.tgz         DevHub の拡張機能 (この名前を DevHub が探す)
#   SHA256SUMS                   上のすべてのもの
# スタンドアロン版は `go install …@<タグ>` で配るので、載せるファイルはない。
# 版は package.json の version。Go と、`npm ci` を済ませた Node が要る。
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-release}
rm -rf "$out"
mkdir -p "$out"

version=$(node -p 'require("./package.json").version')
pre=()
case $version in *-*) pre=(--pre-release) ;; esac
# 型の確認、lint、ビルドは vscode:prepublish が行う。
npx vsce package --no-dependencies ${pre[@]+"${pre[@]}"} --out "$out/vscode-pahcer-ui-$version.vsix"
npm run -s devhub:build
mv devhub-extension.tgz "$out/"

packed=$(tar -xzOf "$out/devhub-extension.tgz" manifest.json | node -p 'JSON.parse(require("fs").readFileSync(0, "utf8")).version')
if [ "$packed" != "$version" ]; then
	echo "::error::devhub-extension.tgz の版は $packed で、package.json の $version と違います。" >&2
	exit 1
fi
if command -v sha256sum > /dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi
(cd "$out" && "${sum[@]}" -- * > SHA256SUMS)
cat "$out/SHA256SUMS"
