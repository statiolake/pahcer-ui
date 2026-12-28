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

    // すぐ終わるタスクを逃さないよう、始める前から待ち受ける。プロセスを起動
    // できなかったときは onDidEndTask だけが来る。
    const ended = new Map<vscode.TaskExecution, number | undefined>();
    let notify = () => {};
    const record = (execution: vscode.TaskExecution, exitCode?: number) => {
      if (!ended.has(execution)) {
        ended.set(execution, exitCode);
        notify();
      }
    };
    const listeners = [
      vscode.tasks.onDidEndTaskProcess((event) => record(event.execution, event.exitCode)),
      vscode.tasks.onDidEndTask((event) => record(event.execution)),
    ];
    try {
      const execution = await vscode.tasks.executeTask(task);
      if (!ended.has(execution)) {
        await new Promise<void>((resolve) => {
          notify = () => {
            if (ended.has(execution)) {
              resolve();
            }
          };
        });
      }
      // ターミナルを閉じて止めたときなどは終了コードがない。結果が書かれたかは
      // コアが確かめるので、ここでは失敗と決めつけない。
      const exitCode = ended.get(execution);
      if (exitCode) {
        throw new Error(`pahcer ${args[0]} が終了コード ${exitCode} で終わりました`);
      }
    } finally {
      for (const listener of listeners) {
        listener.dispose();
      }
    }
  }
}
