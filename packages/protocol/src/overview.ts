import type { TreeExecutionStats, TreeExecutionSummary } from './pahcerTreeData';

/** ある seed の結果が、比べる相手からどう変わったか。 */
export type SeedChange =
  /** 相手に同じ seed がなく、比べられない。 */
  | 'none'
  | 'better'
  | 'worse'
  | 'same'
  /** 相手では通っていた seed が失敗した。 */
  | 'failed'
  /** 相手では失敗していた seed が通った。 */
  | 'recovered';

/** ある実行と base の実行との差。両方にある seed だけを数える。 */
export interface OverviewDifference {
  base: TreeExecutionSummary;
  commonSeeds: number;
  better: number;
  worse: number;
  same: number;
  failed: number;
  recovered: number;
  averageScore: number;
  baseAverageScore: number;
  averageRelativeScore: number;
  baseAverageRelativeScore: number;
}

export interface OverviewRun extends TreeExecutionStats {
  firstSeed: number;
  lastSeed: number;
  /** 同じ seed で走らせた実行の中で、相対スコアの平均が最も高い。 */
  isBest: boolean;
  versusPrevious: OverviewDifference | null;
}

/** 実行の一覧と、それぞれが前よりどうなったか。 */
export interface OverviewData {
  problemName: string;
  objective: 'max' | 'min';
  /** 設定で走らせる範囲 [startSeed, endSeed)。 */
  startSeed: number;
  endSeed: number;
  /** 新しい順。 */
  runs: OverviewRun[];
}

export interface RunDetailSeed {
  seed: number;
  score: number;
  relativeScore: number;
  executionTime: number;
  errorMessage: string;
  foundOutput: boolean;
  change: SeedChange;
  /** change が none のときは意味を持たない。 */
  baseScore: number;
  baseRelativeScore: number;
}

/** 1 つの実行を、前の実行と最良の実行に比べたもの。 */
export interface RunDetail {
  run: OverviewRun;
  versusBest: OverviewDifference | null;
  /** seeds の変化が何と比べたものか。 */
  base: OverviewDifference | null;
  seeds: RunDetailSeed[];
}

/** 2 つの実行の間の、ソースコード 1 ファイルの前後。 */
export interface DiffTexts {
  status: 'shown' | 'invalidSelection' | 'missingCommitHash';
  older?: { commitHash: string; title: string };
  newer?: { commitHash: string; title: string };
  /** 変わったソースコードのすべて。 */
  files: string[];
  file: string;
  old: string;
  new: string;
}
