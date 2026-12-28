import type { ComparisonConfig } from '@pahcer/protocol/comparisonConfig';
import { useEffect, useRef, useState } from 'react';
import { postMessage } from '../shared/utils/vscode';
import { ComparisonChart } from './components/ComparisonChart';
import { ControlPanel } from './components/ControlPanel';
import { StatsTable } from './components/StatsTable';
import type { ComparisonViewReadModel } from './types';

export interface ComparisonInput {
  executionIds: string[];
  config: ComparisonConfig;
}

interface Props {
  initial: ComparisonInput;
}

const VIEW_UPDATE_DELAY_MS = 120;
const ALL_VALID = { xAxis: true, yAxis: true, filter: true };

/** The core derives everything; this view shows its answers and asks again on edits. */
export function ComparisonView({ initial }: Props) {
  const [executionIds, setExecutionIds] = useState(initial.executionIds);
  const [config, setConfig] = useState(initial.config);
  // While an expression does not parse, the last good view stays.
  const [view, setView] = useState<ComparisonViewReadModel | null>(null);
  const [validation, setValidation] = useState(ALL_VALID);
  // 選んだ実行がどれもスコアを持たないと、コアは比べるものを返さない。
  const [hasScores, setHasScores] = useState(true);
  const requestIdRef = useRef(0);

  useEffect(() => {
    const handleMessage = (event: MessageEvent) => {
      const message = event.data;
      if (message.command === 'updateData') {
        setExecutionIds(message.data.executionIds);
        setConfig(message.data.config);
      } else if (message.command === 'view' && message.requestId === requestIdRef.current) {
        setHasScores(message.view !== null);
        if (message.view) {
          setValidation(message.view.validation);
          const { xAxis, yAxis, filter } = message.view.validation;
          if (xAxis && yAxis && filter) {
            setView(message.view);
          }
        }
      }
    };
    window.addEventListener('message', handleMessage);
    return () => window.removeEventListener('message', handleMessage);
  }, []);

  useEffect(() => {
    const requestId = ++requestIdRef.current;
    const timeout = window.setTimeout(() => {
      postMessage({ command: 'requestView', requestId, executionIds, config });
    }, VIEW_UPDATE_DELAY_MS);
    return () => window.clearTimeout(timeout);
  }, [executionIds, config]);

  function update(patch: Partial<ComparisonConfig>) {
    setConfig((current) => ({ ...current, ...patch }));
  }

  return (
    <div style={{ padding: '20px' }}>
      <ControlPanel
        featureString={config.featureString}
        xAxis={config.xAxis}
        yAxis={config.yAxis}
        chartType={config.chartType}
        skipFailed={config.skipFailed}
        filter={config.filter}
        validation={validation}
        onFeatureStringChange={(featureString) => update({ featureString })}
        onXAxisChange={(xAxis) => update({ xAxis })}
        onYAxisChange={(yAxis) => update({ yAxis })}
        onChartTypeChange={(chartType) => update({ chartType })}
        onSkipFailedChange={(skipFailed) => update({ skipFailed })}
        onFilterChange={(filter) => update({ filter })}
      />

      {view?.evaluationErrors && view.evaluationErrors.length > 0 && (
        <div role="alert" style={{ color: 'var(--vscode-errorForeground)', margin: '8px 0' }}>
          評価できなかった点があります: {view.evaluationErrors.join(' / ')}
        </div>
      )}

      {!hasScores && <p>選んだ実行にはスコアがないため、比較できません。</p>}

      {hasScores && view && <ComparisonChart chart={view.chart} chartType={config.chartType} />}

      {hasScores && view && (
        <StatsTable
          stats={view.stats}
          showsFilteredCount={config.filter.trim() !== ''}
          bestRankingInclude={config.bestRankingInclude}
          bestRankingExclude={config.bestRankingExclude}
          onBestRankingIncludeChange={(bestRankingInclude) => update({ bestRankingInclude })}
          onBestRankingExcludeChange={(bestRankingExclude) => update({ bestRankingExclude })}
        />
      )}
    </div>
  );
}
