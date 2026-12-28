import type { LiveState } from '@pahcer/protocol/live';
import type { OverviewData } from '@pahcer/protocol/overview';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { PageStart, ViewState } from '../shared/messages';
import { CaseView } from './CaseView';
import { CompareView } from './CompareView';
import { listen, request, tell } from './link';
import { MenuHost } from './menu';
import { Button, IconButton } from './parts';
import { RunsView } from './RunsView';
import { SeedsView } from './SeedsView';
import { type Store, StoreContext, useWidth } from './store';
import { TopBar } from './TopBar';

export function App() {
  const [start, setStart] = useState<PageStart | null>(null);
  const [live, setLive] = useState<LiveState | null>(null);
  const [version, setVersion] = useState(0);
  const width = useWidth();

  useEffect(() => {
    const stop = listen((message) => {
      switch (message.type) {
        case 'start':
          setStart(message.start);
          setLive(message.start.live);
          return;
        case 'live':
          setLive(message.live);
          return;
        case 'changed':
          setVersion((count) => count + 1);
      }
    });
    tell({ type: 'ready' });
    return stop;
  }, []);
  useEffect(() => tell({ type: 'width', width }), [width]);

  if (start === null || live === null) {
    return <dh-wait label="実行結果を読み込み中…" />;
  }
  return (
    <Contest
      key={start.root}
      start={start}
      live={live}
      version={version}
      reload={() => setVersion((count) => count + 1)}
    />
  );
}

function Contest(props: {
  start: PageStart;
  live: LiveState;
  version: number;
  reload: () => void;
}) {
  const { start, live, version, reload } = props;
  const [view, changeView] = useState<ViewState>(start.view);
  const [overview, setOverview] = useState<OverviewData | null>(null);
  const [broken, setBroken] = useState<string | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [zoom, setZoom] = useState(start.zoom);
  const [hasVisualizer, setHasVisualizer] = useState(start.hasVisualizer);
  const [gitIntegration, setGit] = useState(start.gitIntegration);

  const setView = useCallback((patch: Partial<ViewState>) => {
    changeView((before) => ({ ...before, ...patch }));
  }, []);
  useEffect(() => tell({ type: 'view', view }), [view]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: version が変わったら読み直す
  useEffect(() => {
    let current = true;
    request<OverviewData>('GET', '/api/overview').then(
      (data) => {
        if (current) {
          setOverview(data);
          setBroken(null);
        }
      },
      (error: Error) => {
        if (current) {
          setBroken(error.message);
        }
      },
    );
    return () => {
      current = false;
    };
  }, [version]);

  // 走っていた実行が終わったら読み直し、その実行を見せる。
  const wasRunning = useRef(live.running);
  useEffect(() => {
    if (wasRunning.current && !live.running) {
      reload();
      if (live.executionId !== '') {
        setView({ runId: '' });
      }
    }
    if (!wasRunning.current && live.running) {
      setFailure(null);
    }
    wasRunning.current = live.running;
  }, [live, reload, setView]);

  const fail = useCallback(
    (error: unknown) => setFailure(error instanceof Error ? error.message : String(error)),
    [],
  );
  const store = useMemo<Store | null>(
    () =>
      overview === null
        ? null
        : {
            start,
            overview,
            live,
            view,
            setView,
            version,
            reload,
            fail,
            zoom,
            setZoom,
            hasVisualizer,
            setHasVisualizer,
            gitIntegration,
            setGitIntegration: (enabled) => {
              setGit(enabled);
              request('PATCH', '/api/preferences', { gitIntegration: enabled }).catch(fail);
            },
          },
    [
      start,
      overview,
      live,
      view,
      setView,
      version,
      reload,
      fail,
      zoom,
      hasVisualizer,
      gitIntegration,
    ],
  );

  if (broken !== null) {
    return (
      <dh-failure heading="実行結果を読めませんでした" message={broken}>
        <div className="dh-empty-actions dh-answers">
          <Button onClick={reload}>再試行</Button>
        </div>
      </dh-failure>
    );
  }
  if (store === null) {
    return <dh-wait label="実行結果を読み込み中…" />;
  }
  return (
    <StoreContext value={store}>
      <div className="page">
        {view.openCase === null ? <TopBar /> : null}
        {failure === null ? null : (
          <div className="failure-line" role="alert">
            <span className="dh-severity dh-severity-error" />
            <span className="dh-selectable">{failure}</span>
            <IconButton icon="close" label="閉じる" small onClick={() => setFailure(null)} />
          </div>
        )}
        <Body store={store} />
      </div>
      <MenuHost />
    </StoreContext>
  );
}

function Body({ store }: { store: Store }) {
  const { tab, openCase } = store.view;
  if (openCase !== null) {
    return <CaseView place={openCase} />;
  }
  switch (tab) {
    case 'runs':
      return <RunsView />;
    case 'compare':
      return <CompareView />;
    case 'seeds':
      return <SeedsView />;
  }
}
