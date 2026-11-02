// Compares the Go core against the TypeScript core on a real workspace, read-only.
// usage: node dist/compareCore.js <workspace> <coredump binary>
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { ComparisonViewReadModelService } from '@pahcer/core/application/services/comparisonViewReadModelService';
import { createPahcerRuntime } from '@pahcer/node-adapters/infrastructure/pahcerRuntime';

async function main() {
  const [workspace, binary] = process.argv.slice(2);
  const rt = createPahcerRuntime(workspace);
  const go = (args: string[], input?: string) =>
    JSON.parse(
      execFileSync(binary, [workspace, ...args], { maxBuffer: 1 << 30, input }).toString(),
    );
  const plain = (value: unknown) => JSON.parse(JSON.stringify(value));
  let compared = 0;
  const same = (name: string, actual: unknown, expected: unknown) => {
    assert.deepEqual(actual, plain(expected), name);
    compared++;
  };

  const tree = await rt.tree.load();
  same('tree', go(['tree']), { ...tree, bestScores: Object.fromEntries(tree.bestScores) });
  same('seeds', go(['seeds']), rt.tree.loadSeeds(tree));

  const ids = tree.executions.map((e) => e.id);
  for (const id of [ids[0], ids[Math.floor(ids.length / 2)], ids[ids.length - 1]]) {
    for (const order of [
      'seedAsc',
      'seedDesc',
      'relativeScoreAsc',
      'relativeScoreDesc',
      'absoluteScoreAsc',
      'absoluteScoreDesc',
    ] as const) {
      same(
        `cases ${id} ${order}`,
        go(['cases', id, order]),
        await rt.tree.loadCasesForExecution(tree, id, order),
      );
    }
  }
  for (const seed of [0, 7]) {
    for (const order of [
      'executionAsc',
      'executionDesc',
      'absoluteScoreAsc',
      'absoluteScoreDesc',
    ] as const) {
      same(
        `seedruns ${seed} ${order}`,
        go(['seedruns', String(seed), order]),
        await rt.tree.loadExecutionsForSeed(tree, seed, order),
      );
    }
  }

  const selected = [ids[0], ids[Math.floor(ids.length / 2)], ids[ids.length - 1]];
  const data = await rt.comparison.load(selected);
  assert.ok(data);
  same('comparison', go(['comparison', selected.join(',')]), data);

  const service = new ComparisonViewReadModelService();
  const base = {
    featureString: 'N M K',
    xAxis: 'seed',
    yAxis: 'absScore',
    skipFailed: true,
    filter: '',
    bestRankingInclude: '',
    bestRankingExclude: '',
  };
  const variations = [
    {},
    { xAxis: 'N', yAxis: 'avg(absScore)' },
    { xAxis: 'N * M', yAxis: 'max(relScore)', skipFailed: false },
    { xAxis: 'log(N)', yAxis: 'msec' },
    { filter: 'N >= 30' },
    { filter: 'absScore > 1000' },
    { xAxis: 'N', yAxis: 'absScore / 2 + sec ^ 2', filter: 'K < 50' },
    { xAxis: '1 +' },
    { yAxis: '' },
    { filter: '(' },
    { bestRankingInclude: 'test' },
    { bestRankingExclude: 'test' },
  ];
  for (const variation of variations) {
    const options = { ...base, ...variation };
    const { evaluationErrors: _ignored, ...view } = go(['view'], JSON.stringify({ data, options }));
    same(`view ${JSON.stringify(variation)}`, view, service.build(data, options));
  }
  console.log(`identical: ${compared} comparisons over ${ids.length} executions`);
}

void main().catch((error) => {
  console.error(error);
  process.exit(1);
});
