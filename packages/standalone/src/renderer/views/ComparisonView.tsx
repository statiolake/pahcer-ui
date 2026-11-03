import type { ComparisonData } from '@pahcer/protocol/comparisonData';
import type { TreeExecutionStats } from '@pahcer/protocol/pahcerTreeData';
import { CodeBlock } from '../components/common/CodeBlock';
import { ComparisonPanel } from '../components/Panels/Comparison/ComparisonPanel';
import { useResource } from '../useResource';
import { type Tab, ViewFrame, ViewMessage } from './ViewFrame';

export type ComparisonTab = 'chart' | 'diff';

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
  const diffable =
    props.compared.length === 2 && props.compared.every((s) => s.execution.commitHash);
  const tabs: Tab<ComparisonTab>[] = [
    { id: 'chart', label: 'グラフ' },
    {
      id: 'diff',
      label: '差分',
      disabled: diffable ? undefined : 'Git 連携ありで実行した結果を 2 つ選ぶと差分を見られます',
    },
  ];
  const tab = diffable ? props.tab : 'chart';

  return (
    <ViewFrame
      title={
        <div className="chips">
          {props.compared.map((stats) => (
            <span className="chip" key={stats.execution.id}>
              {stats.execution.shortTitle}
              <button
                type="button"
                aria-label="比較から外す"
                onClick={() => props.onRemove(stats.execution.id)}
              >
                ×
              </button>
            </span>
          ))}
        </div>
      }
      tabs={tabs}
      activeTab={tab}
      onTab={props.onTab}
    >
      {ids.length === 0 && <ViewMessage text="比較する実行のチェックボックスを入れてください" />}
      {ids.length > 0 && tab === 'chart' && <Chart {...props} ids={ids} />}
      {ids.length > 0 && tab === 'diff' && <DiffFiles ids={ids} revision={props.revision} />}
    </ViewFrame>
  );
}

function Chart(props: ComparisonViewProps & { ids: string[] }) {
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
  return (
    <ComparisonPanel
      data={data.data}
      selectedCount={props.ids.length}
      onShowVisualizer={props.onOpenCase}
      onError={props.onError}
    />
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
