import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

/** Runs a command and returns its stdout. Failure carries stderr in its message. */
export async function runCommand(cwd: string, command: string, args: string[]): Promise<string> {
  const { stdout } = await execFileAsync(command, args, { cwd, maxBuffer: 1024 * 1024 * 20 });
  return stdout;
}
