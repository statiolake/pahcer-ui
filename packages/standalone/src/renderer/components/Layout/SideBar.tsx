import type {
  ExecutionSortOrder,
  GroupingMode,
  SeedSortOrder,
} from '@pahcer/protocol/pahcerUIState';
import { type ReactNode, useCallback, useEffect, useState } from 'react';

import type { WebPreferences } from '../../types';

const executionSortOptions: Array<{ value: ExecutionSortOrder; label: string }> = [
  { value: 'seedAsc', label: 'シードの昇順' },
  { value: 'seedDesc', label: 'シードの降順' },
  { value: 'relativeScoreDesc', label: '相対スコアの降順' },
  { value: 'relativeScoreAsc', label: '相対スコアの昇順' },
  { value: 'absoluteScoreDesc', label: '絶対スコアの降順' },
  { value: 'absoluteScoreAsc', label: '絶対スコアの昇順' },
];

const seedSortOptions: Array<{ value: SeedSortOrder; label: string }> = [
  { value: 'executionAsc', label: '実行の昇順' },
  { value: 'executionDesc', label: '実行の降順' },
  { value: 'absoluteScoreDesc', label: '絶対スコアの降順' },
  { value: 'absoluteScoreAsc', label: '絶対スコアの昇順' },
];

type SideBarProps = {
  mode: GroupingMode;
  preferences: WebPreferences;
  onUpdatePreferences: (next: Partial<WebPreferences>) => void;
  header: ReactNode;
  /** Fixed at the toolbar's end, so nothing below moves when it changes. */
  toolbarEnd: ReactNode;
  children: ReactNode;
};

const WIDTH_KEY = 'pahcer-ui.sidebarWidth';
const MIN_WIDTH = 220;
const MAX_WIDTH = 560;

function clampWidth(width: number): number {
  return Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, width));
}

function useSidebarWidth() {
  const [width, setWidth] = useState(() =>
    clampWidth(Number(localStorage.getItem(WIDTH_KEY)) || 320),
  );
  useEffect(() => {
    document.documentElement.style.setProperty('--sidebar-w', `${width}px`);
    localStorage.setItem(WIDTH_KEY, String(width));
  }, [width]);
  return [width, setWidth] as const;
}

export function SideBar(props: SideBarProps) {
  const [width, setWidth] = useSidebarWidth();
  const [dragging, setDragging] = useState(false);
  const startResize = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      const startX = event.clientX;
      const startWidth = width;
      setDragging(true);
      const move = (e: PointerEvent) => setWidth(clampWidth(startWidth + e.clientX - startX));
      const up = () => {
        setDragging(false);
        window.removeEventListener('pointermove', move);
        window.removeEventListener('pointerup', up);
      };
      window.addEventListener('pointermove', move);
      window.addEventListener('pointerup', up);
    },
    [width, setWidth],
  );

  const sortOptions = props.mode === 'byExecution' ? executionSortOptions : seedSortOptions;
  const sortValue =
    props.mode === 'byExecution'
      ? props.preferences.executionSortOrder
      : props.preferences.seedSortOrder;

  return (
    <aside className="sideBar">
      {props.header}
      <div className="treeToolbar">
        <fieldset className="toggleGroup">
          <legend className="srOnly">表示モード</legend>
          <button
            type="button"
            className={props.mode === 'byExecution' ? 'active' : ''}
            aria-pressed={props.mode === 'byExecution'}
            onClick={() => props.onUpdatePreferences({ groupingMode: 'byExecution' })}
          >
            <span>実行</span>
          </button>
          <button
            type="button"
            className={props.mode === 'bySeed' ? 'active' : ''}
            aria-pressed={props.mode === 'bySeed'}
            onClick={() => props.onUpdatePreferences({ groupingMode: 'bySeed' })}
          >
            <span>Seed</span>
          </button>
        </fieldset>
        <div className="sortControl">
          <select
            aria-label="並び順"
            value={sortValue}
            onChange={(event) =>
              props.onUpdatePreferences(
                props.mode === 'byExecution'
                  ? { executionSortOrder: event.target.value as ExecutionSortOrder }
                  : { seedSortOrder: event.target.value as SeedSortOrder },
              )
            }
          >
            {sortOptions.map((option) => (
              <option value={option.value} key={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </div>
        {props.toolbarEnd}
      </div>
      {props.children}
      <div
        className={dragging ? 'sideBarResizer active' : 'sideBarResizer'}
        aria-hidden="true"
        onPointerDown={startResize}
      />
    </aside>
  );
}
