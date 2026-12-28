#!/usr/bin/env bash
# CHANGELOG.md から、版 $1 (v なし) の節の中身を書き出す。なければ失敗する。
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: release-notes.sh <version>}
notes=$(awk -v heading="## [$version]" '
	index($0, "## [") == 1 { found = index($0, heading) == 1; next }
	found { print }
' CHANGELOG.md)
if [ -z "${notes//[[:space:]]/}" ]; then
	echo "::error::CHANGELOG.md に「## [$version]」の節がないか、中身がありません。[Unreleased] の内容をその見出しの下に移してからリリースしてください。" >&2
	exit 1
fi
printf '%s\n' "$notes"
