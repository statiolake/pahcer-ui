/** 画面 (枠の中)、ui、toolchain の間でやり取りするもの。 */
import type { ContestList, LiveRunRequest, LiveState } from '@pahcer/protocol/live';

export type CaseFileKind = 'input' | 'output' | 'error';

/** seed の一覧をどう絞り、どう並べているか。 */
export type SeedFilter = 'all' | 'worse' | 'better' | 'failed';
export type SeedColumn = 'seed' | 'score' | 'relative' | 'change' | 'time';
export interface SeedSort {
  column: SeedColumn;
  descending: boolean;
}

/** 開いているケース。 */
export interface CasePlace {
  seed: number;
  executionId: string;
}

/**
 * 画面が何を見せているか。差分やビジュアライザを開くと枠は作り直されるので、
 * ui が覚えておいて返す。
 */
export interface ViewState {
  tab: 'runs' | 'compare' | 'seeds';
  /** 選んでいる実行。空なら最新。 */
  runId: string;
  base: 'previous' | 'best';
  filter: SeedFilter;
  sort: SeedSort;
  openCase: CasePlace | null;
  /** 狭い幅で実行の一覧を開いているか。 */
  historyOpen: boolean;
  /** 比較に選んだ実行。 */
  compared: string[];
}

export const initialView: ViewState = {
  tab: 'runs',
  runId: '',
  base: 'previous',
  filter: 'all',
  sort: { column: 'change', descending: false },
  openCase: null,
  historyOpen: false,
  compared: [],
};

/** DevHub の機能を使う、または画面全体が変わる操作。 */
export type Act =
  | { name: 'contest'; root: string }
  | { name: 'newContest' }
  | { name: 'run'; request: LiveRunRequest }
  | { name: 'openCaseFile'; kind: CaseFileKind; executionId: string; seed: number }
  | { name: 'openLog' }
  | { name: 'diff'; executionIds: [string, string] }
  | { name: 'source'; executionId: string }
  | { name: 'zoom'; level: number }
  | { name: 'setUpVisualizer'; url: string }
  | { name: 'copy'; text: string; what: string }
  | { name: 'reload' };

export type FromPage =
  | { type: 'ready' }
  | { type: 'request'; id: number; method: string; path: string; body?: unknown }
  | { type: 'act'; id: number; act: Act }
  | { type: 'view'; view: ViewState }
  | { type: 'width'; width: number };

/** 枠が開いたときに一度だけ届く。 */
export interface PageStart {
  list: ContestList;
  root: string;
  view: ViewState;
  hasVisualizer: boolean;
  zoom: number;
  gitIntegration: boolean | null;
  live: LiveState;
}

export type ToPage =
  | { type: 'start'; start: PageStart }
  | { type: 'answer'; id: number; ok: true; body: unknown }
  | { type: 'answer'; id: number; ok: false; error: string }
  | { type: 'live'; live: LiveState }
  /** 結果か設定がほかから変わった。 */
  | { type: 'changed' };

/** toolchain から ui に届く知らせ。 */
export type ToolchainEvent =
  | { workspace: string; name: 'live'; root: string; data: LiveState }
  | { workspace: string; name: 'changed'; root: string };
