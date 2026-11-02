import * as fs from 'node:fs';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import * as path from 'node:path';

/** What only the embedder can do. Arguments and results cross as JSON text. */
export type CoreHost = Record<string, (argumentsJson: string) => Promise<string>>;

export type CoreCall = (method: string, argumentJson: string) => Promise<string>;

type CoreFactory = (root: string, workspaceName: string, host: CoreHost) => CoreCall;

type Bootstrap = typeof globalThis & {
  fs?: unknown;
  Go?: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  __pahcerCoreReady?: (create: CoreFactory) => void;
};

let create: CoreFactory | undefined;

/**
 * Starts the Go core once. Go's runtime reads its fs from a global when it
 * starts; the extension host is shared with other extensions, so the globals
 * are only there for that moment.
 *
 * @param distDir the directory holding core.wasm and wasm_exec.js
 */
export async function startCore(distDir: string): Promise<void> {
  if (create) {
    return;
  }
  const bootstrap = globalThis as Bootstrap;
  const hadFs = 'fs' in bootstrap;
  bootstrap.fs ??= fs;
  try {
    createRequire(path.join(distDir, 'loader.js'))('./wasm_exec.js');
    const Go = bootstrap.Go;
    if (!Go) {
      throw new Error('wasm_exec.js did not define Go');
    }
    const go = new Go();
    const { instance } = await WebAssembly.instantiate(
      readFileSync(path.join(distDir, 'core.wasm')),
      go.importObject,
    );
    // main() may wait on the event loop before it registers the factory.
    const factory = await new Promise<CoreFactory>((resolve, reject) => {
      bootstrap.__pahcerCoreReady = (created) => resolve(created);
      void go
        .run(instance)
        .then(() => reject(new Error('The Pahcer core exited unexpectedly')), reject);
    });
    create = factory;
  } finally {
    delete bootstrap.Go;
    delete bootstrap.__pahcerCoreReady;
    if (!hadFs) {
      delete bootstrap.fs;
    }
  }
}

/** A workspace's use cases, as JSON text. */
export function createCoreCall(root: string, workspaceName: string, host: CoreHost): CoreCall {
  if (!create) {
    throw new Error('startCore has not completed');
  }
  return create(root, workspaceName, host);
}
