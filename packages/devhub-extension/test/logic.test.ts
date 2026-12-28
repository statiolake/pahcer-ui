import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { LiveState } from '@pahcer/protocol/live';
import type { RunDetailSeed } from '@pahcer/protocol/overview';
import { signed } from '../src/page/format';
import { arrangeSeeds, countSeeds } from '../src/page/seeds';
import { programOf } from '../src/toolchain/core';
import { emptyInitForm, initRequest, withField } from '../src/ui/initForm';
import { liveFinishedText } from '../src/ui/liveText';

const seed = (part: Partial<RunDetailSeed>) =>
  ({
    seed: 0,
    score: 100,
    relativeScore: 90,
    baseRelativeScore: 90,
    executionTime: 1,
    errorMessage: '',
    change: 'same',
    ...part,
  }) as RunDetailSeed;

const seeds = [
  seed({ seed: 0, relativeScore: 95, change: 'better' }),
  seed({ seed: 1, relativeScore: 80, change: 'worse' }),
  seed({ seed: 2, score: 0, relativeScore: 0, change: 'failed' }),
  seed({ seed: 3, change: 'none' }),
  seed({ seed: 4 }),
];

test('悪くなった seed を、悪い順に並べる', () => {
  const order = (sorted: RunDetailSeed[]) => sorted.map((one) => one.seed);
  const sort = { column: 'change', descending: false } as const;
  assert.deepEqual(order(arrangeSeeds(seeds, 'worse', sort)), [2, 1]);
  assert.deepEqual(order(arrangeSeeds(seeds, 'all', sort)), [2, 1, 3, 4, 0]);
  assert.equal(countSeeds(seeds, 'failed'), 1);
});

test('変化には符号を付ける', () => {
  assert.equal(signed(1.5), '+1.50');
  assert.equal(signed(-1.5), '−1.50');
});

test('初期化の要求は、インタラクティブかどうかをテスターに任せられる', () => {
  const form = withField(emptyInitForm('.'), 'folder', ' ahc001 ');
  assert.equal(form.folder, 'ahc001');
  assert.equal(initRequest(form).useDetectedInteractive, true);
  assert.equal(initRequest(withField(form, 'interactive', 'yes')).isInteractive, true);
});

test('コアは、動いている機械に合うものを選ぶ', () => {
  assert.match(programOf('/ext', 'linux', 'x64'), /linux-amd64/);
  assert.match(programOf('/ext', 'darwin', 'arm64'), /darwin-arm64/);
  assert.throws(() => programOf('/ext', 'win32', 'x64'));
});

test('終わった実行の通知は、結果があるかどうかで変わる', () => {
  const live = {
    executionId: 'x',
    failed: 2,
    averageRelativeScore: 81.234,
    versusPrevious: null,
  } as LiveState;
  assert.equal(liveFinishedText(live), '実行が終わりました。相対スコア 81.23、失敗 2 件');
  assert.match(liveFinishedText({ ...live, executionId: '' }), /実行できませんでした/);
});
