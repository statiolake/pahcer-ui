import * as vscode from 'vscode';
import type { PahcerCore } from '../../../core/pahcerCore';
import type { PahcerTreeViewController } from '../pahcerTreeViewController';

const MAX_DIFF_FILES = 3;

/**
 * チェックされた2つの結果の差分を表示
 */
export function showDiffCommand(
  treeViewController: PahcerTreeViewController,
  core: PahcerCore,
  workspaceRoot: string,
): () => Promise<void> {
  return async () => {
    try {
      const resolved = await core.diffResolve(treeViewController.getCheckedResults());
      if (resolved.status === 'invalidSelection') {
        vscode.window.showErrorMessage('コミットハッシュを持つ実行結果を2つ選択してください');
        return;
      }
      if (resolved.status !== 'shown') {
        vscode.window.showErrorMessage('選択された結果にコミットハッシュがありません');
        return;
      }
      const files = await core.diffChangedFiles(resolved);
      if (files.length === 0) {
        vscode.window.showInformationMessage('表示対象の変更ファイルはありません');
      } else if (files.length > MAX_DIFF_FILES) {
        vscode.window.showErrorMessage(
          `変更ファイルが多すぎます（${files.length}個）。差分表示は${MAX_DIFF_FILES}個以下のファイルでのみ利用できます。`,
        );
      } else {
        await showDiffInEditor(workspaceRoot, files, resolved.older, resolved.newer);
      }
    } catch (error) {
      vscode.window.showErrorMessage(`差分表示に失敗しました: ${error}`);
    }
  };
}

/** Opens one editor diff per file, through VS Code's git content provider. */
async function showDiffInEditor(
  workspaceRoot: string,
  files: string[],
  older: { commitHash: string; title: string },
  newer: { commitHash: string; title: string },
): Promise<void> {
  for (const file of files) {
    const fileUri = vscode.Uri.file(`${workspaceRoot}/${file}`);
    const at = (ref: string) =>
      fileUri.with({ scheme: 'git', query: JSON.stringify({ ref, path: fileUri.fsPath }) });
    await vscode.commands.executeCommand(
      'vscode.diff',
      at(older.commitHash),
      at(newer.commitHash),
      `${file} (${older.title} ↔ ${newer.title})`,
      { preview: false },
    );
  }
}
