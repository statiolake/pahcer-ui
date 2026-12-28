/** seed ごとに、これまでの実行をまとめて見る。苦手な入力を探すためのもの。 */
import type { TreeSeedExecution, TreeSeedStats } from '@pahcer/protocol/pahcerTreeData';
import { useMemo, useState } from 'react';
import { relative, score, seedLabel } from './format';
import { request } from './link';
import { Button, Icon } from './parts';
import { Rows } from './rows';
import { useLoaded, useStore } from './store';

type Column = 'seed' | 'best' | 'average' | 'relative' | 'count';

const COLUMNS: { column: Column; label: string; title: string }[] = [
  { column: 'seed', label: 'Seed', title: 'seed の順に並べる' },
  { column: 'best', label: 'ベスト', title: 'これまでの最良のスコア' },
  { column: 'average', label: '平均', title: 'これまでの平均スコア' },
  {
    column: 'relative',
    label: '平均の相対',
    title: '相対スコアの平均。低いほど、実行ごとの差が大きい',
  },
  { column: 'count', label: '回数', title: '実行した回数' },
];

const values: Record<Column, (seed: TreeSeedStats) => number> = {
  seed: (one) => one.seed,
  best: (one) => one.bestScore,
  average: (one) => one.averageScore,
  relative: (one) => one.averageRelativeScore,
  count: (one) => one.count,
};

export function SeedsView() {
  const { version, setView, fail } = useStore();
  const seeds = useLoaded<TreeSeedStats[]>('/api/seeds', version);
  const [sort, setSort] = useState<{ column: Column; descending: boolean }>({
    column: 'relative',
    descending: false,
  });
  const arranged = useMemo(() => {
    const sign = sort.descending ? -1 : 1;
    const value = values[sort.column];
    return [...(seeds.value ?? [])].sort((a, b) => sign * (value(a) - value(b)) || a.seed - b.seed);
  }, [seeds.value, sort]);

  if (seeds.state === 'waiting') {
    return <dh-wait label="seed を読み込み中…" />;
  }
  if (seeds.state === 'failed') {
    return (
      <dh-failure heading="seed を読めませんでした" message={seeds.error}>
        <div className="dh-empty-actions dh-answers">
          <Button onClick={seeds.retry}>再試行</Button>
        </div>
      </dh-failure>
    );
  }
  if (arranged.length === 0) {
    return (
      <dh-empty
        heading="まだ実行していません"
        message="実行すると、seed ごとの成績がここに並びます。"
      />
    );
  }
  // 最も新しい実行の結果から見せる。
  const open = (seed: number) =>
    request<TreeSeedExecution[]>('GET', `/api/seeds/${seed}/executions?sort=executionDesc`).then(
      (runs) => {
        const latest = runs[0];
        if (latest !== undefined) {
          setView({ openCase: { seed, executionId: latest.execution.id } });
        }
      },
      fail,
    );
  return (
    <section className="seeds all-seeds" aria-label="seed ごとの成績">
      <div className="seed-row seed-head">
        {COLUMNS.map(({ column, label, title }) => (
          <button
            key={column}
            type="button"
            className="dh-hit"
            title={title}
            onClick={() =>
              setSort({ column, descending: sort.column === column && !sort.descending })
            }
          >
            {label}
            {sort.column === column ? (
              <Icon name={sort.descending ? 'arrow-down' : 'arrow-up'} />
            ) : null}
          </button>
        ))}
      </div>
      <Rows
        items={arranged}
        keyOf={(one) => String(one.seed)}
        size="row"
        label="seed ごとの成績"
        onOpen={(one) => open(one.seed)}
        render={(one) => (
          <span className="seed-row">
            <span>{seedLabel(one.seed)}</span>
            <span>{score(one.bestScore)}</span>
            <span>{score(one.averageScore)}</span>
            <span>{relative(one.averageRelativeScore)}</span>
            <span>{one.count}</span>
          </span>
        )}
      />
    </section>
  );
}
