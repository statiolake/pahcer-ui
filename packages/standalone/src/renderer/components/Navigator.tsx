import type {
  PahcerTreeData,
  TreeExecutionCases,
  TreeExecutionStats,
  TreeSeedExecution,
  TreeSeedStats,
} from '@pahcer/protocol/pahcerTreeData';
import { type KeyboardEvent, type ReactNode, useEffect, useRef } from 'react';
import { type Focus, sameFocus } from '../focus';
import { formatExecutionTime, formatSeed } from '../utils/format';
import type { CaseTab } from '../views/CaseView';
import type { MenuItem, MenuRequest } from './common/ContextMenu';
import {
  IconCheck,
  IconChevronRight,
  IconCommit,
  IconCross,
  IconHash,
  IconQuestion,
  IconWarning,
} from './Tree/icons';

type Row = {
  key: string;
  depth: number;
  icon: ReactNode;
  label: string;
  /** The source commit this run recorded, when Git integration was on. */
  commitHash?: string;
  description?: string;
  tooltip?: string;
  failed?: boolean;
  /** Opening this row shows it in the main area. */
  focus?: Focus;
  /** The node this row expands or collapses. */
  toggle?: () => void;
  expanded?: boolean;
  /** The run this row's checkbox adds to the comparison. */
  compareId?: string;
  /** The case this row shows. */
  testCase?: { executionId: string; seed: number };
};

type NavigatorProps = {
  mode: 'byExecution' | 'bySeed';
  tree: PahcerTreeData;
  seeds: TreeSeedStats[];
  openExecutions: ReadonlyMap<string, TreeExecutionCases | null>;
  openSeeds: ReadonlyMap<number, TreeSeedExecution[] | null>;
  onToggleExecution: (executionId: string) => void;
  onToggleSeed: (seed: number) => void;
  focus: Focus | null;
  onFocus: (focus: Focus) => void;
  compared: string[];
  onToggleCompared: (executionId: string) => void;
  onContextMenu: (menu: MenuRequest) => void;
  onEditComment: (executionId: string) => void;
  onCopy: (text: string) => void;
  onOpenCase: (executionId: string, seed: number, tab: CaseTab) => void;
};

function executionIcon(stats: TreeExecutionStats) {
  if (stats.execution.problem) {
    return <IconWarning color="danger" />;
  }
  if (stats.execution.outputOnly) {
    return <IconQuestion color="muted" />;
  }
  if (stats.waSeeds.length === 0) {
    return <IconCheck color="success" />;
  }
  return stats.acCount > 0 ? <IconWarning color="warning" /> : <IconCross color="danger" />;
}

function caseIcon(testCase: { foundOutput: boolean; score: number; errorMessage: string }) {
  if (!testCase.foundOutput) {
    return <IconQuestion color="muted" />;
  }
  return testCase.score <= 0 || testCase.errorMessage ? (
    <IconCross color="danger" />
  ) : (
    <IconCheck color="success" />
  );
}

function buildRows(props: NavigatorProps): Row[] {
  const rows: Row[] = [];
  if (props.mode === 'byExecution') {
    for (const stats of props.tree.executionStatsList) {
      const id = stats.execution.id;
      const children = props.openExecutions.get(id);
      const { outputOnly, problem } = stats.execution;
      const withoutScore = problem
        ? {
            label: '結果を読めません',
            tooltip: `結果を読めないため、スコアはありません。ファイルを直すか消してください: ${problem}`,
          }
        : {
            label: '出力のみ',
            tooltip: 'pahcer が結果を書く前に終わったため、スコアはありません',
          };
      rows.push({
        key: id,
        depth: 0,
        icon: executionIcon(stats),
        label: outputOnly
          ? `${stats.execution.shortTitle}  ${withoutScore.label}`
          : `${stats.execution.shortTitle}  ${stats.averageScore.toFixed(1)} (${stats.averageRelativeScore.toFixed(2)}%)`,
        tooltip: outputOnly ? withoutScore.tooltip : undefined,
        commitHash: stats.execution.commitHash,
        description: stats.execution.comment,
        focus: { kind: 'runs', anchor: id },
        toggle: () => props.onToggleExecution(id),
        expanded: props.openExecutions.has(id),
        compareId: id,
      });
      for (const { testCase, relativeScore } of children?.cases ?? []) {
        rows.push({
          key: `${id}/${testCase.seed}`,
          depth: 1,
          icon: outputOnly ? <IconQuestion color="muted" /> : caseIcon(testCase),
          label: outputOnly
            ? formatSeed(testCase.seed)
            : `${formatSeed(testCase.seed)}  ${testCase.score.toLocaleString()} (${relativeScore.toFixed(2)}%)`,
          description: outputOnly ? undefined : formatExecutionTime(testCase.executionTime),
          tooltip: testCase.errorMessage || undefined,
          failed: !outputOnly && (testCase.score <= 0 || Boolean(testCase.errorMessage)),
          focus: { kind: 'case', executionId: id, seed: testCase.seed },
          testCase: { executionId: id, seed: testCase.seed },
        });
      }
    }
  } else {
    for (const seed of props.seeds) {
      const runs = props.openSeeds.get(seed.seed);
      rows.push({
        key: `seed/${seed.seed}`,
        depth: 0,
        icon: <IconHash color="muted" />,
        label: formatSeed(seed.seed),
        description: `${seed.count} 回 · 平均 ${seed.averageScore.toFixed(1)}`,
        toggle: () => props.onToggleSeed(seed.seed),
        expanded: props.openSeeds.has(seed.seed),
      });
      for (const run of runs ?? []) {
        rows.push({
          key: `seed/${seed.seed}/${run.execution.id}`,
          depth: 1,
          icon: caseIcon(run.testCase),
          label: `${run.execution.shortTitle}  ${run.testCase.score.toLocaleString()} (${run.relativeScore.toFixed(2)}%)`,
          commitHash: run.execution.commitHash,
          description: formatExecutionTime(run.testCase.executionTime),
          tooltip: run.testCase.errorMessage || undefined,
          failed: run.testCase.score <= 0 || Boolean(run.testCase.errorMessage),
          focus: { kind: 'case', executionId: run.execution.id, seed: seed.seed },
          testCase: { executionId: run.execution.id, seed: seed.seed },
          compareId: run.execution.id,
        });
      }
    }
  }
  return rows;
}

/**
 * The runs and their cases, as a keyboard-driven tree: ↑↓ move and open,
 * → / ← expand and collapse, Space adds the run to the comparison.
 */
export function Navigator(props: NavigatorProps) {
  const rows = buildRows(props);
  const list = useRef<HTMLDivElement>(null);
  const activeIndex = rows.findIndex((row) => row.focus && sameFocus(row.focus, props.focus));

  // biome-ignore lint/correctness/useExhaustiveDependencies: scroll when the selection moves
  useEffect(() => {
    list.current?.querySelector('.treeRow.selected')?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex]);

  function menuItems(row: Row): MenuItem[] {
    const items: MenuItem[] = [];
    if (row.testCase) {
      const { executionId, seed } = row.testCase;
      items.push(
        {
          label: 'ビジュアライザで開く',
          onSelect: () => props.onOpenCase(executionId, seed, 'visualizer'),
        },
        { label: '入力を開く', onSelect: () => props.onOpenCase(executionId, seed, 'input') },
        { label: '出力を開く', onSelect: () => props.onOpenCase(executionId, seed, 'output') },
        { label: '標準エラーを開く', onSelect: () => props.onOpenCase(executionId, seed, 'error') },
        'separator',
        { label: 'Seed をコピー', onSelect: () => props.onCopy(String(seed)) },
      );
    }
    const id = row.compareId;
    if (id) {
      if (items.length > 0) {
        items.push('separator');
      }
      items.push({
        label: props.compared.includes(id) ? '比較から外す' : '比較に追加',
        onSelect: () => props.onToggleCompared(id),
      });
      if (!row.testCase) {
        items.push({ label: 'コメントを編集…', onSelect: () => props.onEditComment(id) });
      }
      if (row.commitHash) {
        const hash = row.commitHash;
        items.push({ label: 'コミットハッシュをコピー', onSelect: () => props.onCopy(hash) });
      }
    }
    return items;
  }

  function activate(row: Row) {
    if (row.focus) {
      props.onFocus(row.focus);
    }
  }

  function onKeyDown(event: KeyboardEvent) {
    const current = rows[activeIndex];
    const move = (step: number) => {
      for (let i = activeIndex + step; i >= 0 && i < rows.length; i += step) {
        if (rows[i].focus) {
          activate(rows[i]);
          return;
        }
      }
    };
    switch (event.key) {
      case 'ArrowDown':
        move(1);
        break;
      case 'ArrowUp':
        move(-1);
        break;
      case 'ArrowRight':
        if (current?.toggle && !current.expanded) {
          current.toggle();
        }
        break;
      case 'ArrowLeft':
        if (current?.toggle && current.expanded) {
          current.toggle();
        } else if (current && current.depth > 0) {
          for (let i = activeIndex - 1; i >= 0; i--) {
            if (rows[i].depth === 0) {
              activate(rows[i]);
              break;
            }
          }
        }
        break;
      case ' ':
        if (current?.compareId) {
          props.onToggleCompared(current.compareId);
        }
        break;
      default:
        return;
    }
    event.preventDefault();
  }

  if (rows.length === 0) {
    return <div className="treeEmpty">実行結果はまだありません。▶ でテストを実行します。</div>;
  }

  return (
    // biome-ignore lint/a11y/useSemanticElements: a tree needs the tree role, which no element has
    <div
      className="tree"
      role="tree"
      tabIndex={0}
      ref={list}
      onKeyDown={onKeyDown}
      aria-label="実行結果"
    >
      {rows.map((row, index) => (
        // biome-ignore lint/a11y/useFocusableInteractive: the tree owns focus and moves it by key
        // biome-ignore lint/a11y/useKeyWithClickEvents: the tree handles the keys for all rows
        <div
          key={row.key}
          role="treeitem"
          aria-selected={index === activeIndex}
          aria-expanded={row.toggle ? row.expanded : undefined}
          className={[
            'treeRow',
            index === activeIndex ? 'selected' : '',
            row.failed ? 'failed' : '',
            row.focus ? '' : 'inert',
          ].join(' ')}
          title={row.tooltip}
          onClick={() => {
            activate(row);
            row.toggle?.();
            list.current?.focus();
          }}
          onContextMenu={(event) => {
            event.preventDefault();
            const items = menuItems(row);
            if (items.length > 0) {
              props.onContextMenu({ x: event.clientX, y: event.clientY, items });
            }
          }}
        >
          <span className="indent" style={{ width: row.depth * 16 }} aria-hidden="true" />
          <span className={row.expanded ? 'twisty open' : 'twisty'} aria-hidden="true">
            {row.toggle && <IconChevronRight />}
          </span>
          <span className="leadSlot">
            {row.compareId && (
              <input
                type="checkbox"
                className="treeCheckbox"
                checked={props.compared.includes(row.compareId)}
                aria-label="比較に追加"
                onClick={(event) => event.stopPropagation()}
                onChange={() => row.compareId && props.onToggleCompared(row.compareId)}
              />
            )}
            {row.icon}
          </span>
          <span className="treeLabel">{row.label}</span>
          {row.commitHash && (
            <span className="commitBadge" title={`コミット ${row.commitHash}`}>
              <IconCommit />
              {row.commitHash.slice(0, 7)}
            </span>
          )}
          {row.description && <span className="description">{row.description}</span>}
        </div>
      ))}
    </div>
  );
}
