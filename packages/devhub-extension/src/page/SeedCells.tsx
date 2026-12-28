/** seed ごとの結果の 1 行。終わった実行の一覧と、実行中の一覧で同じもの。 */
import type { LiveSeed } from '@pahcer/protocol/live';
import type { SeedColumn } from '../shared/messages';
import { milliseconds, relative, score, seedLabel, signed } from './format';
import { changeOf } from './seeds';

export const COLUMNS: {
  column: SeedColumn;
  label: string;
  title?: string;
  descendingFirst?: boolean;
}[] = [
  { column: 'seed', label: 'Seed' },
  { column: 'score', label: 'スコア', descendingFirst: true },
  { column: 'relative', label: '相対' },
  { column: 'change', label: '変化', title: '相対スコアの変化' },
  { column: 'time', label: '時間', descendingFirst: true },
];

export function SeedCells({ seed }: { seed: LiveSeed }) {
  const change = changeOf(seed);
  return (
    <span className="seed-row">
      <span>{seedLabel(seed.seed)}</span>
      <span>{seed.score > 0 ? score(seed.score) : <Failed message={seed.errorMessage} />}</span>
      <span>{relative(seed.relativeScore)}</span>
      <span data-change={seed.change}>{change === null ? '' : signed(change)}</span>
      <span className="time">{milliseconds(seed.executionTime)}</span>
    </span>
  );
}

export function Failed({ message }: { message: string }) {
  return (
    <span data-change="failed" title={message}>
      失敗
    </span>
  );
}
