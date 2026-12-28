import * as path from 'node:path';
import * as vscode from 'vscode';
import { startCore } from './core/loadCore';
import { PahcerCore } from './core/pahcerCore';
import { createCoreHost } from './coreHost';
import { AppUIConfig } from './presentation/appUIConfig';
import { addCommentCommand } from './presentation/controller/commands/addCommentCommand';
import { changeSortOrderCommand } from './presentation/controller/commands/changeSortOrderCommand';
import { copySourceCommand } from './presentation/controller/commands/copySourceCommand';
import { initializeCommand } from './presentation/controller/commands/initializeCommand';
import {
  openErrorFileCommand,
  openInputFileCommand,
  openOutputFileCommand,
} from './presentation/controller/commands/openFileCommand';
import { openGitHubCommand } from './presentation/controller/commands/openGitHubCommand';
import { refreshCommand } from './presentation/controller/commands/refreshCommand';
import { runCommand } from './presentation/controller/commands/runCommand';
import { runWithOptionsCommand } from './presentation/controller/commands/runWithOptionsCommand';
import { showDiffCommand } from './presentation/controller/commands/showDiffCommand';
import { showResultsNotFoundErrorCommand } from './presentation/controller/commands/showResultsNotFoundErrorCommand';
import { showVisualizerCommand } from './presentation/controller/commands/showVisualizerCommand';
import {
  switchToExecutionCommand,
  switchToSeedCommand,
} from './presentation/controller/commands/switchModeCommand';
import { ComparisonViewController } from './presentation/controller/comparisonViewController';
import { InitializationWebViewController } from './presentation/controller/initializationWebViewController';
import { PahcerTreeViewController } from './presentation/controller/pahcerTreeViewController';
import { RunOptionsWebViewController } from './presentation/controller/runOptionsWebViewController';
import { VisualizerViewController } from './presentation/controller/visualizerViewController';
import { TreeItemBuilder } from './presentation/view/treeView/treeItemBuilder';
import { VSCodeUIContext } from './presentation/vscodeUIContext';

/**
 * コントローラー（ビューコントローラー）の集合
 */
interface Controllers {
  treeViewController: PahcerTreeViewController;
  visualizerViewController: VisualizerViewController;
  comparisonViewController: ComparisonViewController;
}

/**
 * コントローラーを初期化
 */
async function initializeControllers(
  context: vscode.ExtensionContext,
  appUIConfig: AppUIConfig,
  core: PahcerCore,
): Promise<Controllers> {
  return {
    treeViewController: new PahcerTreeViewController(appUIConfig, core, new TreeItemBuilder()),
    visualizerViewController: new VisualizerViewController(
      context,
      core,
      await core.visualizerDir(),
    ),
    comparisonViewController: new ComparisonViewController(context, core),
  };
}

/**
 * 初期化ビューを登録
 */
function registerInitializationView(
  context: vscode.ExtensionContext,
  vscodeUIContext: VSCodeUIContext,
  core: PahcerCore,
): vscode.Disposable {
  const webViewController = new InitializationWebViewController(context, vscodeUIContext, core);

  return vscode.window.registerWebviewViewProvider('pahcerInitialization', webViewController);
}

/**
 * TreeViewを登録
 */
async function registerTreeView(
  appUIConfig: AppUIConfig,
  vscodeUIContext: VSCodeUIContext,
  controllers: Controllers,
  core: PahcerCore,
): Promise<vscode.TreeView<unknown>> {
  const treeView = vscode.window.createTreeView('pahcerResults', {
    treeDataProvider: controllers.treeViewController,
    showCollapseAll: true,
    canSelectMany: false,
  });

  // グループモードを初期化する
  const mode = await appUIConfig.groupingMode();
  await vscodeUIContext.setGroupingMode(mode);

  // Handle checkbox state changes
  treeView.onDidChangeCheckboxState(async (e) => {
    for (const [item] of e.items) {
      if (item.executionId) {
        controllers.treeViewController.toggleCheckbox(item.executionId);
      }
    }

    // Auto-show comparison view when checkboxes change
    const checkedResults = controllers.treeViewController.getCheckedResults();
    await controllers.comparisonViewController.showComparison(checkedResults);

    // Update context for diff button visibility
    await vscodeUIContext.setCanShowDiff(
      (await core.diffResolve(checkedResults)).status === 'shown',
    );
  });

  return treeView;
}

/**
 * 実行オプションビューを登録
 */
function registerRunOptionsView(
  context: vscode.ExtensionContext,
  vscodeUIContext: VSCodeUIContext,
  core: PahcerCore,
): vscode.Disposable {
  const runOptionsWebViewProvider = new RunOptionsWebViewController(context, vscodeUIContext, core);

  // Initialize context (show TreeView by default)
  vscodeUIContext.setShowRunOptions(false);

  return vscode.window.registerWebviewViewProvider('pahcerRunOptions', runOptionsWebViewProvider);
}

/**
 * すべてのコマンドを登録
 */
function registerCommands(
  appUIConfig: AppUIConfig,
  vscodeUIContext: VSCodeUIContext,
  controllers: Controllers,
  core: PahcerCore,
  workspaceRoot: string,
): vscode.Disposable[] {
  // Initialize grouping context update function
  const updateGroupingContext = async () => {
    const mode = await appUIConfig.groupingMode();
    await vscodeUIContext.setGroupingMode(mode);
  };

  return [
    vscode.commands.registerCommand('pahcer-ui.openGitHub', openGitHubCommand()),
    vscode.commands.registerCommand('pahcer-ui.initialize', initializeCommand(vscodeUIContext)),
    vscode.commands.registerCommand(
      'pahcer-ui.refresh',
      refreshCommand(controllers.treeViewController),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.run',
      runCommand(core, controllers.treeViewController),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.runWithOptions',
      runWithOptionsCommand(vscodeUIContext),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.changeSortOrder',
      changeSortOrderCommand(appUIConfig, controllers.treeViewController),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.switchToSeed',
      switchToSeedCommand(appUIConfig, controllers.treeViewController, updateGroupingContext),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.switchToExecution',
      switchToExecutionCommand(appUIConfig, controllers.treeViewController, updateGroupingContext),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.showVisualizer',
      showVisualizerCommand(controllers.visualizerViewController),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.showResultsNotFoundError',
      showResultsNotFoundErrorCommand(),
    ),
    vscode.commands.registerCommand(
      'pahcer-ui.addComment',
      addCommentCommand(core, controllers.treeViewController),
    ),
    vscode.commands.registerCommand('pahcer-ui.openInputFile', openInputFileCommand(core)),
    vscode.commands.registerCommand('pahcer-ui.openOutputFile', openOutputFileCommand(core)),
    vscode.commands.registerCommand('pahcer-ui.openErrorFile', openErrorFileCommand(core)),
    vscode.commands.registerCommand(
      'pahcer-ui.showDiff',
      showDiffCommand(controllers.treeViewController, core, workspaceRoot),
    ),
    vscode.commands.registerCommand('pahcer-ui.copySource', copySourceCommand(core)),
  ];
}

export async function activate(context: vscode.ExtensionContext) {
  // Get workspace root
  const workspaceRoot = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;

  if (!workspaceRoot) {
    return;
  }

  // UI を初期化する
  const appUIConfig = new AppUIConfig();
  const vscodeUIContext = new VSCodeUIContext();
  await vscodeUIContext.setShowInitialization(false);

  // Start the Go core
  const workspaceName = vscode.workspace.workspaceFolders?.[0]?.name ?? '';
  await startCore(path.join(context.extensionPath, 'dist'));
  const core = new PahcerCore(
    workspaceRoot,
    workspaceName,
    createCoreHost(workspaceRoot, appUIConfig),
  );
  try {
    await vscodeUIContext.setPahcerStatus(await core.status());
  } catch (error) {
    // 設定ファイルが読めないときなど。ここで止めるとビューもコマンドも登録されず、
    // 直したあとも使えない。理由はツリーが読み込みのたびに確かめて表示する。
    console.error('Failed to check the pahcer status:', error);
  }

  const controllers = await initializeControllers(context, appUIConfig, core);

  // Register all views
  const initializationView = registerInitializationView(context, vscodeUIContext, core);
  const treeView = await registerTreeView(appUIConfig, vscodeUIContext, controllers, core);
  const runOptionsView = registerRunOptionsView(context, vscodeUIContext, core);

  // Register all commands
  const commands = registerCommands(appUIConfig, vscodeUIContext, controllers, core, workspaceRoot);

  // Add all disposables to context
  context.subscriptions.push(initializationView, treeView, runOptionsView, ...commands);
}

export function deactivate() {}
