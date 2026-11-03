import type { TreeExecutionStats } from '@pahcer/protocol/pahcerTreeData';
import { useState } from 'react';

import { CodeBlock } from '../components/common/CodeBlock';
import { useResource } from '../useResource';
import { formatSeed } from '../utils/format';
import { type Tab, ViewFrame, ViewMessage } from './ViewFrame';

export type ExecutionTab = 'summary' | 'source';

type SourcePreparation = { status: 'ready'; files: string[] } | { status: string };

type ExecutionViewProps = {
  stats: TreeExecutionStats;
  tab: ExecutionTab;
  onTab: (tab: ExecutionTab) => void;
  onSaveComment: (comment: string) => void;
  onOpenCase: (seed: number) => void;
  revision: string;
};

/** One run: what it scored, and the code that produced it. */
export function ExecutionView(props: ExecutionViewProps) {
  const execution = props.stats.execution;
  const tabs: Tab<ExecutionTab>[] = [
    { id: 'summary', label: '概要' },
    {
      id: 'source',
      label: 'ソース',
      disabled: execution.commitHash
        ? undefined
        : 'Git 連携ありで実行した結果だけソースを見られます',
    },
  ];
  const tab = execution.commitHash ? props.tab : 'summary';

  return (
    <ViewFrame
      title={<strong>{execution.longTitle}</strong>}
      tabs={tabs}
      activeTab={tab}
      onTab={props.onTab}
    >
      {tab === 'summary' ? (
        <Summary {...props} key={execution.id} />
      ) : (
        <Source executionId={execution.id} revision={props.revision} />
      )}
    </ViewFrame>
  );
}

function Summary(props: ExecutionViewProps) {
  const { stats } = props;
  const [comment, setComment] = useState(stats.execution.comment);

  function save() {
    if (comment !== stats.execution.comment) {
      props.onSaveComment(comment);
    }
  }

  return (
    <div className="summary">
      <input
        className="commentInput"
        value={comment}
        placeholder="コメントを追加"
        aria-label="コメント"
        onChange={(event) => setComment(event.target.value)}
        onBlur={save}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.currentTarget.blur();
          } else if (event.key === 'Escape') {
            setComment(stats.execution.comment);
          }
        }}
      />
      <dl className="statsGrid">
        <Stat label="AC" value={`${stats.acCount} / ${stats.caseCount}`} />
        <Stat label="合計スコア" value={stats.totalScore.toLocaleString()} />
        <Stat label="平均スコア" value={stats.averageScore.toFixed(1)} />
        <Stat label="平均相対スコア" value={`${stats.averageRelativeScore.toFixed(2)}%`} />
        <Stat label="最大実行時間" value={`${(stats.maxExecutionTime * 1000).toFixed(0)}ms`} />
        <Stat label="コミット" value={stats.execution.commitHash?.slice(0, 7) ?? '—'} />
      </dl>
      {stats.waSeeds.length > 0 && (
        <section>
          <h3>WA のケース</h3>
          <div className="chips">
            {stats.waSeeds.map((seed) => (
              <button
                type="button"
                className="chip danger"
                key={seed}
                onClick={() => props.onOpenCase(seed)}
              >
                {formatSeed(seed)}
              </button>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}

function Stat(props: { label: string; value: string }) {
  return (
    <div>
      <dt>{props.label}</dt>
      <dd>{props.value}</dd>
    </div>
  );
}

function Source(props: { executionId: string; revision: string }) {
  const id = encodeURIComponent(props.executionId);
  const preparation = useResource<SourcePreparation>(`/api/source/${id}/prepare`, props.revision);
  const files =
    preparation.state === 'ready' && 'files' in preparation.data ? preparation.data.files : [];
  const [chosen, setChosen] = useState<string | null>(null);
  const file = chosen && files.includes(chosen) ? chosen : (files[0] ?? null);
  const content = useResource<{ content: string }>(
    file ? `/api/source/${id}/content?file=${encodeURIComponent(file)}` : null,
    props.revision,
  );

  if (preparation.state === 'failed') {
    return <ViewMessage error text="ソースを読み込めませんでした" detail={preparation.error} />;
  }
  if (preparation.state !== 'ready') {
    return <ViewMessage text="読み込み中…" />;
  }
  if (files.length === 0) {
    return <ViewMessage text="ソースファイルが見つかりません" />;
  }
  return (
    <div className="sourceLayout">
      <ul className="fileList">
        {files.map((name) => (
          <li key={name}>
            <button
              type="button"
              className={name === file ? 'selected' : ''}
              onClick={() => setChosen(name)}
            >
              {name}
            </button>
          </li>
        ))}
      </ul>
      <div className="sourceContent">
        {content.state === 'failed' && (
          <ViewMessage error text="ファイルを読み込めませんでした" detail={content.error} />
        )}
        {content.state === 'ready' && file && (
          <CodeBlock title={file} content={content.data.content} scrollMode="flow" />
        )}
      </div>
    </div>
  );
}
