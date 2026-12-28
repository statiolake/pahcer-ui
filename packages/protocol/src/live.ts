import type { OverviewDifference, SeedChange } from './overview';

/** 走っている間に終わったケース。 */
export interface LiveSeed {
  seed: number;
  score: number;
  relativeScore: number;
  executionTime: number;
  errorMessage: string;
  /** change が none のときは意味を持たない。 */
  baseRelativeScore: number;
  change: SeedChange;
}

/** いま走っている (または最後に走った) 実行の様子。 */
export interface LiveState {
  running: boolean;
  phase: '' | 'preparing' | 'compiling' | 'cases' | 'saving';
  /** 0 なら、まだ一度も走らせていない。 */
  startTimeMillis: number;
  comment: string;
  total: number;
  done: number;
  failed: number;
  /** 終わったケースだけの平均。 */
  averageScore: number;
  averageRelativeScore: number;
  /** 終わったケースだけを前の実行と比べたもの。 */
  versusPrevious: OverviewDifference | null;
  /** 新しい順。 */
  recentCases: LiveSeed[] | null;
  /** pahcer やコンパイラの表示の最後の数行。 */
  outputTail: string[] | null;
  stopping: boolean;
  stopped: boolean;
  /** できた実行。スコアが残らなかったときは空。 */
  executionId: string;
  messages: string[] | null;
  error: string;
}

export interface LiveRunRequest {
  startSeed?: number;
  endSeed?: number;
  freezeBestScores?: boolean;
  comment?: string;
}

/** フォルダの中に見つかったコンテスト。root はそのフォルダからの相対パス。 */
export interface Contest {
  root: string;
  problemName: string;
  running: boolean;
}

export interface ContestList {
  /** pahcer が使えるか。 */
  installed: boolean;
  folder: string;
  contests: Contest[];
}
