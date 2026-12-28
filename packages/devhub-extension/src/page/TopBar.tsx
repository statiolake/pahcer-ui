import type { LiveRunRequest } from '@pahcer/protocol/live';
import { useRef, useState } from 'react';
import type { ViewState } from '../shared/messages';
import { act } from './link';
import { type MenuEntry, openMenu } from './menu';
import { Button, Icon, IconButton, Segmented } from './parts';
import { useStore } from './store';

export function TopBar() {
  const store = useStore();
  const { start, overview, live, view, setView, fail } = store;
  const contests = start.list.contests;

  const contestMenu = (): MenuEntry[] => [
    ...contests.map((contest) => ({
      label:
        contest.root === '.' || contest.root.endsWith(contest.problemName)
          ? contest.problemName
          : `${contest.problemName}（${contest.root}）`,
      checked: contest.root === start.root,
      run: () => {
        if (contest.root !== start.root) {
          act({ name: 'contest', root: contest.root }).catch(fail);
        }
      },
    })),
    'separator',
    { label: 'コンテストを始める…', run: () => act({ name: 'newContest' }).catch(fail) },
  ];

  const more = (): MenuEntry[] => [
    {
      label: '実行するたびに Git にコミット',
      checked: store.gitIntegration === true,
      run: () => store.setGitIntegration(store.gitIntegration !== true),
    },
    'separator',
    {
      label: '最後の実行の表示を開く',
      disabled: live.startTimeMillis === 0 ? 'まだ実行していません' : undefined,
      run: () => act({ name: 'openLog' }).catch(fail),
    },
    { label: '再読み込み', run: () => act({ name: 'reload' }).catch(fail) },
  ];

  return (
    <div className="dh-toolbar top-bar" role="toolbar" aria-label="操作">
      <Button
        kind="quiet"
        title="コンテストを切り替える"
        onClick={(event) => openMenu(contestMenu(), event.currentTarget)}
      >
        <span className="contest-name">{overview.problemName}</span>
        <Icon name="chevron-down" />
      </Button>
      <Segmented<ViewState['tab']>
        label="表示"
        value={view.tab}
        options={[
          { value: 'runs', label: '実行結果' },
          { value: 'compare', label: '比較' },
          { value: 'seeds', label: 'Seed' },
        ]}
        onChange={(tab) => setView({ tab, openCase: null })}
      />
      <span className="spring" />
      <RunControls />
      <IconButton
        icon="ellipsis"
        label="その他"
        onClick={(event) => openMenu(more(), event.currentTarget)}
      />
    </div>
  );
}

function RunControls() {
  const store = useStore();
  const { overview, live, setView, fail } = store;
  const [asked, setAsked] = useState(false);

  const run = (request: LiveRunRequest) => {
    setAsked(true);
    act({ name: 'run', request })
      .then((started) => {
        if (started !== null) {
          setView({ tab: 'runs', runId: '', openCase: null, historyOpen: false });
        }
      })
      .catch(fail)
      .finally(() => setAsked(false));
  };

  if (live.running) {
    return (
      <Button
        title="実行の様子を見る"
        onClick={() => setView({ tab: 'runs', runId: '', openCase: null, historyOpen: false })}
      >
        実行中 {live.done} / {live.total}
      </Button>
    );
  }
  return (
    <span className="run-controls">
      <Button
        title={`seed ${overview.startSeed}–${overview.endSeed - 1} を実行`}
        disabled={asked}
        onClick={() => run({})}
      >
        <Icon name="play" />
        実行
      </Button>
      <RunOptions run={run} />
    </span>
  );
}

function RunOptions({ run }: { run: (request: LiveRunRequest) => void }) {
  const { overview } = useStore();
  const panel = useRef<HTMLDivElement>(null);
  const [first, setFirst] = useState(String(overview.startSeed));
  const [last, setLast] = useState(String(overview.endSeed - 1));
  const [comment, setComment] = useState('');
  const [freeze, setFreeze] = useState(false);
  const from = Number(first);
  const to = Number(last);
  const valid =
    first !== '' && last !== '' && Number.isInteger(from) && Number.isInteger(to) && from >= 0;
  const problem = !valid
    ? '0 以上の整数を入力してください'
    : to < from
      ? '終わりは始まり以上にしてください'
      : null;

  return (
    <>
      <button
        type="button"
        className="dh-icon-button"
        title="範囲などを指定して実行"
        aria-label="範囲などを指定して実行"
        popoverTarget="run-options"
      >
        <Icon name="settings" />
      </button>
      <div
        ref={panel}
        id="run-options"
        className="dh-float"
        data-shape="panel"
        popover="auto"
        role="dialog"
        aria-label="範囲などを指定して実行"
      >
        <form
          className="run-options"
          onSubmit={(event) => {
            event.preventDefault();
            if (problem === null) {
              panel.current?.hidePopover();
              run({ startSeed: from, endSeed: to + 1, freezeBestScores: freeze, comment });
              setComment('');
            }
          }}
        >
          <div className="labelled">
            <span id="seed-range">seed</span>
            <span className="seed-range">
              <input
                className="dh-field"
                inputMode="numeric"
                aria-label="始まりの seed"
                aria-invalid={problem !== null}
                value={first}
                onChange={(event) => setFirst(event.target.value)}
              />
              から
              <input
                className="dh-field"
                inputMode="numeric"
                aria-label="終わりの seed"
                aria-invalid={problem !== null}
                value={last}
                onChange={(event) => setLast(event.target.value)}
              />
              まで
            </span>
            {problem === null ? null : (
              <p className="dh-field-note" data-tone="error">
                {problem}
              </p>
            )}
          </div>
          <label className="labelled">
            <span>メモ</span>
            <input
              className="dh-field"
              placeholder="何を試すか"
              value={comment}
              onChange={(event) => setComment(event.target.value)}
            />
          </label>
          <label className="check">
            <input
              type="checkbox"
              className="dh-checkbox"
              checked={freeze}
              onChange={(event) => setFreeze(event.target.checked)}
            />
            pahcer のベストスコアを更新しない
          </label>
          <div className="dh-answers">
            <button
              type="submit"
              className="dh-button"
              data-kind="primary"
              disabled={problem !== null}
            >
              この設定で実行
            </button>
          </div>
        </form>
      </div>
    </>
  );
}
