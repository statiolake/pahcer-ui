import * as vscode from 'vscode';
import { runCommand } from './commands';

function quote(value: string): vscode.ShellQuotedString {
  return { value, quoting: vscode.ShellQuoting.Strong };
}

/** Runs pahcer as a VS Code task, so its output shows in the terminal panel. */
export class PahcerAdapter {
  constructor(private readonly workspaceRoot: string) {}

  /** A binary that cannot be launched is "not installed"; pahcer failing is an error. */
  async isInstalled(): Promise<boolean> {
    try {
      await runCommand(this.workspaceRoot, 'pahcer', ['--version']);
      return true;
    } catch (error) {
      const code = (error as NodeJS.ErrnoException).code;
      if (code === 'ENOENT' || code === 'EACCES') {
        return false;
      }
      throw error;
    }
  }

  run(settingFile: string, freezeBestScores: boolean): Promise<void> {
    const args = ['run'];
    if (settingFile) {
      args.push('--setting-file', settingFile);
    }
    if (freezeBestScores) {
      args.push('--freeze-best-scores');
    }
    return this.executeTask('Pahcer Run', args);
  }

  init(request: {
    problemName: string;
    objective: string;
    language: string;
    isInteractive: boolean;
  }): Promise<void> {
    const args = [
      'init',
      '--problem',
      request.problemName,
      '--objective',
      request.objective,
      '--lang',
      request.language,
    ];
    if (request.isInteractive) {
      args.push('--interactive');
    }
    return this.executeTask('Pahcer Init', args);
  }

  private async executeTask(name: string, args: string[]): Promise<void> {
    const task = new vscode.Task(
      { type: 'pahcer', task: name },
      vscode.TaskScope.Workspace,
      name,
      'pahcer',
      new vscode.ShellExecution('pahcer', args.map(quote), { cwd: this.workspaceRoot }),
    );
    task.presentationOptions = {
      reveal: vscode.TaskRevealKind.Always,
      focus: false,
      panel: vscode.TaskPanelKind.Shared,
      showReuseMessage: false,
      clear: false,
    };

    const execution = await vscode.tasks.executeTask(task);
    await new Promise<void>((resolve, reject) => {
      const disposable = vscode.tasks.onDidEndTaskProcess((event) => {
        if (event.execution !== execution) {
          return;
        }
        disposable.dispose();
        if (event.exitCode) {
          reject(new Error(`pahcer ${args[0]} が終了コード ${event.exitCode} で失敗しました`));
        } else {
          resolve();
        }
      });
    });
  }
}
