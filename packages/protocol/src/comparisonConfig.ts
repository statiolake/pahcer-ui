/** The comparison view's saved settings. */
export interface ComparisonConfig {
  featureString: string;
  xAxis: string;
  yAxis: string;
  chartType: 'line' | 'scatter';
  skipFailed: boolean;
  filter: string;
  bestRankingInclude: string;
  bestRankingExclude: string;
}
