/** データの読み込みと、画面全体で共有する操作。 */
import type { LiveState } from '@pahcer/protocol/live';
import type { OverviewData, RunDetail } from '@pahcer/protocol/overview';
import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { PageStart, ViewState } from '../shared/messages';
import { request } from './link';

export interface Store {
  start: PageStart;
  overview: OverviewData;
  live: LiveState;
  view: ViewState;
  setView: (patch: Partial<ViewState>) => void;
  /** データを読み直した回数。増えたら、見ているものを読み直す。 */
  version: number;
  reload: () => void;
  /** 失敗を画面の上に出す。 */
  fail: (error: unknown) => void;
  zoom: number;
  setZoom: (zoom: number) => void;
  hasVisualizer: boolean;
  setHasVisualizer: (has: boolean) => void;
  gitIntegration: boolean | null;
  setGitIntegration: (enabled: boolean) => void;
}

export const StoreContext = createContext<Store | null>(null);

export function useStore(): Store {
  const store = useContext(StoreContext);
  if (store === null) {
    throw new Error('StoreContext がありません');
  }
  return store;
}

export type Loaded<T> =
  | { state: 'waiting'; value?: undefined }
  | { state: 'failed'; error: string; value?: undefined }
  | { state: 'ready'; value: T };

/**
 * path を読む。path が変われば前の内容は見せない。version だけが変わったときは、
 * 新しい内容が届くまで今のものを見せておく。
 */
export function useLoaded<T>(path: string | null, version: number): Loaded<T> & { retry(): void } {
  const [loaded, setLoaded] = useState<{ path: string | null; result: Loaded<T> }>({
    path: null,
    result: { state: 'waiting' },
  });
  const [attempt, setAttempt] = useState(0);
  const latest = useRef(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: version と attempt は読み直すためのもの
  useEffect(() => {
    if (path === null) {
      return;
    }
    const turn = ++latest.current;
    request<T>('GET', path).then(
      (value) => {
        if (turn === latest.current) {
          setLoaded({ path, result: { state: 'ready', value } });
        }
      },
      (error: Error) => {
        if (turn === latest.current) {
          setLoaded({ path, result: { state: 'failed', error: error.message } });
        }
      },
    );
  }, [path, version, attempt]);
  const retry = useCallback(() => {
    setLoaded({ path: null, result: { state: 'waiting' } });
    setAttempt((count) => count + 1);
  }, []);
  const result: Loaded<T> = loaded.path === path ? loaded.result : { state: 'waiting' };
  return { ...result, retry };
}

export function detailPath(runId: string, base: string): string {
  return `/api/overview/${encodeURIComponent(runId)}?${new URLSearchParams({ base })}`;
}

export function useDetail(
  runId: string | undefined,
  base: string,
): Loaded<RunDetail> & {
  retry(): void;
} {
  const { version } = useStore();
  return useLoaded<RunDetail>(runId === undefined ? null : detailPath(runId, base), version);
}

/** 選んでいる実行。なければ最新。 */
export function chosenRun(store: Store) {
  const { runs } = store.overview;
  return runs.find((run) => run.execution.id === store.view.runId) ?? runs[0];
}

/** 枠の幅。狭いページでは、一覧と詳細を並べずに片方だけを見せる。 */
export function useWidth(): number {
  const [width, setWidth] = useState(window.innerWidth);
  useEffect(() => {
    const update = () => setWidth(window.innerWidth);
    window.addEventListener('resize', update);
    return () => window.removeEventListener('resize', update);
  }, []);
  return width;
}

export const NARROW = 620;
