// Runs the same use cases natively and through WASM on a workspace, read-only
// unless RUN is set, and requires identical results.
// usage: node dist/compareWasm.js <workspace> <coredump binary> <dist dir>
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { createCoreCall, startCore } from '../packages/vscode-extension/src/core/loadCore';

async function main() {
  const [workspace, binary, dist] = process.argv.slice(2);
  // Windows の Node には O_DIRECTORY がない。それでも動くことを、ここで確かめる。
  const { O_DIRECTORY: _, ...constants } = fs.constants;
  (globalThis as { fs?: unknown }).fs = { ...fs, constants };
  const started = performance.now();
  await startCore(path.resolve(dist));
  console.log(`start: ${(performance.now() - started).toFixed(0)}ms`);

  const hostError = () => Promise.reject(new Error('boom from host'));
  const call = createCoreCall(workspace, 'name', { pahcerIsInstalled: hostError });
  const wasm = async (method: string, argument: unknown = null) =>
    JSON.parse(await call(method, JSON.stringify(argument)));
  const native = (args: string[], input?: string) =>
    JSON.parse(
      execFileSync(binary, [workspace, ...args], { maxBuffer: 1 << 30, input }).toString(),
    );

  let timer = performance.now();
  const tree = await wasm('tree');
  console.log(`wasm tree: ${(performance.now() - timer).toFixed(0)}ms`);
  assert.deepEqual(tree, native(['tree']));
  assert.deepEqual(await wasm('treeSeeds'), native(['seeds']));
  const ids: string[] = tree.executions.map((e: { id: string }) => e.id);
  assert.deepEqual(
    await wasm('treeCases', { executionId: ids[0], order: 'relativeScoreDesc' }),
    native(['cases', ids[0], 'relativeScoreDesc']),
  );
  assert.deepEqual(
    await wasm('treeSeedExecutions', { seed: 0, order: 'absoluteScoreDesc' }),
    native(['seedruns', '0', 'absoluteScoreDesc']),
  );

  const selected = [ids[0], ids[ids.length - 1]];
  const options = {
    featureString: 'N M K',
    xAxis: 'N',
    yAxis: 'avg(absScore)',
    skipFailed: true,
    filter: '',
    bestRankingInclude: '',
    bestRankingExclude: '',
  };
  const data = native(['comparison', selected.join(',')]);
  timer = performance.now();
  const view = await wasm('comparisonView', { executionIds: selected, options });
  console.log(`wasm view: ${(performance.now() - timer).toFixed(0)}ms`);
  assert.deepEqual(view, native(['view'], JSON.stringify({ data, options })));

  await assert.rejects(wasm('status'), /boom from host/);
  await assert.rejects(wasm('nope'), /unknown core method/);
  console.log(`identical over ${ids.length} executions`);
  process.exit(0);
}

void main().catch((error) => {
  console.error(error);
  process.exit(1);
});
