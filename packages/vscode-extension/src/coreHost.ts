import type { CoreHost } from './core/loadCore';
import { GitAdapter } from './infrastructure/gitAdapter';
import { PahcerAdapter } from './infrastructure/pahcerAdapter';
import type { AppUIConfig } from './presentation/appUIConfig';
import {
  confirmGitIntegration,
  confirmUseDetectedTester,
} from './presentation/controller/confirmations';

/**
 * What the Go core cannot do under WASM (run commands) or what belongs to the
 * editor (settings, dialogs). Arguments and results cross as JSON.
 */
export function createCoreHost(workspaceRoot: string, appUIConfig: AppUIConfig): CoreHost {
  const git = new GitAdapter(workspaceRoot);
  const pahcer = new PahcerAdapter(workspaceRoot);

  // biome-ignore lint/suspicious/noExplicitAny: the core guarantees each method's argument shape
  const method = (fn: (...args: any[]) => Promise<unknown>) => async (argumentsJson: string) =>
    JSON.stringify((await fn(...JSON.parse(argumentsJson))) ?? null);

  return {
    pahcerIsInstalled: method(() => pahcer.isInstalled()),
    pahcerRun: method((settingFile, freeze) => pahcer.run(settingFile, freeze)),
    pahcerInit: method((request) => pahcer.init(request)),
    gitIsRepository: method(() => git.isRepository()),
    gitCommitAll: method((message) => git.commitAll(message)),
    gitFilesAt: method((hash) => git.filesAt(hash)),
    gitFileContentAt: method((hash, file) => git.fileContentAt(hash, file)),
    gitChangedTextFiles: method((older, newer) => git.changedTextFiles(older, newer)),
    gitPatch: method((older, newer, file) => git.patch(older, newer, file)),
    gitIntegrationGet: method(() => appUIConfig.gitIntegration()),
    gitIntegrationSet: method((enabled) => appUIConfig.setGitIntegration(enabled)),
    confirmGitIntegration: method(() => confirmGitIntegration()),
    confirmUseDetected: method((selected, detected) =>
      confirmUseDetectedTester(selected, detected),
    ),
  };
}
