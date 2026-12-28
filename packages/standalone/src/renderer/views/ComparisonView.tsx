import type { ComparisonData } from '@pahcer/protocol/comparisonData';
import type { TreeExecutionStats } from '@pahcer/protocol/pahcerTreeData';
import { CodeBlock } from '../components/common/CodeBlock';
import { ComparisonPanel } from '../components/Panels/Comparison/ComparisonPanel';
import { useResource } from '../useResource';
import { SourceView } from './SourceView';
import { type Tab, ViewFrame, ViewMessage } from './ViewFrame';

export type ComparisonTab = 'chart' | 'source' | 'diff';

type ComparisonViewProps = {
  compared: TreeExecutionStats[];
  tab: ComparisonTab;
  onTab: (tab: ComparisonTab) => void;
  onRemove: (executionId: string) => void;
  onOpenCase: (executionId: string, seed: number) => void;
  onError: (error: unknown) => void;
  revision: string;
};

type Diff = { status: string; files?: { file: string; patch: string }[] };

/** The checked runs side by side: how they score, and what changed between two. */
export function ComparisonView(props: ComparisonViewProps) {
  const ids = props.compared.map((stats) => stats.execution.id);
  const allCommitted = props.compared.every((stats) => stats.execution.commitHash);
  // One run has its source, two have their difference; more have only the chart.
  const tabs: Tab<ComparisonTab>[] = [{ id: 'chart', label: 'グラフ' }];
  const noCommit = 'Git 連携ありで実行した結果だけ見られます';
  if (ids.length === 1) {
    tabs.push({ id: 'source', label: 'ソース', disabled: allCommitted ? undefined : noCommit });
  } else if (ids.length === 2) {
    tabs.push({ id: 'diff', label: '差分', disabled: allCommitted ? undefined : noCommit });
  }
  const tab = tabs.some((t) => t.id === props.tab && !t.disabled) ? props.tab : 'chart';

  return (
    <ViewFrame
      title=""
      tabs={tabs}
      activeTab={tab}
      onTab={props.onTab}
      actions={
        <div className="chips">
          {props.compared.map((stats) => (
            <span
              className="chip"
              key={stats.execution.id}
              title={stats.execution.comment || undefined}
            >
              {stats.execution.shortTitle}
              <button
                type="button"
                aria-label="選択から外す"
                onClick={() => props.onRemove(stats.execution.id)}
              >
                ×
              </button>
            </span>
          ))}
        </div>
      }
    >
      {ids.length === 0 && <ViewMessage text="実行を選んでください" />}
      {ids.length > 0 && tab === 'chart' && <Chart {...props} ids={ids} />}
      {tab === 'source' && <SourceView executionId={ids[0]} revision={props.revision} />}
      {tab === 'diff' && <DiffFiles ids={ids} revision={props.revision} />}
    </ViewFrame>
  );
}

function Chart(props: ComparisonViewProps & { ids: string[] }) {
  const unscored = props.compared.filter((stats) => stats.execution.outputOnly).length;
  const data = useResource<ComparisonData | null>(
    `/api/comparison?executionIds=${props.ids.map(encodeURIComponent).join(',')}`,
    props.revision,
  );
  if (data.state === 'failed') {
    return <ViewMessage error text="比較データを読み込めませんでした" detail={data.error} />;
  }
  if (data.state !== 'ready') {
    return <ViewMessage text="読み込み中…" />;
  }
  if (unscored === props.ids.length) {
    return (
      <ViewMessage
        text="スコアがありません"
        detail="pahcer が結果を書く前に終わったか、結果を読めない実行です。ケースごとの出力は左の一覧から開けます。"
      />
    );
  }
  return (
    <>
      {unscored > 0 && (
        <div className="notice">
          選んだうち {unscored} 件はスコアがないため、グラフと表には含まれません。
        </div>
      )}
      <ComparisonPanel
        data={data.data}
        selectedCount={props.ids.length}
        onShowVisualizer={props.onOpenCase}
        onError={props.onError}
      />
    </>
  );
}

function DiffFiles(props: { ids: string[]; revision: string }) {
  const diff = useResource<Diff>(
    `/api/diff?executionIds=${props.ids.map(encodeURIComponent).join(',')}`,
    props.revision,
  );
  if (diff.state === 'failed') {
    return <ViewMessage error text="差分を読み込めませんでした" detail={diff.error} />;
  }
  if (diff.state !== 'ready') {
    return <ViewMessage text="読み込み中…" />;
  }
  if (!diff.data.files || diff.data.files.length === 0) {
    return <ViewMessage text="ソースに変更はありません" />;
  }
  return (
    <div className="diffList">
      {diff.data.files.map((file) => (
        <CodeBlock
          key={file.file}
          title={file.file}
          content={file.patch}
          language="diff"
          scrollMode="flow"
        />
      ))}
    </div>
  );
}
