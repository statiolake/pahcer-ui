import type { RunDetailSeed, SeedChange } from '@pahcer/protocol/overview';
import type { SeedColumn, SeedFilter, SeedSort } from '../shared/messages';

export const isBetter = (change: SeedChange): boolean =>
  change === 'better' || change === 'recovered';

/** 比べる相手からの相対スコアの変化。相手がなければ null。 */
export function changeOf(
  seed: Pick<RunDetailSeed, 'change' | 'relativeScore' | 'baseRelativeScore'>,
): number | null {
  return seed.change === 'none' ? null : seed.relativeScore - seed.baseRelativeScore;
}

const filters: Record<SeedFilter, (seed: RunDetailSeed) => boolean> = {
  all: () => true,
  worse: (seed) => seed.change === 'worse',
  better: (seed) => isBetter(seed.change),
  failed: (seed) => seed.score <= 0,
};

export const countSeeds = (seeds: RunDetailSeed[], filter: SeedFilter): number =>
  seeds.filter(filters[filter]).length;

const values: Record<SeedColumn, (seed: RunDetailSeed) => number> = {
  seed: (seed) => seed.seed,
  score: (seed) => seed.score,
  relative: (seed) => seed.relativeScore,
  // 比べられない seed は、変わっていないものと同じところに置く。失敗だけは先頭に出す。
  change: (seed) => changeOf(seed) ?? (seed.score > 0 ? 0 : -100),
  time: (seed) => seed.executionTime,
};

/** 絞って並べる。同じ値のものは seed の順。 */
export function arrangeSeeds(
  seeds: RunDetailSeed[],
  filter: SeedFilter,
  sort: SeedSort,
): RunDetailSeed[] {
  const value = values[sort.column];
  const sign = sort.descending ? -1 : 1;
  return seeds
    .filter(filters[filter])
    .sort((a, b) => sign * (value(a) - value(b)) || a.seed - b.seed);
}
