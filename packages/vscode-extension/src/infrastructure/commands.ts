import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

/**
 * Runs a command and returns its stdout. Failure carries stderr in its message.
 * 大きなリポジトリの git ls-tree などは出力も大きいので、量に上限を設けない。
 */
export async function runCommand(cwd: string, command: string, args: string[]): Promise<string> {
  const { stdout } = await execFileAsync(command, args, {
    cwd,
    maxBuffer: Number.POSITIVE_INFINITY,
  });
  return stdout;
}
