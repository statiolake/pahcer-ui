// Runs the tree use case three ways on a workspace and compares the results:
// the existing TypeScript core, native Go, and Go WASM with TypeScript adapters.
// usage: node dist/spike/compareTree.js <workspace> <treedump binary> <core.wasm> <wasm_exec.js>
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { ExecutionRepository } from '@pahcer/node-adapters/infrastructure/executionRepository';
import { PahcerConfigRepository } from '@pahcer/node-adapters/infrastructure/pahcerConfigRepository';
import { createPahcerRuntime } from '@pahcer/node-adapters/infrastructure/pahcerRuntime';
import { TestCaseSummaryQueryService } from '@pahcer/node-adapters/infrastructure/testCaseSummaryQueryService';

declare const Go: new () => {
  importObject: WebAssembly.Imports;
  run(i: WebAssembly.Instance): Promise<void>;
};
declare const createPahcerCore: (host: object) => { loadTree(): Promise<string> };

async function main() {
  const [workspace, treedump, wasmPath, wasmExecPath] = process.argv.slice(2);

  const tsData = await createPahcerRuntime(workspace).tree.load();
  const ts = JSON.parse(
    JSON.stringify({ ...tsData, bestScores: Object.fromEntries(tsData.bestScores) }),
  );

  let started = performance.now();
  const native = JSON.parse(execFileSync(treedump, [workspace], { maxBuffer: 1 << 28 }).toString());
  console.log(`native: ${(performance.now() - started).toFixed(0)}ms`);

  createRequire(__filename)(wasmExecPath);
  started = performance.now();
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
  void go.run(instance);
  console.log(`wasm startup: ${(performance.now() - started).toFixed(0)}ms`);

  const executions = new ExecutionRepository(workspace);
  const config = new PahcerConfigRepository(workspace);
  const summaries = new TestCaseSummaryQueryService(workspace);
  const core = createPahcerCore({
    findAllExecutions: async () =>
      JSON.stringify(
        (await executions.findAll()).map((e) => ({
          id: e.id,
          startTimeMillis: e.startTime.valueOf(),
          comment: e.comment,
          tagName: e.tagName,
          commitHash: e.commitHash,
        })),
      ),
    findNormalConfig: async () => {
      const found = await config.findById('normal');
      return JSON.stringify(found ? { objective: found.objective } : null);
    },
    findTestCaseSummaries: async (id: string) =>
      JSON.stringify(await summaries.findByExecutionId(id)),
  });

  started = performance.now();
  const wasm = JSON.parse(await core.loadTree());
  console.log(`wasm load: ${(performance.now() - started).toFixed(0)}ms`);

  assert.deepEqual(native, ts);
  assert.deepEqual(wasm, ts);
  console.log(`identical: ${ts.executions.length} executions, ${ts.testCases.length} cases`);

  const failing = createPahcerCore({
    findAllExecutions: async () => {
      throw new Error('boom from host');
    },
  });
  await assert.rejects(failing.loadTree(), /boom from host/);
  console.log('host errors reject the promise');
  process.exit(0);
}

void main().catch((error) => {
  console.error(error);
  process.exit(1);
});
