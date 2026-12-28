# Pahcer UI for VS Code

AtCoder Heuristic Contest (AHC) のローカルテスト並列実行ツール「pahcer」の VS Code 拡張機能です。

## 機能

### テスト実行結果の表示

- pahcer で実行したテストケースの結果をツリービューで表示
- 実行結果を自動取得
- AC/WA の状態、スコア、相対スコア、実行時間を表示
- 実行結果は自動的にリフレッシュ

### 表示モードの切り替え

ツールバーのトグルボタンで 2 つの表示モードを切り替え可能:

- **実行ごと**: 各実行をグループ化し、その下に個別のテストケースを表示
- **Seed ごと**: 各 Seed をグループ化し、その下に複数回の実行結果を表示

### テスト実行

- ツールバーの「Run」ボタンから `pahcer run` を実行
- VS Code のターミナルで実行過程を確認可能
- 実行結果は自動的にパネルに反映

### ビジュアライザ連携

- テストケースをクリックすると AtCoder 公式ビジュアライザで表示
- 初回クリック時にビジュアライザの URL を入力
- ビジュアライザと依存ファイルを自動ダウンロード・キャッシュ
- seed、input、output を自動セット
- 各実行の出力ファイルを `.pahcer-ui/results/result_${id}/` に保存し、過去の実行結果も確認可能

## 必要要件

- [pahcer](https://github.com/terry-u16/pahcer) がインストールされていること
- `pahcer init` が実行済みであること
- npm がインストールされていること（開発時）

## 使い方

1. AtCoder のコンテストディレクトリで VS Code を開く
2. サイドバーに表示される Pahcer アイコンをクリック
3. ツールバーの「Run」ボタンでテストを実行
4. テストケースをクリックしてビジュアライザで確認
5. トグルボタンで表示モードを切り替え

## スタンドアロン版 (macOS)

VS Code を使わずに、同じ機能を軽量なネイティブアプリとして開けます。Go の単一バイナリで、画面は OS の WebView (WKWebView) です。

```bash
# C ツールチェーン (Xcode Command Line Tools) が必要です
go install github.com/statiolake/vscode-pahcer-ui/cmd/pahcer-ui@develop

pahcer-ui                  # カレントディレクトリ (pahcer_config.toml を親方向に探索)
pahcer-ui path/to/contest  # 指定ディレクトリ
pahcer-ui --no-window      # ウィンドウを開かず、ブラウザ用の URL を表示
```

- 常駐アプリが 1 つだけ動き、ワークスペースごとに 1 ウィンドウを開きます。同じワークスペースをもう一度開くと、既存のウィンドウが前面に出ます。
- ⌘W でウィンドウを閉じてもアプリは残ります。⌘Q で終了します。⌘O でフォルダを開けます。
- ⌘R でテストを実行、⌘⇧R で結果を更新します。
- 実行には `pahcer` が PATH に必要です。

開発時は `npm run standalone -- path/to/contest` で、画面をビルドしてから起動できます。画面のバンドルは `internal/server/assets/app.js` にコミットされています。`packages/standalone/src/renderer` を変更したら `npm run standalone:build` で更新してください。

## DevHub の拡張機能

DevHub の中で、テストの実行、結果の比較、ビジュアライザの表示ができます。macOS と Linux のほか、コンテナーや ssh の先のワークスペースでも動きます。`pahcer` は、ワークスペースのある側の PATH に必要です。

- DevHub の設定の「拡張機能」で `statiolake/pahcer-ui` と版を指定してインストールします (`devhub-extension.tgz` の付いたリリースが必要です)。
- 開くフォルダは、コンテストのフォルダでも、その上のフォルダでもかまいません。いくつかあれば、左上の名前から切り替えます。
- 信頼していないフォルダでは何も実行しません。
- ケースを開いているときは、`j` と `k` で次と前の seed へ移り、`q` で戻ります。
- 実行中にページを閉じても、実行は最後まで続きます。開き直すと続きが見えます。

`npm run devhub:build` (Go が必要) でリポジトリの直下に `devhub-extension.tgz` ができます。リリースのタグは `packages/devhub-extension/manifest.json` の `version` に `v` を付けたものにします。

## ディレクトリ構造

```
.
├── pahcer/
│   └── json/
│       └── result_*.json    # テスト実行結果
├── tools/
│   ├── in/                  # 入力ファイル
│   ├── out/                 # 出力ファイル（最新実行）
│   └── err/                 # エラーファイル（最新実行）
└── .pahcer-ui/
    ├── results/             # 実行結果の保存先
    │   └── result_*/
    │       ├── out/         # 各実行の出力ファイル
    │       └── err/         # 各実行のエラーファイル
    └── visualizer/          # ビジュアライザのダウンロード先
        └── *.html           # ビジュアライザファイル
```

## 開発

```bash
# 依存関係のインストール
npm install

# ビルド (Go が必要)
npm run compile

# テスト
npm test

# 拡張機能のデバッグ実行
F5 キーを押す
```

## ライセンス

MIT
