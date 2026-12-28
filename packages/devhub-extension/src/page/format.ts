import type { OverviewDifference, OverviewRun } from '@pahcer/protocol/overview';
import type { TreeExecutionSummary } from '@pahcer/protocol/pahcerTreeData';

const integer = new Intl.NumberFormat('ja-JP', { maximumFractionDigits: 0 });

/** スコアは桁が大きいので、平均でも小数は出さない。小さいときだけ 2 桁まで出す。 */
export function score(value: number): string {
  return Math.abs(value) < 100 && !Number.isInteger(value)
    ? value.toFixed(2)
    : integer.format(value);
}

export const relative = (value: number): string => value.toFixed(2);

export const milliseconds = (seconds: number): string =>
  `${integer.format(Math.round(seconds * 1000))} ms`;

export function signed(value: number, digits = 2): string {
  const text = Math.abs(value).toFixed(digits);
  if (Number(text) === 0) {
    return `±${text}`;
  }
  return value > 0 ? `+${text}` : `−${text}`;
}

/** 平均スコアが比べる相手から何 % 変わったか。相手が 0 なら出せない。 */
export function scoreChange(difference: OverviewDifference): string {
  const { averageScore, baseAverageScore } = difference;
  if (baseAverageScore === 0) {
    return '';
  }
  return `${signed(((averageScore - baseAverageScore) / baseAverageScore) * 100, 1)}%`;
}

export const relativeChange = (difference: OverviewDifference): number =>
  difference.averageRelativeScore - difference.baseAverageRelativeScore;

export const seedLabel = (seed: number): string => String(seed).padStart(4, '0');

const time = new Intl.DateTimeFormat('ja-JP', { hour: '2-digit', minute: '2-digit' });
const day = new Intl.DateTimeFormat('ja-JP', { month: 'numeric', day: 'numeric' });

export function startedAt(run: TreeExecutionSummary, now = new Date()): string {
  const started = new Date(run.startTimeMillis);
  const clock = time.format(started);
  return started.toDateString() === now.toDateString() ? clock : `${day.format(started)} ${clock}`;
}

/** 実行を文の中で指す名前。メモがあればそれが一番わかりやすい。 */
export function runName(run: TreeExecutionSummary): string {
  return run.comment === '' ? startedAt(run) : `${startedAt(run)} ${run.comment}`;
}

export function seedRange(run: OverviewRun): string {
  if (run.caseCount === 0) {
    return '';
  }
  const range =
    run.firstSeed === run.lastSeed ? `${run.firstSeed}` : `${run.firstSeed}–${run.lastSeed}`;
  return `seed ${range}`;
}

export function elapsed(milliseconds: number): string {
  const seconds = Math.max(0, Math.floor(milliseconds / 1000));
  return seconds < 60 ? `${seconds} 秒` : `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`;
}
