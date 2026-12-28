import { type ChildProcess, spawn } from 'node:child_process';
import { join } from 'node:path';
import { createInterface } from 'node:readline';

/** このマシンで動く pahcer-core の場所。Go を入れていない場所でも動くように同梱する。 */
export function programOf(directory: string, platform: string, arch: string): string {
  const os = platform === 'darwin' || platform === 'linux' ? platform : undefined;
  const cpu = arch === 'x64' ? 'amd64' : arch === 'arm64' ? 'arm64' : undefined;
  if (os === undefined || cpu === undefined) {
    throw new Error(
      `Pahcer UI は macOS と Linux (x64、arm64) で動きます。ここは ${platform}-${arch} です。`,
    );
  }
  return join(directory, 'bin', `${os}-${cpu}`, 'pahcer-core');
}

export interface CorePorts {
  readonly program: string;
  readonly folder: string;
  readonly onEvent: (name: string, root: string, data: unknown) => void;
  readonly log: { info(text: string): void; error(text: string): void };
}

interface Waiting {
  resolve(body: unknown): void;
  reject(error: Error): void;
}

interface Running {
  readonly child: ChildProcess;
  readonly waiting: Map<number, Waiting>;
}

const STDERR_LINES = 20;

/**
 * 子のプロセスとして動く pahcer-core。処理はすべてその中にあり、ここは標準入出力の
 * JSON の行を運ぶだけ。最初の要求で始め、落ちたら待っている要求に理由を返して、
 * 次の要求でまた始める。
 */
export class Core {
  readonly #ports: CorePorts;
  #running: Running | undefined;
  #nextId = 1;

  constructor(ports: CorePorts) {
    this.#ports = ports;
  }

  request(root: string, method: string, path: string, body?: unknown): Promise<unknown> {
    const running = this.#start();
    const id = this.#nextId++;
    const answer = new Promise<unknown>((resolve, reject) => {
      running.waiting.set(id, { resolve, reject });
    });
    running.child.stdin?.write(`${JSON.stringify({ id, root, method, path, body })}\n`);
    return answer;
  }

  /** 標準入力を閉じる。走っているテストは終わるまで続き、次につないだとき続きが見える。 */
  close(): void {
    const running = this.#running;
    this.#running = undefined;
    running?.child.stdin?.end();
  }

  #start(): Running {
    if (this.#running !== undefined) {
      return this.#running;
    }
    const { program, folder, log } = this.#ports;
    // 解答が Node で書かれていても、この拡張機能の制限を受けないようにする。
    const { NODE_OPTIONS: _, ...env } = process.env;
    const child = spawn(program, ['-folder', folder], {
      cwd: folder,
      env,
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    const running: Running = { child, waiting: new Map() };
    this.#running = running;

    const stderr: string[] = [];
    const end = (reason: string): void => {
      if (this.#running === running) {
        this.#running = undefined;
        log.error(reason);
      }
      for (const one of running.waiting.values()) {
        one.reject(new Error(reason));
      }
      running.waiting.clear();
    };
    child.on('error', (error) =>
      end(`Pahcer UI の処理 (${program}) を始められませんでした: ${error.message}`),
    );
    child.on('close', (code, signal) => {
      const how = signal === null ? `終了コード ${code}` : signal;
      end(`Pahcer UI の処理が止まりました (${how})。${stderr.join('\n')}`.trim());
    });
    // 相手が終わっていれば書き込みは失敗する。理由は close が伝える。
    child.stdin?.on('error', () => undefined);
    if (child.stderr !== null) {
      createInterface({ input: child.stderr }).on('line', (line) => {
        log.info(line);
        stderr.push(line);
        stderr.splice(0, stderr.length - STDERR_LINES);
      });
    }
    if (child.stdout !== null) {
      createInterface({ input: child.stdout }).on('line', (line) => this.#read(running, line));
    }
    return running;
  }

  #read(running: Running, line: string): void {
    const message = JSON.parse(line) as {
      type: string;
      id?: number;
      status?: number;
      body?: unknown;
      name?: string;
      root?: string;
      data?: unknown;
    };
    if (message.type === 'event') {
      this.#ports.onEvent(message.name ?? '', message.root ?? '', message.data);
      return;
    }
    if (message.type !== 'response' || message.id === undefined) {
      return;
    }
    const waiting = running.waiting.get(message.id);
    running.waiting.delete(message.id);
    if (message.status === 200) {
      waiting?.resolve(message.body ?? null);
      return;
    }
    const reason = (message.body as { error?: unknown } | undefined)?.error;
    waiting?.reject(
      new Error(typeof reason === 'string' ? reason : `要求に失敗しました (${message.status})`),
    );
  }
}
