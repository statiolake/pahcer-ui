import type { CaseFileKind } from '@pahcer/protocol/pahcerUIState';
import * as vscode from 'vscode';
import type { PahcerCore } from '../../../core/pahcerCore';
import type { PahcerTreeItem } from '../pahcerTreeViewController';

function openCaseFileCommand(
  core: PahcerCore,
  kind: CaseFileKind,
): (item: PahcerTreeItem) => Promise<void> {
  return async (item) => {
    if (item.seed == null || (kind !== 'input' && !item.executionId)) {
      return;
    }
    const path = await core.caseFilePath(kind, item.seed, item.executionId);
    const uri = vscode.Uri.file(path);
    try {
      // vscode.open は存在しないファイルでも失敗しないので、先に確かめる。
      await vscode.workspace.fs.stat(uri);
      // openTextDocument は 50 MB を超えるファイルを拡張機能に渡せず失敗する。
      // vscode.open はエディタが直接開くので、大きさの制限を受けない。
      await vscode.commands.executeCommand('vscode.open', uri);
    } catch (e) {
      vscode.window.showErrorMessage(`ファイルを開けませんでした: ${path}: ${e}`);
    }
  };
}

export const openInputFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'input');
export const openOutputFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'output');
export const openErrorFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'error');
