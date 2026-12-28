# Change Log

All notable changes to the "vscode-pahcer-ui" extension will be documented in this file.

Check [Keep a Changelog](http://keepachangelog.com/) for recommendations on how to structure this file.

## [Unreleased]

### Fixed

- 標準エラーなどのファイルが非常に大きいとき、実行後の処理や表示が重くなる問題を修正
- 実行を中断して次を始めると、前の実行や中断した実行の出力が失われる問題を修正（中断した実行の出力は「出力のみ」の実行として残る）
- Windows で結果の一覧を読み込めない問題を修正（0.5.0 のプレリリースのみ）
- `pahcer_config.toml` を読み取れないと、ビューやコマンドがまったく使えなくなる問題を修正。足りない項目をツリーに表示し、直して更新すれば使える
- まだコミットのないリポジトリで、実行前のコミットに失敗する問題を修正
- 結果コミットのメッセージの合計スコアが `1.2163593e+07` のような表記になる問題を修正
- 非常に大きなリポジトリで、ソースコードのコピーや差分表示に失敗することがある問題を修正
- 3 つ以上を比較していても、コミットの記録がある実行が 2 つなら差分を表示できるように修正
- 比較グラフのツールチップに、入力の特徴量と標準エラーの変数が表示されない問題を修正
- フィルタを使うと、実行していない Seed が失敗の数に入らず、SubRank も表示されないことがある問題を修正
- ビジュアライザが参照するファイルをサーバーが 403 で断ると、ビジュアライザ全体を開けない問題を修正
- 古い形式の `meta.json` が壊れていると、結果の一覧全体を読み込めない問題を修正

## [0.5.0-beta.1] - 2026-07-06

### Added

- develop ブランチ向け pre-release バージョン運用（Marketplace の Pre-Release チャンネル公開用）

## [0.4.1] - 2026-07-06

- Initial release