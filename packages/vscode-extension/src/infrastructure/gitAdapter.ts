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
    // diff-index answers "there are changes" with exit code 1; others are failures.
    // ワークスペースはもっと大きなリポジトリの一部のことがある。その外の変更は、
    // 数えることもコミットすることもしない。
    await this.git('diff-index', '--quiet', '--cached', 'HEAD', '--', '.').catch(
      async (error: { code?: unknown }) => {
        if (error.code !== 1) {
          throw error;
        }
        await this.git('commit', '-m', message, '--', '.');
      },
    );
    return (await this.git('rev-parse', 'HEAD')).trim();
  }

  // ファイルの名前はどれもワークスペースからの相対パスで扱う。

  async filesAt(commitHash: string): Promise<string[]> {
    return (await this.git('ls-tree', '-r', '--name-only', commitHash)).split('\n').filter(Boolean);
  }

  fileContentAt(commitHash: string, file: string): Promise<string> {
    return this.git('show', `${commitHash}:./${file}`);
  }

  async changedTextFiles(older: string, newer: string): Promise<string[]> {
    return (await this.git('diff', '--numstat', '--no-renames', '--relative', older, newer))
      .split('\n')
      .map((line) => line.split('\t'))
      .filter((parts) => parts.length >= 3 && !(parts[0] === '-' && parts[1] === '-'))
      .map((parts) => parts.slice(2).join('\t'));
  }

  patch(older: string, newer: string, file: string): Promise<string> {
    return this.git('diff', '--no-ext-diff', '--relative', older, newer, '--', file);
  }
}
