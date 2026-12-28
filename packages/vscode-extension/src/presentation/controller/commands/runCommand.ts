import * as vscode from 'vscode';
import type { PahcerCore } from '../../../core/pahcerCore';
import type { PahcerTreeViewController } from '../pahcerTreeViewController';

/**
 * pahcer run コマンドハンドラ
 */
export function runCommand(
  core: PahcerCore,
  treeViewController: PahcerTreeViewController,
): () => Promise<void> {
  return async () => {
    try {
      const result = await core.run({ freezeBestScores: false });

      // ユースケースからのメッセージを表示
      for (const message of result.messages) {
        vscode.window.showInformationMessage(message);
      }
    } catch (error) {
      console.error(error);
      const errorMessage = error instanceof Error ? error.message : String(error);
      vscode.window.showErrorMessage(`実行に失敗しました: ${errorMessage}`);
    } finally {
      // 失敗しても、途中までの出力が新しい実行として増えていることがある。
      treeViewController.refresh();
    }
  };
}
