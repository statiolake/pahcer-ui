import { useState } from 'react';

import { CodeBlock } from '../components/common/CodeBlock';
import { useResource } from '../useResource';
import { ViewMessage } from './ViewFrame';

type SourcePreparation = { status: 'ready'; files: string[] } | { status: string };

/** The source files of a run, as recorded in its commit. */
export function SourceView(props: { executionId: string; revision: string }) {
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
