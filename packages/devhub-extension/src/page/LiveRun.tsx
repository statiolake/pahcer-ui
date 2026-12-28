/** 走っている実行の途中経過と、結果を残せなかった実行の理由。 */
import { useEffect, useState } from 'react';
import {
  elapsed,
  milliseconds,
  relative,
  relativeChange,
  runName,
  score,
  seedLabel,
  signed,
} from './format';
import { act, request } from './link';
import { Button, ChangeBar, ChangeCounts, IconButton, Note } from './parts';
import { Figures } from './RunDetailView';
import { isWorse } from './seeds';
import { NARROW, useStore, useWidth } from './store';

const PHASES = {
  '': '準備中…',
  preparing: '準備中…',
  compiling: 'コンパイル中…',
  cases: '実行中…',
  saving: '結果を保存中…',
};

export function LiveRun() {
  const { live, fail } = useStore();
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const versus = live.versusPrevious;
  const recent = live.recentCases ?? [];
  const output = live.outputTail ?? [];
  const started = live.done > 0;
  return (
    <div className="detail">
      <header className="detail-head">
        <h1 aria-live="polite">{live.stopping ? '停止中…' : PHASES[live.phase]}</h1>
        <span className="dh-caption">{elapsed(now - live.startTimeMillis)}</span>
        <span className="spring" />
        <PastRuns />
        <Button
          disabled={live.stopping}
          onClick={() => request('POST', '/api/live/stop').catch(fail)}
        >
          停止
        </Button>
      </header>
      <Note
        value={live.comment}
        onChange={(comment) => request('POST', '/api/live/comment', { comment }).catch(fail)}
      />
      <div
        className="dh-progress"
        role="progressbar"
        aria-label="終わったケース"
        aria-valuemin={0}
        aria-valuemax={live.total}
        aria-valuenow={live.done}
      >
        {started ? (
          <div
            className="dh-progress-bar"
            style={{ width: `${(live.done / live.total) * 100}%` }}
          />
        ) : (
          <div className="dh-progress-bar" data-indeterminate="" />
        )}
      </div>
      {started ? (
        <>
          <Figures
            averageScore={live.averageScore}
            averageRelativeScore={live.averageRelativeScore}
            failed={live.failed}
            count={live.done}
            total={live.total}
          />
          {versus === null ? null : (
            <div className="versus-live">
              <span>ここまでを前回（{runName(versus.base)}）と比べると</span>
              <strong data-worse={relativeChange(versus) < 0 ? '' : undefined}>
                {signed(relativeChange(versus))}
              </strong>
              <ChangeBar difference={versus} />
              <ChangeCounts difference={versus} />
            </div>
          )}
          <h2>終わったばかりのケース</h2>
          <div className="recent">
            {recent.map((one) => (
              <div key={one.seed} className="seed-row recent-row">
                <span>{seedLabel(one.seed)}</span>
                <span>
                  {one.score > 0 ? score(one.score) : <Failed message={one.errorMessage} />}
                </span>
                <span>{relative(one.relativeScore)}</span>
                <span data-worse={isWorse(one.change) ? '' : undefined}>{CHANGES[one.change]}</span>
                <span className="time">{milliseconds(one.executionTime)}</span>
              </div>
            ))}
          </div>
        </>
      ) : output.length === 0 ? null : (
        <pre className="output-tail dh-selectable">{output.join('\n')}</pre>
      )}
    </div>
  );
}

/** 一覧を並べて出せない幅で、一覧に移るためのボタン。 */
function PastRuns() {
  const { overview, setView } = useStore();
  if (useWidth() >= NARROW || overview.runs.length === 0) {
    return null;
  }
  return (
    <IconButton
      icon="history"
      label="これまでの実行"
      onClick={() => setView({ historyOpen: true })}
    />
  );
}

export function Failed({ message }: { message: string }) {
  return (
    <span className="bad" title={message}>
      失敗
    </span>
  );
}

const CHANGES = {
  none: '',
  better: '改善',
  recovered: '改善',
  same: '同じ',
  worse: '悪化',
  failed: '失敗',
};

export function RunFailure() {
  const { live, setView, overview, fail } = useStore();
  const newest = overview.runs[0];
  const [first = '', ...rest] = live.error.split('\n');
  // 止めたことは見出しが言っている。
  const reason = live.stopped ? first.replace(/ \(実行を止めました\)$/, '') : first;
  const heading = live.stopped ? '実行を止めました' : '実行できませんでした';
  return (
    <div className="detail">
      <header className="detail-head">
        <h1>
          {live.stopped ? null : <span className="dh-severity dh-severity-error" />}
          {heading}
        </h1>
        <span className="spring" />
        <PastRuns />
      </header>
      <p className="dh-message dh-selectable">{reason}</p>
      {rest.length === 0 ? null : (
        <pre className="output-tail dh-selectable">{rest.join('\n')}</pre>
      )}
      <div className="flow">
        <Button onClick={() => act({ name: 'openLog' }).catch(fail)}>pahcer の表示を開く</Button>
        {newest === undefined ? null : (
          <Button kind="quiet" onClick={() => setView({ runId: newest.execution.id })}>
            最新の結果を見る
          </Button>
        )}
      </div>
    </div>
  );
}
