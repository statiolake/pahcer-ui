/** 実行の一覧と、選んだ実行が前やベストに比べてどうかを見せる。 */
import type { OverviewRun } from '@pahcer/protocol/overview';
import { useRef } from 'react';
import { relative, relativeChange, runName, score, signed, startedAt } from './format';
import { LiveRun, RunFailure } from './LiveRun';
import { act } from './link';
import { type MenuEntry, openMenu } from './menu';
import { Button, Icon, IconButton } from './parts';
import { RunDetailView } from './RunDetailView';
import { Rows } from './rows';
import { chosenRun, NARROW, type Store, useStore, useWidth } from './store';

export function RunsView() {
  const store = useStore();
  const { overview, live, view } = store;
  const wide = useWidth() >= NARROW;

  if (overview.runs.length === 0 && !live.running && live.error === '') {
    return (
      <dh-empty
        heading="まだ実行していません"
        message={`「実行」を押すと seed ${overview.startSeed}–${overview.endSeed - 1} を走らせ、結果をここに並べます。`}
      />
    );
  }
  const detail = view.runId === '' && showsLive(store) ? <LiveOrFailure /> : <Chosen />;
  if (overview.runs.length === 0) {
    return detail;
  }
  if (!wide) {
    return view.historyOpen ? <History /> : detail;
  }
  return (
    <div className="columns">
      <div className="history-column" id="history">
        <History />
      </div>
      <dh-splitter for="history" min="180" max="480" aria-label="一覧の幅" />
      <div className="detail-column">{detail}</div>
    </div>
  );
}

/** 最新の場所に、実行中の様子か、結果を残せなかった理由を出すか。 */
function showsLive({ live, overview }: Store): boolean {
  if (live.running) {
    return true;
  }
  const newest = overview.runs[0];
  const recorded = newest !== undefined && newest.execution.startTimeMillis >= live.startTimeMillis;
  return (
    live.error !== '' && live.executionId === '' && !(recorded && !newest.execution.outputOnly)
  );
}

function LiveOrFailure() {
  const { live } = useStore();
  return live.running ? <LiveRun /> : <RunFailure />;
}

function Chosen() {
  const store = useStore();
  const run = chosenRun(store);
  return run === undefined ? null : <RunDetailView key={run.execution.id} run={run} />;
}

/** 実行への操作。一覧の右クリックと、詳細の「その他」で同じものを出す。 */
export function runMenu(store: Store, run: OverviewRun): MenuEntry[] {
  const { overview, view, setView, fail } = store;
  const { id, commitHash, outputOnly } = run.execution;
  const compared = view.compared.includes(id);
  const previous = run.versusPrevious?.base;
  const recorded = commitHash !== undefined && commitHash !== '';
  const unrecorded = recorded ? undefined : 'Git 連携をオンにして実行すると見られます';
  return [
    {
      label: compared ? '比較から外す' : '比較に追加',
      disabled: outputOnly ? 'スコアがないので比べられません' : undefined,
      run: () =>
        setView({
          compared: compared
            ? view.compared.filter((one) => one !== id)
            : // 新しい順を保つ。
              overview.runs
                .map((one) => one.execution.id)
                .filter((one) => one === id || view.compared.includes(one)),
        }),
    },
    'separator',
    {
      label: '前回とのソースコードの差分',
      disabled: unrecorded ?? (previous === undefined ? '前の実行がありません' : undefined),
      run: () => {
        if (previous !== undefined) {
          act({ name: 'diff', executionIds: [previous.id, id] }).catch(fail);
        }
      },
    },
    {
      label: 'ソースコードを見る',
      disabled: unrecorded,
      run: () => act({ name: 'source', executionId: id }).catch(fail),
    },
    {
      label: 'コミットハッシュをコピー',
      disabled: unrecorded,
      run: () =>
        act({ name: 'copy', text: commitHash ?? '', what: 'コミットハッシュ' }).catch(fail),
    },
  ];
}

export function History() {
  const store = useStore();
  const { overview, live, view, setView, fail } = store;
  const now = useRef(new Date()).current;
  const latestShown = view.runId === '' && showsLive(store);
  const selected = latestShown ? undefined : chosenRun(store)?.execution.id;
  const compared = view.compared.filter((id) =>
    overview.runs.some((run) => run.execution.id === id),
  );
  const [first, second] = compared;
  return (
    <section className="history" aria-label="これまでの実行">
      {live.running ? (
        <button
          type="button"
          className="dh-row live-row"
          aria-pressed={latestShown}
          onClick={() => setView({ runId: '', historyOpen: false })}
        >
          <dh-wait line label={`実行中 ${live.done} / ${live.total}`} />
        </button>
      ) : null}
      <Rows
        items={overview.runs}
        keyOf={(run) => run.execution.id}
        size="double"
        label="これまでの実行"
        selected={selected}
        onOpen={(run) =>
          setView({
            // 最新を選んだら、次の実行が終わったときもその最新を追う。
            runId: run === overview.runs[0] && !showsLive(store) ? '' : run.execution.id,
            historyOpen: false,
          })
        }
        onContextMenu={(run, at) => openMenu(runMenu(store, run), at)}
        render={(run) => (
          <HistoryRow
            run={run}
            title={startedAt(run.execution, now)}
            compared={compared.includes(run.execution.id)}
          />
        )}
      />
      {first === undefined ? null : (
        <div className="selection-bar">
          <span className="dh-toolbar-text">{compared.length} 件</span>
          <span className="spring" />
          {second !== undefined && compared.length === 2 ? (
            <Button
              kind="quiet"
              title="2 つの実行のソースコードの差分"
              onClick={() => act({ name: 'diff', executionIds: [second, first] }).catch(fail)}
            >
              差分
            </Button>
          ) : null}
          <Button onClick={() => setView({ tab: 'compare', historyOpen: false })}>
            グラフで比べる
          </Button>
          <IconButton
            icon="close"
            label="選択をすべて外す"
            onClick={() => setView({ compared: [] })}
          />
        </div>
      )}
    </section>
  );
}

export function HistoryRow(props: { run: OverviewRun; title: string; compared: boolean }) {
  const { run, title, compared } = props;
  const { execution, isBest, versusPrevious } = run;
  const failed = run.caseCount - run.acCount;
  if (execution.outputOnly) {
    return (
      <span className="dh-row-text">
        <span className="dh-row-title">{title}</span>
        {execution.problem === undefined ? (
          <span className="dh-row-subtitle">途中で終わった実行（出力のみ）</span>
        ) : (
          <span className="dh-row-subtitle" data-change="failed" title={execution.problem}>
            結果を読めません
          </span>
        )}
      </span>
    );
  }
  const change = versusPrevious === null ? null : relativeChange(versusPrevious);
  return (
    <>
      <span className="dh-row-text" title={runName(execution)}>
        <span className="dh-row-title">
          {compared ? <Icon name="graph-line" /> : null}
          {execution.comment === '' ? title : execution.comment}
        </span>
        <span className="dh-row-subtitle">
          {execution.comment === '' ? '' : `${title}・`}
          {failed > 0 ? <span data-change="failed">失敗 {failed}・</span> : null}
          {score(run.averageScore)}・{run.caseCount} 件
        </span>
      </span>
      <span className="history-numbers">
        <span className="history-score">
          {isBest ? (
            <span className="best" title="同じ seed の実行の中で、相対スコアの平均が最も高い">
              <Icon name="star-full" />
            </span>
          ) : null}
          {relative(run.averageRelativeScore)}
        </span>
        <span
          className="dh-row-subtitle"
          data-change={change !== null && change < 0 ? 'worse' : undefined}
        >
          {change === null ? '' : signed(change)}
        </span>
      </span>
    </>
  );
}
