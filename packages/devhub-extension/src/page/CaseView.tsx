/** 1 つのケース。ビジュアライザの隣に、スコアと出力を見せる。 */
import type { OverviewDifference } from '@pahcer/protocol/overview';
import type { TreeSeedExecution, TreeSeedStats } from '@pahcer/protocol/pahcerTreeData';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { CaseFileKind, CasePlace } from '../shared/messages';
import { milliseconds, relative, runName, score, seedLabel, signed, startedAt } from './format';
import { act } from './link';
import { openMenu } from './menu';
import { Button, Icon, IconButton, Segmented } from './parts';
import { caseMenu } from './RunDetailView';
import { Rows } from './rows';
import { Failed } from './SeedCells';
import { arrangeSeeds, countSeeds } from './seeds';
import { chosenRun, useDetail, useLoaded, useStore } from './store';

interface CaseFile {
  path: string;
  head: string;
  tail: string;
  omittedBytes: number;
}

type Panel = CaseFileKind | 'runs';

export function CaseView({ place }: { place: CasePlace }) {
  const store = useStore();
  const { view, setView, version, hasVisualizer, fail, zoom, setZoom } = store;
  const [chosenPanel, setPanel] = useState<Panel | null>(null);
  const { seed, executionId } = place;

  const run = chosenRun(store);
  const detail = useDetail(view.tab === 'seeds' ? undefined : run?.execution.id, view.base);
  const allSeeds = useLoaded<TreeSeedStats[]>(view.tab === 'seeds' ? '/api/seeds' : null, version);
  const runs = useLoaded<TreeSeedExecution[]>(
    `/api/seeds/${seed}/executions?sort=executionDesc`,
    version,
  );

  // 前後の seed は、開いた一覧に並んでいた順に進む。
  const order = useMemo(() => {
    if (allSeeds.value !== undefined) {
      return allSeeds.value.map((one) => one.seed);
    }
    if (detail.value === undefined) {
      return [];
    }
    const { seeds } = detail.value;
    const filter = countSeeds(seeds, view.filter) === 0 ? 'all' : view.filter;
    return arrangeSeeds(seeds, filter, view.sort).map((one) => one.seed);
  }, [allSeeds.value, detail.value, view.filter, view.sort]);
  const at = order.indexOf(seed);

  const shown = runs.value?.find((one) => one.execution.id === executionId);
  // 失敗したケースは、理由の書かれている標準エラーから見せる。
  const panel =
    chosenPanel ?? (shown !== undefined && shown.testCase.score <= 0 ? 'error' : 'output');
  const step = (by: number) => {
    const next = order[at + by];
    if (next !== undefined) {
      setView({ openCase: { ...place, seed: next } });
    }
  };
  const close = () => setView({ openCase: null });
  // 一覧に戻らずに次々に見られるように、キーでも進める。
  const keys = useRef<(event: KeyboardEvent) => void>(() => undefined);
  keys.current = (event) => {
    const target = event.target as HTMLElement;
    if (
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      target.closest('input, textarea, select, [role="listbox"], [role="menu"]') !== null
    ) {
      return;
    }
    const run = { j: () => step(1), k: () => step(-1), q: close }[event.key];
    if (run !== undefined) {
      event.preventDefault();
      run();
    }
  };
  useEffect(() => {
    const listen = (event: KeyboardEvent) => keys.current(event);
    window.addEventListener('keydown', listen);
    return () => window.removeEventListener('keydown', listen);
  }, []);
  const resize = (by: number) => {
    const next = Math.min(3, Math.max(0.5, Math.round((zoom + by) * 10) / 10));
    setZoom(next);
    act({ name: 'zoom', level: next }).catch(fail);
  };

  return (
    <div className="case">
      <header className="detail-head at-top">
        <IconButton icon="arrow-left" label="戻る (q)" onClick={close} />
        <div className="detail-name">
          <h1>Seed {seedLabel(seed)}</h1>
          {at < 0 ? null : (
            <span className="stepper">
              <IconButton
                icon="chevron-up"
                label="前の seed (k)"
                disabled={at === 0}
                onClick={() => step(-1)}
              />
              <IconButton
                icon="chevron-down"
                label="次の seed (j)"
                disabled={at === order.length - 1}
                onClick={() => step(1)}
              />
              <span className="dh-caption">
                {at + 1} / {order.length}
              </span>
            </span>
          )}
          {hasVisualizer ? (
            <span className="zoom">
              <IconButton icon="zoom-out" label="縮小" onClick={() => resize(-0.1)} />
              <IconButton icon="zoom-in" label="拡大" onClick={() => resize(0.1)} />
            </span>
          ) : null}
        </div>
        <IconButton
          icon="ellipsis"
          label="このケースへの操作"
          onClick={(event) => openMenu(caseMenu(store, seed, executionId), event.currentTarget)}
        />
      </header>
      {runs.value === undefined ? null : (
        <RunChoice
          runs={runs.value}
          shown={executionId}
          previous={detail.value?.run.versusPrevious ?? null}
          best={detail.value?.versusBest ?? null}
          ownIsBest={detail.value?.run.isBest ?? false}
          own={view.tab === 'seeds' ? undefined : run?.execution.id}
          choose={(id) => setView({ openCase: { seed, executionId: id } })}
        />
      )}
      {shown === undefined ? null : <CaseFigures shown={shown} runs={runs.value ?? []} />}
      {hasVisualizer ? null : <SetUpVisualizer />}
      <div className="case-panels">
        <Segmented<Panel>
          label="見るもの"
          value={panel}
          options={[
            { value: 'output', label: '出力' },
            { value: 'error', label: '標準エラー' },
            { value: 'input', label: '入力' },
            { value: 'runs', label: 'ほかの実行' },
          ]}
          onChange={setPanel}
        />
        {panel === 'runs' ? null : (
          <IconButton
            icon="go-to-file"
            label={`${FILE_NAMES[panel]}をエディターで開く`}
            onClick={() =>
              act({ name: 'openCaseFile', kind: panel, executionId, seed }).catch(fail)
            }
          />
        )}
      </div>
      {panel === 'runs' ? (
        <Rows
          items={runs.value ?? []}
          keyOf={(one) => one.execution.id}
          size="row"
          label="この seed のほかの実行"
          selected={executionId}
          onOpen={(one) => setView({ openCase: { seed, executionId: one.execution.id } })}
          render={(one) => (
            <>
              <span className="dh-row-text">
                <span className="dh-row-title">{runName(one.execution)}</span>
              </span>
              <span className="numbers">
                {one.testCase.score > 0 ? (
                  score(one.testCase.score)
                ) : (
                  <Failed message={one.testCase.errorMessage} />
                )}
              </span>
              <span className="numbers">{relative(one.relativeScore)}</span>
            </>
          )}
        />
      ) : (
        <CaseText kind={panel} seed={seed} executionId={executionId} />
      )}
    </div>
  );
}

/** どの実行の出力を見るか。この実行・前回・ベストは 1 回で切り替えられる。 */
function RunChoice(props: {
  runs: TreeSeedExecution[];
  shown: string;
  own: string | undefined;
  previous: OverviewDifference | null;
  best: OverviewDifference | null;
  ownIsBest: boolean;
  choose: (id: string) => void;
}) {
  const { runs, shown, own, previous, best, ownIsBest, choose } = props;
  const has = (id: string) => runs.some((one) => one.execution.id === id);
  const options: { value: string; label: string; title?: string }[] = [];
  const add = (id: string | undefined, label: string) => {
    const found = runs.find((one) => one.execution.id === id);
    if (found !== undefined && !options.some((option) => option.value === id)) {
      options.push({ value: found.execution.id, label, title: runName(found.execution) });
    }
  };
  add(own, 'この実行');
  add(previous?.base.id, '前回');
  add(best?.base.id, ownIsBest ? '次点' : 'ベスト');
  const other = runs.find((one) => one.execution.id === shown);
  if (other !== undefined && !options.some((option) => option.value === shown)) {
    add(shown, startedAt(other.execution));
  }
  if (options.length < 2 || !has(shown)) {
    return null;
  }
  return <Segmented label="出力を見る実行" value={shown} options={options} onChange={choose} />;
}

function CaseFigures({ shown, runs }: { shown: TreeSeedExecution; runs: TreeSeedExecution[] }) {
  const { testCase } = shown;
  const others = runs.filter((one) => one !== shown && one.relativeScore > 0);
  const top = others.reduce<TreeSeedExecution | null>(
    (best, one) => (best === null || one.relativeScore > best.relativeScore ? one : best),
    null,
  );
  return (
    <>
      <dl className="figures">
        <div>
          <dt>相対スコア</dt>
          <dd className="lead">{relative(shown.relativeScore)}</dd>
        </div>
        <div>
          <dt>スコア</dt>
          <dd>{testCase.score > 0 ? score(testCase.score) : <Failed message="" />}</dd>
        </div>
        {top === null ? null : (
          <div title={`ほかの実行で最も良いもの: ${runName(top.execution)}`}>
            <dt>最良との差</dt>
            <dd>{signed(shown.relativeScore - top.relativeScore)}</dd>
          </div>
        )}
        <div>
          <dt>時間</dt>
          <dd>{milliseconds(testCase.executionTime)}</dd>
        </div>
      </dl>
      {testCase.errorMessage === '' ? null : (
        <pre className="output-tail dh-selectable">{testCase.errorMessage}</pre>
      )}
    </>
  );
}

const FILE_NAMES = { input: '入力', output: '出力', error: '標準エラー' };

function CaseText(props: { kind: CaseFileKind; seed: number; executionId: string }) {
  const { version } = useStore();
  const { kind, seed, executionId } = props;
  const query = new URLSearchParams({ kind, seed: String(seed), executionId });
  const file = useLoaded<CaseFile>(`/api/case-file?${query}`, version);
  if (file.state === 'waiting') {
    return <dh-wait label={`${FILE_NAMES[kind]}を読み込み中…`} />;
  }
  if (file.state === 'failed') {
    return (
      <dh-failure heading={`${FILE_NAMES[kind]}を読めませんでした`} message={file.error}>
        <div className="dh-empty-actions dh-answers">
          <Button onClick={file.retry}>再試行</Button>
        </div>
      </dh-failure>
    );
  }
  const { head, tail, omittedBytes } = file.value;
  if (head === '') {
    return <p className="dh-message empty-line">{FILE_NAMES[kind]}はありません。</p>;
  }
  return (
    <pre className="case-text dh-selectable">
      {head}
      {omittedBytes === 0 ? null : (
        <>
          <span className="omitted">
            （途中の {Math.round(omittedBytes / 1024).toLocaleString('ja-JP')} KB
            を省略。全体は右上のボタンでエディターに開けます）
          </span>
          {tail}
        </>
      )}
    </pre>
  );
}

function SetUpVisualizer() {
  const { setHasVisualizer, fail } = useStore();
  const [open, setOpen] = useState(false);
  const [url, setUrl] = useState('');
  const [busy, setBusy] = useState(false);
  if (!open) {
    return (
      <button type="button" className="dh-hit note" data-empty="" onClick={() => setOpen(true)}>
        <Icon name="eye" />
        <span>公式のビジュアライザをここに表示する</span>
      </button>
    );
  }
  return (
    <form
      className="visualizer-form"
      onSubmit={(event) => {
        event.preventDefault();
        setBusy(true);
        act<boolean>({ name: 'setUpVisualizer', url })
          .then((ready) => {
            setHasVisualizer(ready);
          })
          .catch(fail)
          .finally(() => setBusy(false));
      }}
    >
      <label className="labelled">
        <span>問題のページにある、ビジュアライザの URL</span>
        <input
          className="dh-field"
          // biome-ignore lint/a11y/noAutofocus: 押して開いた欄にそのまま書ける
          autoFocus
          placeholder="https://img.atcoder.jp/ahc001/….html"
          value={url}
          onChange={(event) => setUrl(event.target.value)}
        />
      </label>
      <Button kind="quiet" onClick={() => setOpen(false)}>
        キャンセル
      </Button>
      <button type="submit" className="dh-button" disabled={busy || url === ''}>
        {busy ? 'ダウンロード中…' : 'ダウンロード'}
      </button>
    </form>
  );
}
