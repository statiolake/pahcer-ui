import type { TreeTestCase } from '@pahcer/core/application/dtos/pahcerTreeData';

import { formatExecutionTime, formatNumber, formatSeed } from '../../utils/format';
import { IconCheck, IconCross, IconQuestion } from './icons';

type CaseRowProps = {
  testCase: TreeTestCase;
  relativeScore: number;
  selected: boolean;
  onSelect: () => void;
  onMissingOutput: () => void;
};

export function CaseRow(props: CaseRowProps) {
  const failed =
    props.testCase.foundOutput &&
    (props.testCase.score === 0 || Boolean(props.testCase.errorMessage));
  const rowLabel = `${formatSeed(props.testCase.seed)}: ${formatNumber(props.testCase.score)} (${props.relativeScore.toFixed(3)}%)`;
  const executionTime = formatExecutionTime(props.testCase.executionTime);

  return (
    <li aria-label={`${rowLabel} - ${executionTime}`}>
      <button
        type="button"
        className={rowClassName(failed, props.selected)}
        aria-current={props.selected ? 'true' : undefined}
        onClick={props.testCase.foundOutput ? props.onSelect : props.onMissingOutput}
        title={props.testCase.errorMessage || undefined}
        aria-label={`${rowLabel} - ${executionTime}`}
      >
        {caseIcon(props.testCase)}
        <span className="treeLabel">{rowLabel}</span>
        <span className="description">{executionTime}</span>
      </button>
    </li>
  );
}

function rowClassName(failed: boolean, selected: boolean): string {
  return ['treeRow', 'caseRow', failed ? 'failed' : '', selected ? 'selected' : '']
    .filter(Boolean)
    .join(' ');
}

function caseIcon(testCase: TreeTestCase) {
  if (!testCase.foundOutput) {
    return <IconQuestion color="muted" />;
  }

  if (testCase.score === 0 || testCase.errorMessage) {
    return <IconCross color="danger" />;
  }

  return <IconCheck color="success" />;
}
