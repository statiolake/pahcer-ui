#!/usr/bin/env bash
# release/* を、タグ $1 の GitHub リリースとして一度だけ公開する。下書きを作り、
# ファイルをすべて載せてから公開する。リポジトリの設定でリリースを不変にしてある
# ので、公開したあとはタグもファイルも変えられず、GitHub が中身を証明する
# (アテステーション)。DevHub は、不変でないリリースと、証明にないファイルを断る。
# 公開済みのリリースには触らない。途中で終わった下書きは、消して作り直す。
# リリースノートは $2 のファイル。GH_TOKEN と GITHUB_REPOSITORY が要る。
set -euo pipefail
tag=${1:?usage: publish-release.sh <tag> <notes file>}
notes=${2:?usage: publish-release.sh <tag> <notes file>}
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY がありません}
shopt -s nullglob
assets=(release/*)
if [ ${#assets[@]} -eq 0 ]; then
	echo "::error::release/ に $tag へ載せるファイルがありません。" >&2
	exit 1
fi

err=$(mktemp)
if draft=$(gh release view "$tag" -R "$repo" --json isDraft --jq .isDraft 2> "$err"); then
	if [ "$draft" != true ]; then
		echo "::error::$tag はもう公開されています。公開したものは変えられないので、直すときは次の版を出してください。" >&2
		exit 1
	fi
	echo "前に途中で終わった $tag の下書きを消して、作り直します。"
	gh release delete "$tag" -R "$repo" --yes
elif ! grep -q "release not found" "$err"; then
	cat "$err" >&2
	echo "::error::$tag のリリースがあるかどうかを確かめられませんでした。" >&2
	exit 1
fi

pre=()
case $tag in *-*) pre=(--prerelease) ;; esac
gh release create "$tag" -R "$repo" --verify-tag --draft ${pre[@]+"${pre[@]}"} --title "$tag" --notes-file "$notes" "${assets[@]}"
gh release edit "$tag" -R "$repo" --draft=false

immutable=$(gh api "repos/$repo/releases/tags/$tag" --jq .immutable)
if [ "$immutable" != true ]; then
	echo "::error::$tag は公開されましたが、不変のリリースではないので、DevHub はインストールを断ります。Settings > General > Releases の「Enable release immutability」をオンにしてから、次の版を出してください。" >&2
	exit 1
fi
# DevHub がインストールするときと同じ確認。証明ができるまで少しかかることがある。
for attempt in 1 2 3 4 5 6; do
	if gh release verify-asset "$tag" release/devhub-extension.tgz -R "$repo"; then
		echo "$repo $tag を、${#assets[@]} 個のファイルを載せた不変のリリースとして公開しました。"
		exit 0
	fi
	echo "アテステーションを待っています ($attempt/6)"
	sleep 10
done
echo "::error::$tag は公開されましたが、devhub-extension.tgz をアテステーションで確かめられませんでした。しばらくしてから「gh release verify-asset $tag devhub-extension.tgz -R $repo」で確かめてください。" >&2
exit 1
