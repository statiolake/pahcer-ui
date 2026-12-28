/** グラフの色を DevHub のトークンから取る。canvas は CSS の変数を読めないので、値にして渡す。 */
import {
  Chart,
  Legend,
  LinearScale,
  LineController,
  LineElement,
  PointElement,
  type PointStyle,
  ScatterController,
  Tooltip,
} from 'chart.js';

Chart.register(
  Legend,
  LinearScale,
  LineController,
  LineElement,
  PointElement,
  ScatterController,
  Tooltip,
);

export interface SeriesLook {
  /** CSS での色。表の印に使う。 */
  color: string;
  shape: PointStyle;
  dash: number[];
}

/**
 * 実行の見分け方。隣り合う色は色覚によらず見分けられる順にし、形も変える。
 * 5 つ目からは色を増やさず、形と線で見分ける。
 */
const LOOKS: SeriesLook[] = [
  { color: 'var(--dh-status-waiting)', shape: 'circle', dash: [] },
  { color: 'var(--dh-status-working)', shape: 'triangle', dash: [] },
  { color: 'var(--dh-status-done)', shape: 'rect', dash: [] },
  { color: 'var(--dh-status-idle)', shape: 'rectRot', dash: [] },
  { color: 'var(--dh-secondary)', shape: 'circle', dash: [2, 2] },
  { color: 'var(--dh-secondary)', shape: 'triangle', dash: [6, 3] },
  { color: 'var(--dh-secondary)', shape: 'rect', dash: [8, 3, 2, 3] },
  { color: 'var(--dh-secondary)', shape: 'rectRot', dash: [12, 4] },
];

export const lookOf = (index: number): SeriesLook => LOOKS[index % LOOKS.length] as SeriesLook;

/** 一度に比べられる実行の数。 */
export const MAX_SERIES = LOOKS.length;

export function resolveColor(css: string): string {
  const probe = document.createElement('span');
  probe.style.color = css;
  document.body.append(probe);
  const color = getComputedStyle(probe).color;
  probe.remove();
  return color;
}

export function resolvePixels(css: string): number {
  const probe = document.createElement('span');
  probe.style.cssText = `position:absolute;width:${css}`;
  document.body.append(probe);
  const { width } = probe.getBoundingClientRect();
  probe.remove();
  return width;
}

/** 明るさやテーマが変わったら呼ぶ。 */
export function onThemeChange(handle: () => void): () => void {
  const dark = matchMedia('(prefers-color-scheme: dark)');
  dark.addEventListener('change', handle);
  const observer = new MutationObserver(handle);
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['style', 'data-theme', 'data-recoloring'],
  });
  observer.observe(document.head, { childList: true, characterData: true, subtree: true });
  return () => {
    dark.removeEventListener('change', handle);
    observer.disconnect();
  };
}

export { Chart };
