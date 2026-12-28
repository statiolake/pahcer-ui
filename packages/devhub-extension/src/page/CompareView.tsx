/** 選んだ実行を、グラフと表で比べる。 */
import type { ComparisonConfig } from '@pahcer/protocol/comparisonConfig';
import type {
  ComparisonChartPoint,
  ComparisonStatsRow,
  ComparisonViewReadModel,
} from '@pahcer/protocol/comparisonData';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Chart, lookOf, MAX_SERIES, onThemeChange, resolveColor, resolvePixels } from './chart';
import { runName, score, seedLabel, startedAt } from './format';
import { act, request } from './link';
import { openMenu } from './menu';
import { Button, Icon, Segmented } from './parts';
import { HistoryRow } from './RunsView';
import { Rows } from './rows';
import { chosenRun, NARROW, type Store, useStore, useWidth } from './store';

/** 比べる実行。まだ選んでいなければ、見ていた実行と、前回と、ベスト。 */
function comparedRuns(store: Store): string[] {
  const { overview, view } = store;
  const comparable = overview.runs.filter((run) => !run.execution.outputOnly);
  const picked = view.compared.filter((id) => comparable.some((run) => run.execution.id === id));
  if (picked.length > 0) {
    return picked.slice(0, MAX_SERIES);
  }
  const chosen = chosenRun(store);
  const run = chosen?.execution.outputOnly ? comparable[0] : chosen;
  const wanted = [
    run?.execution.id,
    run?.versusPrevious?.base.id,
    comparable.find((one) => one.isBest)?.execution.id,
  ];
  return comparable.map((one) => one.execution.id).filter((id) => wanted.includes(id));
}

export function CompareView() {
  const store = useStore();
  const { overview, view, setView } = store;
  const wide = useWidth() >= NARROW;
  const ids = comparedRuns(store);

  if (overview.runs.length === 0) {
    return (
      <dh-empty
        heading="比べる実行がまだありません"
        message="実行すると、ここでスコアをグラフにして比べられます。"
      />
    );
  }
  const main = <Comparison ids={ids} wide={wide} />;
  if (!wide) {
    return view.historyOpen ? (
      <div className="pick-narrow">
        <PickRuns ids={ids} />
        <div className="selection-bar">
          <span className="dh-toolbar-text">{ids.length} 件を比較</span>
          <span className="spring" />
          <Button onClick={() => setView({ historyOpen: false })}>グラフを見る</Button>
        </div>
      </div>
    ) : (
      main
    );
  }
  return (
    <div className="columns">
      <div className="history-column" id="history">
        <PickRuns ids={ids} />
      </div>
      <dh-splitter for="history" min="180" max="480" aria-label="一覧の幅" />
      <div className="detail-column">{main}</div>
    </div>
  );
}

function PickRuns({ ids }: { ids: string[] }) {
  const { overview, setView, fail } = useStore();
  const now = useRef(new Date()).current;
  const runs = overview.runs.filter((run) => !run.execution.outputOnly);
  return (
    <section className="history" aria-label="比べる実行">
      <Rows
        items={runs}
        keyOf={(run) => run.execution.id}
        size="double"
        label="比べる実行"
        isSelected={(id) => ids.includes(id)}
        onOpen={(run) => {
          const { id } = run.execution;
          if (ids.includes(id)) {
            if (ids.length > 1) {
              setView({ compared: ids.filter((one) => one !== id) });
            }
          } else if (ids.length >= MAX_SERIES) {
            fail(
              new Error(`一度に比べられるのは ${MAX_SERIES} 件までです。どれかを外してください。`),
            );
          } else {
            setView({
              compared: runs
                .map((one) => one.execution.id)
                .filter((one) => one === id || ids.includes(one)),
            });
          }
        }}
        render={(run) => {
          const index = ids.indexOf(run.execution.id);
          return (
            <>
              <span className="pick-mark" data-on={index >= 0 ? '' : undefined}>
                {index >= 0 ? <Icon name="check" /> : null}
              </span>
              <HistoryRow run={run} title={startedAt(run.execution, now)} compared={false} />
            </>
          );
        }}
      />
    </section>
  );
}

const Y_PRESETS = [
  { value: 'avg(relScore)', label: '相対スコア' },
  { value: 'avg(absScore)', label: 'スコア' },
  { value: 'avg(msec)', label: '時間 (ms)' },
];
const CUSTOM = '';

function Comparison({ ids, wide }: { ids: string[]; wide: boolean }) {
  const store = useStore();
  const { overview, version, setView, fail } = store;
  const [config, setConfig] = useState<ComparisonConfig | null>(null);
  const [result, setResult] = useState<ComparisonViewReadModel | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [customX, setCustomX] = useState(false);
  const [customY, setCustomY] = useState(false);
  /** 標準エラーから読めた変数。まとめた点には載らないので、見えたものを覚えておく。 */
  const [variables, setVariables] = useState<string[]>([]);

  useEffect(() => {
    request<ComparisonConfig>('GET', '/api/comparison/config').then(setConfig, (reason: Error) =>
      setError(reason.message),
    );
  }, []);

  const executionIds = ids.join(',');
  // biome-ignore lint/correctness/useExhaustiveDependencies: version が変わったら読み直す
  useEffect(() => {
    if (config === null || executionIds === '') {
      return;
    }
    let current = true;
    request<ComparisonViewReadModel>('POST', '/api/comparison/view', {
      executionIds: executionIds.split(','),
      options: config,
    }).then(
      (next) => {
        if (current) {
          setResult(next);
          setError(null);
          const seen = next.chart.datasets.flatMap((dataset) =>
            Object.keys(dataset.data[0]?.variables ?? {}).filter((name) => name.startsWith('$')),
          );
          setVariables((before) => {
            const all = [...new Set([...before, ...seen])].sort();
            return all.length === before.length ? before : all;
          });
        }
      },
      (reason: Error) => {
        if (current) {
          setError(reason.message);
        }
      },
    );
    return () => {
      current = false;
    };
  }, [executionIds, config, version]);

  if (error !== null) {
    return <dh-failure heading="比べられませんでした" message={error} />;
  }
  if (config === null || result === null) {
    return <dh-wait label="比較を準備中…" />;
  }

  const change = (patch: Partial<ComparisonConfig>) => {
    const next = { ...config, ...patch };
    setConfig(next);
    request('POST', '/api/comparison/config', next).catch(fail);
  };
  const features = config.featureString.split(/\s+/).filter((name) => name !== '');
  const xPresets = [
    { value: 'seed', label: 'Seed' },
    ...features.map((name) => ({ value: name, label: `${name} (入力)` })),
    ...variables.map((name) => ({ value: name, label: `${name} (標準エラー)` })),
  ];
  const names = new Map(overview.runs.map((run) => [run.execution.id, run.execution]));
  const nameOf = (id: string) => {
    const run = names.get(id);
    return run === undefined ? id : runName(run);
  };
  const open = (point: ComparisonChartPoint) =>
    setView({
      tab: 'runs',
      runId: point.resultId,
      openCase: { seed: point.seed, executionId: point.resultId },
    });

  return (
    <div className="detail compare">
      <div className="axes">
        {wide ? null : (
          <Button kind="quiet" onClick={() => setView({ historyOpen: true })}>
            比べる実行を選ぶ
          </Button>
        )}
        <Axis
          label="縦軸"
          value={config.yAxis}
          presets={Y_PRESETS}
          custom={customY}
          setCustom={setCustomY}
          valid={result.validation.yAxis}
          onChange={(yAxis) => change({ yAxis })}
        />
        <Axis
          label="横軸"
          value={config.xAxis}
          presets={xPresets}
          custom={customX}
          setCustom={setCustomX}
          valid={result.validation.xAxis}
          onChange={(xAxis) => change({ xAxis })}
        />
        <Segmented<ComparisonConfig['chartType']>
          label="グラフの種類"
          value={config.chartType}
          options={[
            { value: 'line', label: '線' },
            { value: 'scatter', label: '点' },
          ]}
          onChange={(chartType) => change({ chartType })}
        />
        <ChartOptions config={config} valid={result.validation.filter} change={change} />
      </div>
      {(result.evaluationErrors ?? []).map((message) => (
        <p key={message} className="dh-toolbar-text" data-tone="warning">
          {message}
        </p>
      ))}
      <Plot
        result={result}
        type={config.chartType}
        labels={[
          xPresets.find((one) => one.value === config.xAxis)?.label ?? config.xAxis,
          Y_PRESETS.find((one) => one.value === config.yAxis)?.label ?? config.yAxis,
        ]}
        nameOf={nameOf}
        onOpen={open}
      />
      <Stats rows={result.stats} nameOf={nameOf} />
      {ids.length === 2 ? (
        <div className="flow">
          <Button
            kind="quiet"
            onClick={() =>
              act({ name: 'diff', executionIds: [ids[1] as string, ids[0] as string] }).catch(fail)
            }
          >
            この 2 件のソースコードの差分を見る
          </Button>
        </div>
      ) : null}
    </div>
  );
}

function Axis(props: {
  label: string;
  value: string;
  presets: { value: string; label: string }[];
  custom: boolean;
  setCustom: (custom: boolean) => void;
  valid: boolean;
  onChange: (value: string) => void;
}) {
  const { label, value, presets, custom, setCustom, valid, onChange } = props;
  const isCustom = custom || !presets.some((one) => one.value === value);
  return (
    <span className="axis">
      <label>
        <span className="dh-caption">{label}</span>
        <select
          className="dh-select"
          value={isCustom ? CUSTOM : value}
          onChange={(event) => {
            const next = event.target.value;
            setCustom(next === CUSTOM);
            if (next !== CUSTOM) {
              onChange(next);
            }
          }}
        >
          {presets.map((one) => (
            <option key={one.value} value={one.value}>
              {one.label}
            </option>
          ))}
          <option value={CUSTOM}>式で指定</option>
        </select>
      </label>
      {isCustom ? (
        <Expression label={`${label}の式`} value={value} valid={valid} onChange={onChange} />
      ) : null}
    </span>
  );
}

/** 式の欄。Enter か、よそを押すと決まる。 */
function Expression(props: {
  label: string;
  value: string;
  valid: boolean;
  placeholder?: string;
  onChange: (value: string) => void;
}) {
  const [draft, setDraft] = useState(props.value);
  useEffect(() => setDraft(props.value), [props.value]);
  const commit = () => {
    if (draft !== props.value) {
      props.onChange(draft);
    }
  };
  return (
    <input
      className="dh-field dh-mono"
      aria-label={props.label}
      aria-invalid={!props.valid}
      title={props.valid ? undefined : '式を読めません'}
      placeholder={props.placeholder}
      value={draft}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
          commit();
        }
      }}
    />
  );
}

function ChartOptions(props: {
  config: ComparisonConfig;
  valid: boolean;
  change: (patch: Partial<ComparisonConfig>) => void;
}) {
  const { config, valid, change } = props;
  return (
    <>
      <button
        type="button"
        className="dh-icon-button"
        title="絞り込みと集計の設定"
        aria-label="絞り込みと集計の設定"
        popoverTarget="chart-options"
      >
        <Icon name="settings" />
      </button>
      <div
        id="chart-options"
        className="dh-float"
        data-shape="panel"
        popover="auto"
        role="dialog"
        aria-label="絞り込みと集計の設定"
      >
        <div className="run-options">
          <label className="check">
            <input
              type="checkbox"
              className="dh-checkbox"
              checked={config.skipFailed}
              onChange={(event) => change({ skipFailed: event.target.checked })}
            />
            失敗したケースを除く
          </label>
          <div className="labelled">
            <span>入力の 1 行目にある変数の名前</span>
            <Expression
              label="入力の 1 行目にある変数の名前"
              value={config.featureString}
              valid
              placeholder="N M K"
              onChange={(featureString) => change({ featureString })}
            />
          </div>
          <div className="labelled">
            <span>絞り込む式</span>
            <Expression
              label="絞り込む式"
              value={config.filter}
              valid={valid || config.filter === ''}
              placeholder="N >= 50"
              onChange={(filter) => change({ filter })}
            />
          </div>
          <div className="labelled">
            <span>最良を数える実行 (メモに含む語)</span>
            <Expression
              label="最良を数える実行のメモに含む語"
              value={config.bestRankingInclude}
              valid
              placeholder="すべて"
              onChange={(bestRankingInclude) => change({ bestRankingInclude })}
            />
          </div>
          <div className="labelled">
            <span>最良を数えない実行 (メモに含む語)</span>
            <Expression
              label="最良を数えない実行のメモに含む語"
              value={config.bestRankingExclude}
              valid
              placeholder="なし"
              onChange={(bestRankingExclude) => change({ bestRankingExclude })}
            />
          </div>
          <p className="dh-caption">
            式には seed、absScore、relScore、sec、msec と、入力の変数、標準エラーの
            $変数を使えます。
          </p>
        </div>
      </div>
    </>
  );
}

/** 点の間がこれより狭ければ、線だけにして描く。点は寄ったときに出る。 */
const POINT_GAP = 10;

function Plot(props: {
  result: ComparisonViewReadModel;
  type: 'line' | 'scatter';
  labels: [string, string];
  nameOf: (id: string) => string;
  onOpen: (point: ComparisonChartPoint) => void;
}) {
  const { result, type, labels, nameOf, onOpen } = props;
  const canvas = useRef<HTMLCanvasElement>(null);
  const [theme, setTheme] = useState(0);
  useEffect(() => onThemeChange(() => setTheme((count) => count + 1)), []);
  const callbacks = useRef({ nameOf, onOpen });
  callbacks.current = { nameOf, onOpen };
  const [xLabel, yLabel] = labels;
  const empty = result.chart.datasets.every((dataset) => dataset.data.length === 0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: theme が変わったら色を取り直す
  useEffect(() => {
    const element = canvas.current;
    if (element === null) {
      return;
    }
    const ink = resolveColor('var(--dh-primary)');
    const secondary = resolveColor('var(--dh-secondary)');
    const grid = resolveColor('var(--dh-line-soft)');
    const surface = resolveColor('var(--dh-surface)');
    const raised = resolveColor('var(--dh-raised)');
    const line = resolveColor('var(--dh-line)');
    const font = {
      family: getComputedStyle(document.body).fontFamily,
      size: resolvePixels('var(--dh-text-caption)'),
    };
    const scale = (text: string) => ({
      type: 'linear' as const,
      title: { display: true, text, color: secondary, font },
      ticks: { color: secondary, font, maxTicksLimit: 8, maxRotation: 0 },
      grid: { color: grid, tickColor: grid },
      border: { color: line },
    });
    const chart = new Chart(element, {
      type,
      data: {
        datasets: result.chart.datasets.map((dataset, index) => {
          const look = lookOf(index);
          const color = resolveColor(look.color);
          const many = element.clientWidth / dataset.data.length < POINT_GAP;
          return {
            label: dataset.label,
            data: dataset.data,
            borderColor: type === 'line' ? color : surface,
            borderDash: look.dash,
            borderWidth: type === 'line' ? (many ? 1 : 2) : 1,
            backgroundColor: color,
            pointBackgroundColor: color,
            pointBorderColor: surface,
            pointStyle: look.shape,
            pointRadius: many ? (type === 'line' ? 0 : 3) : 4,
            pointHoverRadius: 6,
            pointHitRadius: 8,
            pointHoverBackgroundColor: color,
            pointHoverBorderColor: ink,
          };
        }),
      },
      options: {
        animation: false,
        maintainAspectRatio: false,
        interaction: { mode: 'nearest', intersect: false },
        scales: { x: scale(xLabel), y: scale(yLabel) },
        onClick: (event, hits) => {
          const hit = hits[0];
          if (hit === undefined) {
            return;
          }
          const point = chart.data.datasets[hit.datasetIndex]?.data[
            hit.index
          ] as unknown as ComparisonChartPoint;
          const group = point.group ?? [];
          if (group.length < 2) {
            callbacks.current.onOpen(point);
            return;
          }
          const native = event.native as MouseEvent;
          openMenu(
            group.slice(0, 30).map((one) => ({
              label: `Seed ${seedLabel(one.seed)}: ${score(one.y)}`,
              run: () => callbacks.current.onOpen({ ...point, seed: one.seed }),
            })),
            { x: native.clientX, y: native.clientY },
          );
        },
        onHover: (_event, hits) => {
          element.style.cursor = hits.length > 0 ? 'pointer' : '';
        },
        plugins: {
          // どの線がどの実行かは、すぐ下の表の印が示す。
          legend: { display: false },
          tooltip: {
            backgroundColor: raised,
            borderColor: line,
            borderWidth: 1,
            titleColor: ink,
            bodyColor: secondary,
            titleFont: font,
            bodyFont: font,
            usePointStyle: true,
            callbacks: {
              title: ([item]) => {
                const point = item?.raw as ComparisonChartPoint | undefined;
                if (point === undefined) {
                  return '';
                }
                const group = point.group ?? [];
                return group.length > 1
                  ? `${xLabel} ${point.x}・${group.length} seed`
                  : `Seed ${seedLabel(point.seed)}`;
              },
              // 同じ seed のほかの実行の値も並べる。
              afterBody: ([item]) => {
                const point = item?.raw as ComparisonChartPoint | undefined;
                if (point === undefined || (point.group ?? []).length > 1) {
                  return [];
                }
                return result.chart.datasets
                  .filter((dataset) => dataset.resultId !== point.resultId)
                  .flatMap((dataset) => dataset.data.filter((one) => one.seed === point.seed))
                  .map((one) => `${callbacks.current.nameOf(one.resultId)}: ${score(one.y)}`);
              },
              label: (item) => {
                const point = item.raw as ComparisonChartPoint;
                return ` ${callbacks.current.nameOf(point.resultId)}: ${score(point.y)}`;
              },
            },
          },
        },
      },
    });
    return () => chart.destroy();
  }, [result, type, xLabel, yLabel, theme]);

  return (
    <div className="plot">
      <canvas ref={canvas} role="img" aria-label={`${xLabel}ごとの${yLabel}。値は下の表にもある`} />
      {empty ? <p className="plot-empty dh-message">条件に当てはまるケースがありません。</p> : null}
    </div>
  );
}

function Stats(props: { rows: ComparisonStatsRow[]; nameOf: (id: string) => string }) {
  const { rows, nameOf } = props;
  const filtered = useMemo(() => rows.some((row) => row.filteredCount !== row.totalCount), [rows]);
  return (
    <div className="stats-scroll">
      <table className="stats">
        <thead>
          <tr>
            <th scope="col">実行</th>
            <th scope="col" title="すべての実行の中での、合計スコアの順位">
              順位
            </th>
            {filtered ? (
              <th scope="col" title="絞り込んだケースでの順位">
                絞り込み
              </th>
            ) : null}
            <th scope="col">平均 ± 標準偏差</th>
            <th scope="col" title="すべての実行の中で最良のスコアを出したケースの数">
              最良
            </th>
            <th scope="col" title="この実行だけが最良のスコアを出したケースの数">
              単独最良
            </th>
            <th scope="col">失敗</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => (
            <tr key={row.id}>
              <th scope="row" title={nameOf(row.id)}>
                <span
                  className="series-mark"
                  data-shape={String(lookOf(index).shape)}
                  style={{ background: lookOf(index).color }}
                />
                {nameOf(row.id)}
              </th>
              <td>{row.rank ?? '–'}</td>
              {filtered ? <td>{row.subRank ?? '–'}</td> : null}
              <td>
                {score(row.mean)} ± {score(row.sd)}
              </td>
              <td>{row.bestCount}</td>
              <td>{row.uniqueBestCount}</td>
              <td data-change={row.failCount > 0 ? 'failed' : undefined}>{row.failCount}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
