/** 1 つの実行。前回とベストに比べてどうか、どの seed が悪くなったかを見せる。 */
import type { OverviewDifference, OverviewRun, RunDetail } from '@pahcer/protocol/overview';
import { useMemo } from 'react';
import type { SeedColumn, SeedFilter } from '../shared/messages';
import {
  milliseconds,
  relative,
  relativeChange,
  runName,
  score,
  scoreChange,
  seedLabel,
  seedRange,
  signed,
  startedAt,
} from './format';
import { Failed } from './LiveRun';
import { act, request } from './link';
import { type MenuEntry, openMenu } from './menu';
import { Button, ChangeBar, ChangeCounts, Icon, IconButton, Note, Segmented } from './parts';
import { runMenu } from './RunsView';
import { Rows } from './rows';
import { arrangeSeeds, changeOf, countSeeds, isWorse } from './seeds';
import { NARROW, useDetail, useStore, useWidth } from './store';

export function RunDetailView({ run }: { run: OverviewRun }) {
  const store = useStore();
  const { view, setView, live, reload, fail } = store;
  const { execution } = run;
  const detail = useDetail(execution.id, view.base);
  const narrow = useWidth() < NARROW;
  const messages = live.executionId === execution.id ? (live.messages ?? []) : [];

  return (
    <div className="detail">
      <header className="detail-head">
        {narrow ? (
          <Button
            kind="quiet"
            title="これまでの実行から選ぶ"
            onClick={() => setView({ historyOpen: true })}
          >
            <span className="run-title">{startedAt(execution)}</span>
            <Icon name="chevron-down" />
          </Button>
        ) : (
          <h1>{startedAt(execution)}</h1>
        )}
        {run.isBest ? (
          <span className="dh-flag" title="同じ seed の実行の中で、相対スコアの平均が最も高い">
            ベスト
          </span>
        ) : null}
        <span className="dh-caption">{seedRange(run)}</span>
        <span className="spring" />
        <IconButton
          icon="ellipsis"
          label="この実行への操作"
          onClick={(event) => openMenu(runMenu(store, run), event.currentTarget)}
        />
      </header>
      {execution.outputOnly ? null : (
        <Note
          value={execution.comment}
          onChange={(comment) =>
            request('POST', `/api/executions/${encodeURIComponent(execution.id)}/comment`, {
              comment,
            }).then(reload, fail)
          }
        />
      )}
      {messages.length === 0 ? null : <p className="dh-caption">{messages.join('・')}</p>}
      {execution.outputOnly ? (
        <OutputOnly problem={execution.problem} />
      ) : (
        <Figures
          averageScore={run.averageScore}
          averageRelativeScore={run.averageRelativeScore}
          failed={run.caseCount - run.acCount}
          count={run.caseCount}
          maxTime={run.maxExecutionTime}
        />
      )}
      {detail.state === 'waiting' ? <dh-wait label="seed ごとの結果を読み込み中…" /> : null}
      {detail.state === 'failed' ? (
        <dh-failure heading="seed ごとの結果を読めませんでした" message={detail.error}>
          <div className="dh-empty-actions dh-answers">
            <Button onClick={detail.retry}>再試行</Button>
          </div>
        </dh-failure>
      ) : null}
      {detail.state === 'ready' ? (
        <>
          <Versus detail={detail.value} />
          <SeedTable detail={detail.value} />
        </>
      ) : null}
    </div>
  );
}

function OutputOnly({ problem }: { problem: string | undefined }) {
  if (problem === undefined) {
    return (
      <p className="dh-message">
        pahcer がスコアを書く前に終わった実行です。終わっていたケースの出力だけが残っています。
      </p>
    );
  }
  return (
    <>
      <p className="dh-message" data-tone="warning">
        pahcer
        の結果のファイルを読めないため、スコアを出せません。次のファイルを直すか消してください。
      </p>
      <pre className="output-tail dh-selectable">{problem}</pre>
    </>
  );
}

export function Figures(props: {
  averageScore: number;
  averageRelativeScore: number;
  failed: number;
  count: number;
  total?: number;
  maxTime?: number;
}) {
  return (
    <dl className="figures">
      <div>
        <dt>相対スコア</dt>
        <dd className="lead">{relative(props.averageRelativeScore)}</dd>
      </div>
      <div>
        <dt>平均スコア</dt>
        <dd>{score(props.averageScore)}</dd>
      </div>
      <div>
        <dt>失敗</dt>
        <dd className={props.failed > 0 ? 'bad' : undefined}>{props.failed}</dd>
      </div>
      <div>
        <dt>ケース</dt>
        <dd>
          {props.count}
          {props.total === undefined ? null : ` / ${props.total}`}
        </dd>
      </div>
      {props.maxTime === undefined ? null : (
        <div>
          <dt>最長</dt>
          <dd>{milliseconds(props.maxTime)}</dd>
        </div>
      )}
    </dl>
  );
}

/** 前回とベストのそれぞれとの差。選んだほうが、下の seed の一覧の比べる相手になる。 */
function Versus({ detail }: { detail: RunDetail }) {
  const { view, setView } = useStore();
  const { versusPrevious } = detail.run;
  const { versusBest } = detail;
  if (detail.run.execution.outputOnly) {
    return null;
  }
  if (versusPrevious === null && versusBest === null) {
    return <p className="dh-message">次の実行から、この結果との差がここに出ます。</p>;
  }
  const same = versusPrevious?.base.id === versusBest?.base.id;
  return (
    <div className="versus" role="radiogroup" aria-label="比べる相手">
      {versusPrevious === null ? null : (
        <VersusRow
          name={same ? '前回（ベスト）' : '前回'}
          difference={versusPrevious}
          caseCount={detail.run.caseCount}
          chosen={view.base === 'previous' || same}
          choose={() => setView({ base: 'previous' })}
        />
      )}
      {versusBest === null || same ? null : (
        <VersusRow
          name={detail.run.isBest ? '次点' : 'ベスト'}
          difference={versusBest}
          caseCount={detail.run.caseCount}
          chosen={view.base === 'best'}
          choose={() => setView({ base: 'best' })}
        />
      )}
    </div>
  );
}

function VersusRow(props: {
  name: string;
  difference: OverviewDifference;
  caseCount: number;
  chosen: boolean;
  choose: () => void;
}) {
  const { name, difference, caseCount, chosen, choose } = props;
  const change = relativeChange(difference);
  return (
    // biome-ignore lint/a11y/useSemanticElements: 行の形をした選択肢
    // biome-ignore lint/a11y/useAriaPropsSupportedByRole: 選んだ行の見た目は aria-selected が決める
    <button
      type="button"
      className="dh-row versus-row"
      role="radio"
      aria-checked={chosen}
      aria-selected={chosen}
      title={`seed の一覧を${name}と比べる`}
      onClick={choose}
    >
      <span className="versus-name">
        <span>{name}と比べて</span>
        <span className="dh-row-subtitle">
          {runName(difference.base)}
          {difference.commonSeeds === caseCount ? '' : `（共通の ${difference.commonSeeds} seed）`}
        </span>
      </span>
      <strong className="versus-change" data-worse={change < 0 ? '' : undefined}>
        {signed(change)}
      </strong>
      <span className="versus-score" title="平均スコアの変化">
        {scoreChange(difference)}
      </span>
      <span className="versus-seeds">
        <ChangeBar difference={difference} />
        <ChangeCounts difference={difference} />
      </span>
    </button>
  );
}

const COLUMNS: { column: SeedColumn; label: string; title?: string; descendingFirst?: boolean }[] =
  [
    { column: 'seed', label: 'Seed' },
    { column: 'score', label: 'スコア', descendingFirst: true },
    { column: 'relative', label: '相対' },
    { column: 'change', label: '変化', title: '相対スコアの変化' },
    { column: 'time', label: '時間', descendingFirst: true },
  ];

function SeedTable({ detail }: { detail: RunDetail }) {
  const store = useStore();
  const { view, setView } = store;
  const { seeds } = detail;
  const outputOnly = detail.run.execution.outputOnly === true;
  const compares = detail.base !== null;
  const counts = useMemo(
    () => ({
      worse: countSeeds(seeds, 'worse'),
      better: countSeeds(seeds, 'better'),
      failed: countSeeds(seeds, 'failed'),
    }),
    [seeds],
  );
  // 前に選んだ絞り込みに当てはまる seed がない実行では、すべてを見せる。
  const filter: SeedFilter =
    outputOnly || (view.filter !== 'all' && counts[view.filter] === 0) ? 'all' : view.filter;
  const arranged = useMemo(
    () => arrangeSeeds(seeds, filter, view.sort),
    [seeds, filter, view.sort],
  );
  const open = (seed: number) =>
    setView({ openCase: { seed, executionId: detail.run.execution.id } });

  return (
    <section className="seeds" aria-label="seed ごとの結果">
      {outputOnly ? null : (
        <Segmented<SeedFilter>
          label="seed を絞る"
          value={filter}
          options={[
            { value: 'all', label: `すべて ${seeds.length}` },
            ...(compares
              ? ([
                  { value: 'worse', label: `悪化 ${counts.worse}`, disabled: counts.worse === 0 },
                  {
                    value: 'better',
                    label: `改善 ${counts.better}`,
                    disabled: counts.better === 0,
                  },
                ] as const)
              : []),
            { value: 'failed', label: `失敗 ${counts.failed}`, disabled: counts.failed === 0 },
          ]}
          onChange={(next) => setView({ filter: next })}
        />
      )}
      <div className="seed-row seed-head">
        {COLUMNS.filter(({ column }) => !outputOnly || column === 'seed').map(
          ({ column, label, title, descendingFirst }) => {
            const sorted = view.sort.column === column;
            return (
              <button
                key={column}
                type="button"
                className="dh-hit"
                data-column={column}
                title={title ?? `${label}の順に並べる`}
                onClick={() =>
                  setView({
                    sort: {
                      column,
                      descending: sorted ? !view.sort.descending : descendingFirst === true,
                    },
                  })
                }
              >
                {label}
                {sorted ? <Icon name={view.sort.descending ? 'arrow-down' : 'arrow-up'} /> : null}
              </button>
            );
          },
        )}
      </div>
      <Rows
        items={arranged}
        keyOf={(seed) => String(seed.seed)}
        size="row"
        label="seed ごとの結果"
        onOpen={(seed) => open(seed.seed)}
        onContextMenu={(seed, at) =>
          openMenu(
            [
              { label: '開く', run: () => open(seed.seed) },
              ...caseMenu(store, seed.seed, detail.run.execution.id),
            ],
            at,
          )
        }
        render={(seed) => {
          const change = changeOf(seed);
          return (
            <span className="seed-row">
              <span>{seedLabel(seed.seed)}</span>
              <span>
                {outputOnly ? (
                  ''
                ) : seed.score > 0 ? (
                  score(seed.score)
                ) : (
                  <Failed message={seed.errorMessage} />
                )}
              </span>
              <span>{outputOnly ? '' : relative(seed.relativeScore)}</span>
              <span data-worse={isWorse(seed.change) ? '' : undefined}>
                {change === null ? '' : signed(change)}
              </span>
              <span className="time">{outputOnly ? '' : milliseconds(seed.executionTime)}</span>
            </span>
          );
        }}
      />
    </section>
  );
}

/** 1 つのケースへの操作。 */
export function caseMenu(
  store: ReturnType<typeof useStore>,
  seed: number,
  executionId: string,
): MenuEntry[] {
  const { fail } = store;
  const file = (kind: 'input' | 'output' | 'error', label: string): MenuEntry => ({
    label,
    run: () => act({ name: 'openCaseFile', kind, executionId, seed }).catch(fail),
  });
  return [
    file('input', '入力をエディターで開く'),
    file('output', '出力をエディターで開く'),
    file('error', '標準エラーをエディターで開く'),
    'separator',
    {
      label: 'seed をコピー',
      run: () => act({ name: 'copy', text: String(seed), what: 'seed ' }).catch(fail),
    },
  ];
}
