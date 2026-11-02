import type { ComparisonConfig } from '@pahcer/protocol/comparisonConfig';
import type {
  ComparisonViewOptions,
  ComparisonViewReadModel,
} from '@pahcer/protocol/comparisonData';
import type {
  PahcerTreeData,
  TreeExecutionCases,
  TreeSeedExecution,
  TreeSeedStats,
} from '@pahcer/protocol/pahcerTreeData';
import type {
  CaseFileKind,
  ExecutionSortOrder,
  PahcerStatusView,
  SeedSortOrder,
} from '@pahcer/protocol/pahcerUIState';
import { type CoreCall, type CoreHost, createCoreCall } from './loadCore';

export type SourcePreparation =
  | { status: 'notFound' | 'missingCommitHash' | 'noFiles' }
  | { status: 'ready'; files: string[] };

export type ResolvedDiff =
  | { status: 'invalidSelection' | 'missingCommitHash' }
  | {
      status: 'shown';
      older: { commitHash: string; title: string };
      newer: { commitHash: string; title: string };
    };

export interface VisualizerCase {
  input: string;
  output: string;
  executionTitle: string;
}

export interface InitializeOptions {
  problemName: string;
  objective: 'max' | 'min';
  language: 'rust' | 'cpp' | 'python' | 'go';
  isInteractive: boolean;
  testerUrl: string;
}

/** The Go core's use cases for one workspace. Failures reject with their message. */
export class PahcerCore {
  private readonly coreCall: CoreCall;

  constructor(root: string, workspaceName: string, host: CoreHost) {
    this.coreCall = createCoreCall(root, workspaceName, host);
  }

  private async call<T>(method: string, argument: unknown = null): Promise<T> {
    return JSON.parse(await this.coreCall(method, JSON.stringify(argument)));
  }

  status = () => this.call<PahcerStatusView>('status');
  defaultProjectName = () => this.call<string>('defaultProjectName');
  tree = () => this.call<PahcerTreeData>('tree');
  treeCases = (executionId: string, order: ExecutionSortOrder) =>
    this.call<TreeExecutionCases | null>('treeCases', { executionId, order });
  treeSeeds = () => this.call<TreeSeedStats[]>('treeSeeds');
  treeSeedExecutions = (seed: number, order: SeedSortOrder) =>
    this.call<TreeSeedExecution[]>('treeSeedExecutions', { seed, order });
  comparisonConfig = () => this.call<ComparisonConfig>('comparisonConfig');
  comparisonSaveConfig = (config: ComparisonConfig) =>
    this.call<null>('comparisonSaveConfig', config);
  comparisonView = (executionIds: string[], options: ComparisonViewOptions) =>
    this.call<ComparisonViewReadModel | null>('comparisonView', { executionIds, options });
  updateComment = (executionId: string, comment: string) =>
    this.call<boolean>('updateComment', { executionId, comment });
  caseFilePath = (kind: CaseFileKind, seed: number, executionId = '') =>
    this.call<string>('caseFilePath', { kind, seed, executionId });
  sourcePrepare = (executionId: string) =>
    this.call<SourcePreparation>('sourcePrepare', { executionId });
  sourceContent = (executionId: string, file: string) =>
    this.call<string | null>('sourceContent', { executionId, file });
  diffResolve = (executionIds: string[]) => this.call<ResolvedDiff>('diffResolve', executionIds);
  diffChangedFiles = (resolved: ResolvedDiff) => this.call<string[]>('diffChangedFiles', resolved);
  run = (options: { startSeed?: number; endSeed?: number; freezeBestScores: boolean }) =>
    this.call<{ messages: string[] }>('run', options);
  initialize = (options: InitializeOptions) => this.call<null>('initialize', options);
  visualizerCached = () => this.call<string>('visualizerCached');
  visualizerDownload = (url: string) => this.call<string>('visualizerDownload', url);
  visualizerDir = () => this.call<string>('visualizerDir');
  visualizerHtml = (name: string) => this.call<string>('visualizerHtml', name);
  visualizerCase = (seed: number, executionId: string) =>
    this.call<VisualizerCase>('visualizerCase', { seed, executionId });
}
