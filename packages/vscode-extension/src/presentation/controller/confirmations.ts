import * as vscode from 'vscode';

/** Asks whether to enable Git integration, the first time it matters. */
export async function confirmGitIntegration(): Promise<boolean> {
  const result = await vscode.window.showWarningMessage(
    'Pahcer UIでGit統合を有効にしますか？',
    {
      modal: true,
      detail:
        '有効にすると、テスト実行前に自動的にコミットを作成し、後でバージョン間の差分を確認できます。\n\n' +
        '⚠️ 注意: ワークスペース内のすべての変更ファイルが自動的にコミットされます。' +
        '.gitignoreを注意深く確認し、コミットしたくないファイルが除外されていることを確認してください。',
    },
    { title: '有効にする' },
    { title: '無効にする', isCloseAffordance: true },
  );
  return result?.title === '有効にする';
}

/** Asks whether to follow the tester's detected type over the user's choice. */
export async function confirmUseDetectedTester(
  userSelectedInteractive: boolean,
  testerSeemsInteractive: boolean,
): Promise<boolean> {
  const detectedType = testerSeemsInteractive ? 'インタラクティブ問題' : '非インタラクティブ問題';
  const userSelectedType = userSelectedInteractive ? 'インタラクティブ' : '非インタラクティブ';
  const answer = await vscode.window.showWarningMessage(
    '検出されたインタラクティブ設定に変更しますか？',
    {
      modal: true,
      detail:
        `ダウンロードされたローカルテスターの構成から、指定と異なる問題タイプが検出されました。\n\n` +
        `指定された問題タイプ: ${userSelectedType}\n` +
        `検出された問題タイプ: ${detectedType}\n\n` +
        `検出された問題タイプで続けますか？`,
    },
    { title: testerSeemsInteractive ? 'インタラクティブに変更' : '非インタラクティブに変更' },
    { title: 'このまま続行', isCloseAffordance: true },
  );
  return answer !== undefined && answer.title !== 'このまま続行';
}
