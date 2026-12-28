import type { TreeExecutionCases } from '@pahcer/protocol/pahcerTreeData';
import { useEffect, useRef, useState } from 'react';

import { fetchJson } from '../api';
import { CodeBlock } from '../components/common/CodeBlock';
import { IconButton } from '../components/common/IconButton';
import { IconExternal } from '../components/Tree/icons';
import { useResource } from '../useResource';
import { formatBytes, formatExecutionTime, formatSeed } from '../utils/format';
import { type Tab, ViewFrame, ViewMessage } from './ViewFrame';

export type CaseTab = 'visualizer' | 'input' | 'output' | 'error';

const TABS: Tab<CaseTab>[] = [
  { id: 'visualizer', label: 'ビジュアライザ' },
  { id: 'input', label: '入力' },
  { id: 'output', label: '出力' },
  { id: 'error', label: '標準エラー' },
];

type CaseViewProps = {
  executionId: string;
  seed: number;
  tab: CaseTab;
  onTab: (tab: CaseTab) => void;
  revision: string;
  authToken: string;
  onError: (error: unknown) => void;
};

/** One test case. Every tab shows this same case. */
export function CaseView(props: CaseViewProps) {
  const cases = useResource<TreeExecutionCases | null>(
    `/api/executions/${encodeURIComponent(props.executionId)}/cases`,
    props.revision,
  );
  const entry =
    cases.state === 'ready'
      ? cases.data?.cases.find((c) => c.testCase.seed === props.seed)
      : undefined;

  const outputOnly = cases.state === 'ready' && cases.data?.executionStats.execution.outputOnly;

  // Fixed width and right-aligned, so loading it moves nothing.
  const result = (
    <span
      className={
        entry && !outputOnly && entry.testCase.score <= 0 ? 'caseResult danger' : 'caseResult'
      }
    >
      {outputOnly && 'スコアなし'}
      {entry && !outputOnly
        ? `${entry.testCase.score.toLocaleString()} (${entry.relativeScore.toFixed(2)}%) · ${formatExecutionTime(entry.testCase.executionTime)}`
        : ''}
    </span>
  );

  return (
    <ViewFrame
      title={<strong>Seed {formatSeed(props.seed)}</strong>}
      tabs={TABS}
      activeTab={props.tab}
      onTab={props.onTab}
      actions={
        <>
          {result}
          <IconButton
            icon={<IconExternal />}
            label="ブラウザで開く"
            disabled={props.tab !== 'visualizer'}
            onClick={() =>
              window.open(externalVisualizerUrl(props), '_blank', 'noopener,noreferrer')
            }
          />
        </>
      }
    >
      {entry?.testCase.errorMessage && (
        <div className="notice error" role="alert">
          {entry.testCase.errorMessage}
        </div>
      )}
      {/* The visualizer stays loaded while switching tabs and cases. */}
      <div className={props.tab === 'visualizer' ? 'fill' : 'hidden'}>
        <Visualizer
          executionId={props.executionId}
          seed={props.seed}
          foundOutput={entry?.testCase.foundOutput ?? true}
          onError={props.onError}
        />
      </div>
      {props.tab !== 'visualizer' && (
        <CaseFile
          kind={props.tab}
          executionId={props.executionId}
          seed={props.seed}
          revision={props.revision}
          authToken={props.authToken}
        />
      )}
    </ViewFrame>
  );
}

/** The token authorizes the browser, a new client, for this page. */
function externalVisualizerUrl(props: { executionId: string; seed: number; authToken: string }) {
  return `/api/visualizer/frame?${new URLSearchParams({
    seed: String(props.seed),
    executionId: props.executionId,
    token: props.authToken,
  })}`;
}

type CaseFileExcerpt = { path: string; head: string; tail: string; omittedBytes: number };

function CaseFile(props: {
  kind: Exclude<CaseTab, 'visualizer'>;
  executionId: string;
  seed: number;
  revision: string;
  authToken: string;
}) {
  const query = new URLSearchParams({
    kind: props.kind,
    seed: String(props.seed),
    executionId: props.executionId,
  });
  const file = useResource<CaseFileExcerpt>(`/api/case-file?${query}`, props.revision);
  if (file.state === 'failed') {
    return <ViewMessage error text="ファイルを読み込めませんでした" detail={file.error} />;
  }
  if (file.state !== 'ready') {
    return <ViewMessage text="読み込み中…" />;
  }
  const { path, head, tail, omittedBytes } = file.data;
  if (head === '') {
    return <ViewMessage text="ファイルがないか、空です" detail={path} />;
  }
  if (omittedBytes === 0) {
    return <CodeBlock title={path} content={head} scrollMode="flow" />;
  }
  // ブラウザは別のクライアントなので、このページを開くためのトークンを渡す。
  const rawUrl = `/api/case-file/raw?${query}&token=${encodeURIComponent(props.authToken)}`;
  return (
    <>
      <div className="notice excerptNotice">
        <span>
          大きいファイルなので、途中の {formatBytes(omittedBytes)} を省いて表示しています。
        </span>
        <button type="button" onClick={() => window.open(rawUrl, '_blank', 'noopener,noreferrer')}>
          全体をブラウザで開く
        </button>
      </div>
      <CodeBlock title={path} subtitle="先頭" content={head} scrollMode="flow" />
      <CodeBlock title={path} subtitle="末尾" content={tail} scrollMode="flow" />
    </>
  );
}

type VisualizerProps = {
  executionId: string;
  seed: number;
  foundOutput: boolean;
  onError: (error: unknown) => void;
};

function Visualizer(props: VisualizerProps) {
  const [revision, setRevision] = useState(0);
  const status = useResource<{ htmlFileName: string }>('/api/visualizer/status', String(revision));
  if (status.state === 'failed') {
    return <ViewMessage error text="ビジュアライザを確認できませんでした" detail={status.error} />;
  }
  if (status.state !== 'ready') {
    return <ViewMessage text="読み込み中…" />;
  }
  if (!status.data.htmlFileName) {
    return <VisualizerSetup onDone={() => setRevision((r) => r + 1)} onError={props.onError} />;
  }
  if (!props.foundOutput) {
    return <ViewMessage text="このケースの出力は保存されていません" />;
  }
  return (
    <VisualizerFrame
      htmlFileName={status.data.htmlFileName}
      executionId={props.executionId}
      seed={props.seed}
    />
  );
}

/**
 * The page loads once; changing the case hands the new data to it, so a
 * visualizer that compiles WebAssembly does not start over on every case.
 */
function VisualizerFrame(props: { htmlFileName: string; executionId: string; seed: number }) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [initial] = useState(() => ({ executionId: props.executionId, seed: props.seed }));
  const [loaded, setLoaded] = useState(false);
  const src = `/api/visualizer/frame?${new URLSearchParams({
    htmlFileName: props.htmlFileName,
    seed: String(initial.seed),
    executionId: initial.executionId,
  })}`;

  useEffect(() => {
    if (loaded) {
      frame.current?.contentWindow?.postMessage(
        { type: 'pahcer:updateTestCase', seed: props.seed, executionId: props.executionId },
        window.location.origin,
      );
    }
  }, [loaded, props.executionId, props.seed]);

  return (
    <div className="visualizer">
      <iframe ref={frame} title="ビジュアライザ" src={src} onLoad={() => setLoaded(true)} />
    </div>
  );
}

function VisualizerSetup(props: { onDone: () => void; onError: (error: unknown) => void }) {
  const [url, setUrl] = useState('');
  const [downloading, setDownloading] = useState(false);
  const valid = /^https:\/\/img\.atcoder\.jp\/.+\.html(\?.*)?$/.test(url.trim());

  async function download() {
    setDownloading(true);
    try {
      await fetchJson('/api/visualizer/download', {
        method: 'POST',
        body: JSON.stringify({ url: url.trim() }),
      });
      props.onDone();
    } catch (error) {
      props.onError(error);
    } finally {
      setDownloading(false);
    }
  }

  return (
    <form
      className="setupForm"
      onSubmit={(event) => {
        event.preventDefault();
        if (valid) {
          void download();
        }
      }}
    >
      <strong>ビジュアライザを設定</strong>
      <span className="fieldHelp">
        問題ページにある公式ビジュアライザの URL
        を入力してください。ワークスペースに保存して、以降はオフラインで使います。
      </span>
      <div className="inlineFields">
        <input
          type="url"
          value={url}
          placeholder="https://img.atcoder.jp/ahc000/xxxx.html?lang=ja"
          onChange={(event) => setUrl(event.target.value)}
        />
        <button type="submit" className="button primary" disabled={!valid || downloading}>
          {downloading ? 'ダウンロード中…' : 'ダウンロード'}
        </button>
      </div>
    </form>
  );
}
