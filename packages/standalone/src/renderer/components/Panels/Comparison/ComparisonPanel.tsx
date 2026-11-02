import { useEffect, useRef, useState } from 'react';

import { fetchJson } from '../../../api';
import { EmptyState } from '../../common/EmptyState';
import { ComparisonChart } from './ComparisonChart';
import { ControlPanel } from './ControlPanel';
import { StatsTable } from './StatsTable';
import type {
  ComparisonData,
  ComparisonExpressionValidation,
  ComparisonViewOptions,
  ComparisonViewReadModel,
} from './types';

type ComparisonPanelProps = {
  data: ComparisonData | null;
  selectedCount: number;
  onShowVisualizer: (resultId: string, seed: number) => void;
  onError: (error: unknown) => void;
};

/** The view as derived by the core; it reports why points could not be evaluated. */
type ComparisonView = ComparisonViewReadModel & { evaluationErrors: string[] | null };

const ALL_VALID: ComparisonExpressionValidation = { xAxis: true, yAxis: true, filter: true };

export function ComparisonPanel(props: ComparisonPanelProps) {
  const { data, onError } = props;
  const [draftConfig, setDraftConfig] = useState<ComparisonViewOptions>(() =>
    data ? toComparisonViewOptions(data.config) : DEFAULT_COMPARISON_CONFIG,
  );
  const [validation, setValidation] = useState(ALL_VALID);
  // While an expression is being typed and does not parse, the last good view stays.
  const [view, setView] = useState<ComparisonView | null>(null);
  const [viewFilter, setViewFilter] = useState('');
  const requestIdRef = useRef(0);

  // A new selection starts from its saved settings. The config is part of the
  // data, so comparing its content keeps the user's edits across refreshes.
  const configKey = data ? JSON.stringify(data.config) : null;
  // biome-ignore lint/correctness/useExhaustiveDependencies: data.config is what configKey encodes
  useEffect(() => {
    if (data) {
      setDraftConfig(toComparisonViewOptions(data.config));
    }
  }, [configKey]);

  const executionIdsKey = data ? data.results.map((result) => result.id).join(',') : '';
  useEffect(() => {
    if (!executionIdsKey) {
      requestIdRef.current++;
      setView(null);
      return undefined;
    }
    const requestId = ++requestIdRef.current;
    const timeout = window.setTimeout(() => {
      void fetchJson<ComparisonView>('/api/comparison/view', {
        method: 'POST',
        body: JSON.stringify({ executionIds: executionIdsKey.split(','), options: draftConfig }),
      })
        .then(async (next) => {
          if (requestIdRef.current !== requestId) {
            return;
          }
          setValidation(next.validation);
          if (isComparisonConfigValid(next.validation)) {
            setView(next);
            setViewFilter(draftConfig.filter);
            await fetchJson('/api/comparison/config', {
              method: 'POST',
              body: JSON.stringify(draftConfig),
            });
          }
        })
        .catch(onError);
    }, VIEW_UPDATE_DELAY_MS);
    return () => window.clearTimeout(timeout);
  }, [draftConfig, executionIdsKey, onError]);

  function updateDraftConfig(patch: Partial<ComparisonViewOptions>) {
    setDraftConfig((current) => ({ ...current, ...patch }));
  }

  return (
    <div className="panelContent">
      {!data && props.selectedCount === 0 && (
        <EmptyState
          text="グラフを表示する実行を選択してください"
          hint="左の一覧から実行を選んでください。"
        />
      )}
      {data && view && (
        <>
          <ControlPanel
            featureString={draftConfig.featureString}
            xAxis={draftConfig.xAxis}
            yAxis={draftConfig.yAxis}
            chartType={draftConfig.chartType}
            skipFailed={draftConfig.skipFailed}
            filter={draftConfig.filter}
            validation={validation}
            onFeatureStringChange={(featureString) => updateDraftConfig({ featureString })}
            onXAxisChange={(xAxis) => updateDraftConfig({ xAxis })}
            onYAxisChange={(yAxis) => updateDraftConfig({ yAxis })}
            onChartTypeChange={(chartType) => updateDraftConfig({ chartType })}
            onSkipFailedChange={(skipFailed) => updateDraftConfig({ skipFailed })}
            onFilterChange={(filter) => updateDraftConfig({ filter })}
          />

          {view.evaluationErrors && view.evaluationErrors.length > 0 && (
            <div className="notice error" role="alert">
              評価できなかった点があります: {view.evaluationErrors.join(' / ')}
            </div>
          )}

          <ComparisonChart
            chart={view.chart}
            chartType={draftConfig.chartType}
            onShowVisualizer={props.onShowVisualizer}
          />

          <StatsTable
            stats={view.stats}
            showsFilteredCount={viewFilter.trim() !== ''}
            bestRankingInclude={draftConfig.bestRankingInclude}
            bestRankingExclude={draftConfig.bestRankingExclude}
            onBestRankingIncludeChange={(bestRankingInclude) =>
              updateDraftConfig({ bestRankingInclude })
            }
            onBestRankingExcludeChange={(bestRankingExclude) =>
              updateDraftConfig({ bestRankingExclude })
            }
          />
        </>
      )}
    </div>
  );
}

const DEFAULT_COMPARISON_CONFIG: ComparisonViewOptions = {
  featureString: 'N M K',
  xAxis: 'seed',
  yAxis: 'avg(absScore)',
  chartType: 'line',
  skipFailed: true,
  filter: '',
  bestRankingInclude: '',
  bestRankingExclude: '',
};

const VIEW_UPDATE_DELAY_MS = 120;

function toComparisonViewOptions(config: ComparisonData['config']): ComparisonViewOptions {
  return {
    featureString: config.featureString,
    xAxis: config.xAxis,
    yAxis: config.yAxis,
    chartType: config.chartType,
    skipFailed: config.skipFailed ?? true,
    filter: config.filter,
    bestRankingInclude: config.bestRankingInclude ?? '',
    bestRankingExclude: config.bestRankingExclude ?? '',
  };
}

function isComparisonConfigValid(validation: ComparisonExpressionValidation): boolean {
  return validation.xAxis && validation.yAxis && validation.filter;
}
