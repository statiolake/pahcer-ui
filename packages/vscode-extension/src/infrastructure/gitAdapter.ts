import { runCommand } from './commands';

/** Runs git for the core. */
export class GitAdapter {
  constructor(private readonly workspaceRoot: string) {}

  private git(...args: string[]): Promise<string> {
    return runCommand(this.workspaceRoot, 'git', args);
  }

  /** Any failure, a missing git included, means Git integration is unavailable. */
  async isRepository(): Promise<boolean> {
    return this.git('rev-parse', '--git-dir').then(
      () => true,
      () => false,
    );
  }

  async commitAll(message: string): Promise<string> {
    await this.git('add', '.');
    // 終了コード 1 は「変更がある」、それ以外は失敗。HEAD と比べる diff-index と
    // 違い、まだコミットのないリポジトリでも答えられる。
    await this.git('diff', '--cached', '--quiet').catch(async (error: { code?: unknown }) => {
      if (error.code !== 1) {
        throw error;
      }
      await this.git('commit', '-m', message);
    });
    return (await this.git('rev-parse', 'HEAD')).trim();
  }

  async filesAt(commitHash: string): Promise<string[]> {
    return (await this.git('ls-tree', '-r', '--name-only', commitHash)).split('\n').filter(Boolean);
  }

  fileContentAt(commitHash: string, file: string): Promise<string> {
    return this.git('show', `${commitHash}:${file}`);
  }

  async changedTextFiles(older: string, newer: string): Promise<string[]> {
    return (await this.git('diff', '--numstat', older, newer))
      .split('\n')
      .map((line) => line.split('\t'))
      .filter((parts) => parts.length >= 3 && !(parts[0] === '-' && parts[1] === '-'))
      .map((parts) => parts.slice(2).join('\t'));
  }

  patch(older: string, newer: string, file: string): Promise<string> {
    return this.git('diff', '--no-ext-diff', older, newer, '--', file);
  }
}
