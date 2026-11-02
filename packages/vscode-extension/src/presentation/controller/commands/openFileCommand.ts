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
    try {
      await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(path));
    } catch (e) {
      vscode.window.showErrorMessage(`ファイルを開けませんでした: ${path}: ${e}`);
    }
  };
}

export const openInputFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'input');
export const openOutputFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'output');
export const openErrorFileCommand = (core: PahcerCore) => openCaseFileCommand(core, 'error');
