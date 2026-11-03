import type {
  PahcerTreeData,
  TreeExecutionCases,
  TreeSeedExecution,
  TreeSeedStats,
} from '@pahcer/protocol/pahcerTreeData';
import { useCallback, useEffect, useRef, useState } from 'react';

import { fetchJson } from './api';
import { ContextMenu, type MenuRequest } from './components/common/ContextMenu';
import {
  ToastContainer,
  type ToastItem,
  type ToastVariant,
} from './components/common/ToastContainer';
import { SideBar } from './components/Layout/SideBar';
import { TitleBar, ToolbarActions } from './components/Layout/TopBar';
import { Navigator } from './components/Navigator';
import { InitializationPanel } from './components/Panels/InitializationPanel';
import { NotInitializedWelcome } from './components/Welcome/NotInitializedWelcome';
import { NotInstalledWelcome } from './components/Welcome/NotInstalledWelcome';
import type { Focus } from './focus';
import { globalStyles } from './styles/global';
import type { InitializeRequest, RunOptions, StatusResponse, WebPreferences } from './types';
import { useExpandedChildren } from './useExpandedChildren';
import { toErrorMessage } from './utils/format';
import { type CaseTab, CaseView } from './views/CaseView';
import { type ComparisonTab, ComparisonView } from './views/ComparisonView';
import { ToolbarContext, ViewFrame, ViewMessage } from './views/ViewFrame';

const POLL_INTERVAL_MS = 3000;

export function App() {
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [tree, setTree] = useState<PahcerTreeData | null>(null);
  const [seeds, setSeeds] = useState<TreeSeedStats[]>([]);
  const [focus, setFocus] = useState<Focus | null>(null);
  const [compared, setCompared] = useState<string[]>([]);
  // Tabs are remembered per kind of view: moving between cases keeps "入力" open.
  const [caseTab, setCaseTab] = useState<CaseTab>('visualizer');
  const [comparisonTab, setComparisonTab] = useState<ComparisonTab>('chart');
  const [running, setRunning] = useState(false);
  const [initializing, setInitializing] = useState(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const [menu, setMenu] = useState<MenuRequest | null>(null);
  const closeMenu = useCallback(() => setMenu(null), []);
  const toastId = useRef(0);

  const preferences = status?.preferences;
  const mode = preferences?.groupingMode ?? 'byExecution';

  const dismissToast = useCallback((id: number) => {
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  // One rule for every message: information fades, errors stay until closed.
  const showToast = useCallback(
    (variant: ToastVariant, message: string) => {
      const id = ++toastId.current;
      setToasts((current) =>
        variant === 'error' && current.some((t) => t.variant === 'error' && t.message === message)
          ? current
          : [...current, { id, variant, message, closing: false }],
      );
      if (variant !== 'error') {
        window.setTimeout(() => dismissToast(id), 5000);
      }
    },
    [dismissToast],
  );

  const reportError = useCallback(
    (error: unknown) => showToast('error', toErrorMessage(error)),
    [showToast],
  );

  // Polled data replaces state only when it changed, so nothing re-renders idly.
  const last = useRef(new Map<string, string>());
  const changed = useCallback((key: string, value: unknown) => {
    const serialized = JSON.stringify(value);
    if (last.current.get(key) === serialized) {
      return false;
    }
    last.current.set(key, serialized);
    return true;
  }, []);

  const reload = useCallback(async () => {
    try {
      const nextStatus = await fetchJson<StatusResponse>('/api/status');
      if (changed('status', nextStatus)) {
        setStatus(nextStatus);
      }
      if (nextStatus.status !== 'ready') {
        return;
      }
      const nextTree = await fetchJson<PahcerTreeData>('/api/tree');
      if (changed('tree', nextTree)) {
        setTree(nextTree);
      }
      if (nextStatus.preferences.groupingMode === 'bySeed') {
        const nextSeeds = await fetchJson<TreeSeedStats[]>('/api/seeds');
        if (changed('seeds', nextSeeds)) {
          setSeeds(nextSeeds);
        }
      }
    } catch (error) {
      reportError(error);
    }
  }, [changed, reportError]);

  useEffect(() => {
    void reload();
    const interval = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        void reload();
      }
    }, POLL_INTERVAL_MS);
    return () => window.clearInterval(interval);
  }, [reload]);

  // Views reload what they show whenever the results change.
  const revision = tree ? JSON.stringify(tree.executionStatsList) : '';

  const openExecutions = useExpandedChildren<string, TreeExecutionCases>(
    (id, signal) =>
      fetchJson(
        `/api/executions/${encodeURIComponent(id)}/cases?sort=${preferences?.executionSortOrder ?? 'seedAsc'}`,
        { signal },
      ),
    reportError,
    `${revision}:${preferences?.executionSortOrder}`,
  );
  const openSeeds = useExpandedChildren<number, TreeSeedExecution[]>(
    (seed, signal) =>
      fetchJson(
        `/api/seeds/${seed}/executions?sort=${preferences?.seedSortOrder ?? 'executionAsc'}`,
        {
          signal,
        },
      ),
    reportError,
    `${revision}:${preferences?.seedSortOrder}`,
  );

  // Runs whose results were deleted are no longer shown or compared.
  const executionIds = tree?.executions.map((e) => e.id) ?? [];
  const visibleFocus =
    focus &&
    tree &&
    !executionIds.includes(focus.kind === 'case' ? focus.executionId : focus.anchor)
      ? null
      : focus;
  const comparedStats = (tree?.executionStatsList ?? []).filter((s) =>
    compared.includes(s.execution.id),
  );

  async function updatePreferences(next: Partial<WebPreferences>) {
    try {
      await fetchJson('/api/preferences', { method: 'PATCH', body: JSON.stringify(next) });
      await reload();
    } catch (error) {
      reportError(error);
    }
  }

  /** Selecting a run is checking it alone. */
  function focusRow(next: Focus) {
    if (next.kind === 'runs') {
      setCompared([next.anchor]);
    }
    setFocus(next);
  }

  function toggleCompared(id: string) {
    setCompared((current) =>
      current.includes(id) ? current.filter((c) => c !== id) : [...current, id],
    );
    setFocus({ kind: 'runs', anchor: id });
  }

  async function editComment(executionId: string) {
    const stats = tree?.executionStatsList.find((s) => s.execution.id === executionId);
    const comment = window.prompt(
      `${stats?.execution.longTitle ?? ''} のコメント`,
      stats?.execution.comment ?? '',
    );
    if (comment !== null && comment !== stats?.execution.comment) {
      await saveComment(executionId, comment);
    }
  }

  function copy(text: string) {
    navigator.clipboard
      .writeText(text)
      .then(() => showToast('info', `コピーしました: ${text}`), reportError);
  }

  function openCase(executionId: string, seed: number) {
    setFocus({ kind: 'case', executionId, seed });
    setCaseTab('visualizer');
  }

  async function run(options: RunOptions) {
    if (running || !status) {
      return;
    }
    try {
      if (status.gitIntegrationUndecided) {
        const enabled = window.confirm(
          'Git 連携を有効にしますか？\n\n有効にすると、実行の前後にワークスペースの変更を自動でコミットし、実行ごとのソースと差分を見られるようになります。あとから実行オプションで変更できます。',
        );
        await fetchJson('/api/preferences', {
          method: 'PATCH',
          body: JSON.stringify({ gitIntegration: enabled }),
        });
      }
      setRunning(true);
      const result = await fetchJson<{ messages: string[] }>('/api/run', {
        method: 'POST',
        body: JSON.stringify(options),
      });
      for (const message of result.messages) {
        showToast('info', message);
      }
    } catch (error) {
      reportError(error);
    } finally {
      setRunning(false);
      await reload();
    }
  }

  async function initialize(request: InitializeRequest) {
    try {
      await fetchJson('/api/initialize', { method: 'POST', body: JSON.stringify(request) });
      setInitializing(false);
      await reload();
    } catch (error) {
      reportError(error);
    }
  }

  async function saveComment(executionId: string, comment: string) {
    try {
      await fetchJson(`/api/executions/${encodeURIComponent(executionId)}/comment`, {
        method: 'POST',
        body: JSON.stringify({ comment }),
      });
      await reload();
    } catch (error) {
      reportError(error);
    }
  }

  const runRef = useRef(run);
  runRef.current = run;
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.metaKey && event.key.toLowerCase() === 'r') {
        event.preventDefault();
        void runRef.current({ freezeBestScores: false });
      }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    // The WKWebView lies under the title bar, so moving the window is requested from here.
    function onMouseDown(event: MouseEvent) {
      const target = event.target;
      if (
        event.button === 0 &&
        target instanceof Element &&
        target.closest('.titleBar, .panelTabs, .titleDrag') &&
        !target.closest('button, input, select, a, .popover, .chip')
      ) {
        postWindowMessage(event.detail === 2 ? 'zoom' : 'drag');
      }
    }
    window.addEventListener('mousedown', onMouseDown);
    return () => window.removeEventListener('mousedown', onMouseDown);
  }, []);

  const toolbar = status?.status === 'ready' && preferences && (
    <ToolbarActions
      running={running}
      gitIntegration={preferences.gitIntegration}
      onRun={(options) => void run(options)}
      onGitIntegration={(gitIntegration) => void updatePreferences({ gitIntegration })}
    />
  );

  return (
    <main>
      <style>{globalStyles}</style>
      <ToastContainer toasts={toasts} onClose={dismissToast} />
      <ContextMenu request={menu} onClose={closeMenu} />
      {status?.status !== 'ready' && <div className="titleDrag" aria-hidden="true" />}

      {status?.status === 'notInstalled' && (
        <NotInstalledWelcome workspaceRoot={status.workspaceRoot} />
      )}
      {status?.status === 'notInitialized' && !initializing && (
        <NotInitializedWelcome
          workspaceRoot={status.workspaceRoot}
          onStartInitialization={() => setInitializing(true)}
        />
      )}
      {status?.status === 'notInitialized' && initializing && (
        <section className="initializationShell">
          <InitializationPanel
            defaultProjectName={status.defaultProjectName}
            onInitialize={(request) => void initialize(request)}
          />
        </section>
      )}

      {status?.status === 'ready' && preferences && tree && (
        <ToolbarContext.Provider value={toolbar}>
          <section className="workbench">
            <SideBar
              header={<TitleBar workspaceRoot={status.workspaceRoot} />}
              mode={mode}
              preferences={preferences}
              onUpdatePreferences={(next) => void updatePreferences(next)}
              toolbarEnd={
                <button
                  type="button"
                  className={
                    visibleFocus?.kind === 'runs' ? 'comparisonEntry selected' : 'comparisonEntry'
                  }
                  disabled={compared.length === 0}
                  title="チェックした実行の比較"
                  onClick={() => compared[0] && setFocus({ kind: 'runs', anchor: compared[0] })}
                >
                  比較 {compared.length}
                </button>
              }
            >
              <Navigator
                mode={mode}
                tree={tree}
                seeds={seeds}
                openExecutions={openExecutions.expanded}
                openSeeds={openSeeds.expanded}
                onToggleExecution={openExecutions.toggle}
                onToggleSeed={openSeeds.toggle}
                focus={visibleFocus}
                onFocus={focusRow}
                onContextMenu={setMenu}
                onEditComment={(id) => void editComment(id)}
                onCopy={copy}
                onOpenCase={(executionId, seed, tab) => {
                  setFocus({ kind: 'case', executionId, seed });
                  setCaseTab(tab);
                }}
                compared={compared}
                onToggleCompared={toggleCompared}
              />
            </SideBar>
            {renderMain()}
          </section>
        </ToolbarContext.Provider>
      )}
    </main>
  );

  function renderMain() {
    if (!visibleFocus) {
      return (
        <ViewFrame title="">
          <ViewMessage
            text="左の一覧から実行かケースを選んでください"
            detail="↑↓ で移動、Space で比較に追加、右クリックでメニューを開きます。"
          />
        </ViewFrame>
      );
    }
    if (visibleFocus.kind === 'case') {
      return (
        <CaseView
          executionId={visibleFocus.executionId}
          seed={visibleFocus.seed}
          tab={caseTab}
          onTab={setCaseTab}
          revision={revision}
          authToken={status?.authToken ?? ''}
          onError={reportError}
        />
      );
    }
    return (
      <ComparisonView
        compared={comparedStats}
        tab={comparisonTab}
        onTab={setComparisonTab}
        onRemove={toggleCompared}
        onOpenCase={openCase}
        onError={reportError}
        revision={revision}
      />
    );
  }
}

type NativeWindow = {
  webkit?: { messageHandlers?: { pahcerWindow?: { postMessage(body: string): void } } };
};

/** Absent in a plain browser (--no-window), where the browser owns its window. */
function postWindowMessage(body: 'drag' | 'zoom') {
  (window as unknown as NativeWindow).webkit?.messageHandlers?.pahcerWindow?.postMessage(body);
}
