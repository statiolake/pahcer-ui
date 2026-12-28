import type {
  ActionItem,
  ExtensionContext,
  FrameSource,
  Json,
  Page,
  PageNode,
  WorkspaceInfo,
} from '@devhub/api';
import type { ContestList, LiveRunRequest, LiveState } from '@pahcer/protocol/live';
import type { DiffTexts } from '@pahcer/protocol/overview';
import {
  type Act,
  type CasePlace,
  type FromPage,
  initialView,
  type ToolchainEvent,
  type ToPage,
  type ViewState,
} from '../shared/messages';
import { CoreClient } from './core';
import { emptyInitForm, type InitForm, initRegions, initRequest, withField } from './initForm';
import { languageOf } from './languages';
import { liveFinishedText } from './liveText';

const MAIN = 'main';
const VISUALIZER = 'visualizer';
/** ページがこれより広ければ、ビジュアライザを横に並べる。 */
const SIDE_BY_SIDE = 760;
/** 横に並べたときの、結果の側の割合。 */
const RESULT_SHARE = 0.36;
/** 隠れている間も実行の終わりを知らせるため、様子を聞く間隔。 */
const HIDDEN_POLL_MS = 30_000;

interface Status {
  status: 'ready' | 'pahcerNotInstalled' | 'notInitialized' | string;
  gitIntegrationUndecided: boolean;
  preferences: { gitIntegration: boolean | null; visualizerZoomLevel: number };
}

interface SourceFile {
  title: string;
  executionId: string;
  files: string[];
  file: string;
  content: string;
}

/** ページがいま描いているもの。 */
type Screen =
  | { kind: 'waiting' }
  | { kind: 'failure'; message: string }
  | { kind: 'notInstalled' }
  | { kind: 'init'; form: InitForm; busy: boolean; cancellable: boolean }
  | { kind: 'main' }
  | { kind: 'diff'; ids: [string, string]; texts: DiffTexts }
  | { kind: 'source'; source: SourceFile };

const messageOf = (error: unknown): string =>
  error instanceof Error ? error.message : String(error);

/** 1 つのワークスペースで開いているページ。 */
export class PageSession {
  readonly #ctx: ExtensionContext;
  readonly #page: Page;
  readonly #core: CoreClient;
  readonly workspace: string;

  #screen: Screen = { kind: 'waiting' };
  #list: ContestList | undefined;
  #root = '';
  #views = new Map<string, ViewState>();
  #status: Status | undefined;
  #live: LiveState | undefined;
  #visualizer: FrameSource | null = null;
  /** ビジュアライザに出しているケース。 */
  #visualized: CasePlace | null = null;
  #width = SIDE_BY_SIDE;
  #isShown = true;
  #poll: ReturnType<typeof setInterval> | undefined;

  constructor(ctx: ExtensionContext, page: Page, workspace: WorkspaceInfo) {
    this.#ctx = ctx;
    this.#page = page;
    this.workspace = workspace.id;
    this.#core = new CoreClient(ctx, workspace.id);
    page.onAction((name, item) => {
      this.#action(name, item).catch((error) => this.#report(error));
    });
    page.frame(MAIN).onMessage((message) => this.#fromPage(message as unknown as FromPage));
  }

  start(): void {
    this.#show({ kind: 'waiting' });
    this.#load().catch((error) => this.#show({ kind: 'failure', message: messageOf(error) }));
  }

  /** 画面に出た。信頼されて動けるようになったときも呼ばれるので、出せていなければ開き直す。 */
  shown(): void {
    this.#isShown = true;
    clearInterval(this.#poll);
    if (this.#screen.kind === 'failure' || this.#screen.kind === 'notInstalled') {
      this.start();
    } else if (this.#screen.kind === 'main') {
      this.#post({ type: 'changed' });
    }
  }

  hidden(): void {
    this.#isShown = false;
    clearInterval(this.#poll);
    // 見ていないワークスペースの toolchain は、しばらくすると止められる。聞けばまた
    // 動き、走っている実行の続きがわかる。
    this.#poll = setInterval(() => {
      if (this.#live?.running) {
        const root = this.#root;
        this.#core
          .request<LiveState>(root, 'GET', '/api/live')
          .then((live) => this.#receiveLive(root, live))
          .catch((error) => this.#ctx.log.error(messageOf(error)));
      }
    }, HIDDEN_POLL_MS);
  }

  closed(): void {
    clearInterval(this.#poll);
  }

  receive(event: ToolchainEvent): void {
    if (event.name === 'live') {
      this.#receiveLive(event.root, event.data);
    } else if (event.root === this.#root) {
      this.#post({ type: 'changed' });
    }
  }

  async runFromCommand(): Promise<void> {
    this.#page.reveal();
    const { kind } = this.#screen;
    if (kind !== 'main' && kind !== 'diff' && kind !== 'source') {
      this.#ctx.ui.notify('info', 'まだ実行できません。Pahcer のページの案内に従ってください。');
      return;
    }
    try {
      if ((await this.#run({})) !== null) {
        this.#views.set(this.#root, { ...this.#view, tab: 'runs', runId: '', openCase: null });
        await this.#visualize(null);
        this.#backToMain();
        this.#sendStart();
      }
    } catch (error) {
      this.#report(error);
    }
  }

  async stopFromCommand(): Promise<void> {
    if (!this.#live?.running) {
      this.#ctx.ui.notify('info', 'Pahcer で実行しているテストはありません。');
      return;
    }
    try {
      await this.#core.request(this.#root, 'POST', '/api/live/stop');
    } catch (error) {
      this.#report(error);
    }
  }

  // ---- 開く ----

  async #load(): Promise<void> {
    this.#list = await this.#core.request<ContestList>('', 'GET', '/contests');
    const { installed, contests } = this.#list;
    if (!installed) {
      this.#show({ kind: 'notInstalled' });
      return;
    }
    const remembered = this.#root;
    const chosen =
      contests.find((one) => one.root === remembered) ??
      contests.find((one) => one.running) ??
      contests[0];
    if (chosen === undefined) {
      this.#show({ kind: 'init', form: emptyInitForm('.'), busy: false, cancellable: false });
      return;
    }
    await this.#open(chosen.root);
  }

  async #open(root: string): Promise<void> {
    const [status, live, visualizer] = await Promise.all([
      this.#core.request<Status>(root, 'GET', '/api/status'),
      this.#core.request<LiveState>(root, 'GET', '/api/live'),
      this.#core.visualizer(root),
    ]);
    this.#root = root;
    this.#status = status;
    this.#live = live;
    this.#visualizer = visualizer;
    this.#visualized = visualizer === null ? null : this.#view.openCase;
    this.#show({ kind: 'main' });
    this.#sendStart();
  }

  get #view(): ViewState {
    return this.#views.get(this.#root) ?? initialView;
  }

  // ---- 描く ----

  #show(screen: Screen): void {
    this.#screen = screen;
    this.#page.render(this.#regions());
  }

  #regions(): PageNode[] {
    const screen = this.#screen;
    switch (screen.kind) {
      case 'waiting':
        return [{ type: 'empty', state: 'waiting', message: '実行結果を読み込み中…' }];
      case 'failure':
        return [
          {
            type: 'empty',
            state: 'failure',
            title: 'Pahcer を開けませんでした',
            message: screen.message,
            buttons: [{ action: 'reload', label: '再試行' }],
          },
        ];
      case 'notInstalled':
        return [
          {
            type: 'empty',
            title: 'pahcer が見つかりません',
            message:
              'ターミナルで cargo install pahcer を実行してから、もう一度確認してください。コンテナのワークスペースでは、コンテナの中に入れます。',
            buttons: [
              { action: 'copyInstall', label: 'コマンドをコピー' },
              { action: 'reload', label: 'もう一度確認' },
            ],
          },
        ];
      case 'init':
        return screen.busy
          ? [{ type: 'empty', state: 'waiting', message: `${screen.form.folder} を初期化中…` }]
          : initRegions(screen.form, screen.cancellable);
      case 'main':
        return [this.#mainRegion()];
      case 'diff':
        return this.#diffRegions(screen.texts);
      case 'source':
        return this.#sourceRegions(screen.source);
    }
  }

  #mainRegion(): PageNode {
    const main: PageNode = { type: 'frame', id: MAIN, source: { page: 'index.html' } };
    if (this.#visualizer === null || this.#visualized === null) {
      return main;
    }
    const wide = this.#width >= SIDE_BY_SIDE;
    return {
      type: 'split',
      id: 'case',
      direction: wide ? 'horizontal' : 'vertical',
      size: wide ? RESULT_SHARE : 0.4,
      panes: [main, { type: 'frame', id: VISUALIZER, source: this.#visualizer }],
    };
  }

  #diffRegions(texts: DiffTexts): PageNode[] {
    const back = { kind: 'button', action: 'back', label: '戻る', icon: 'arrow-left', key: 'q' };
    if (texts.status !== 'shown' || texts.file === '') {
      const message =
        texts.status === 'missingCommitHash'
          ? 'ソースコードは、Git 連携をオンにして実行したときに記録されます。どちらかの実行に記録がありません。'
          : 'この 2 つの実行の間で、ソースコードは変わっていません。';
      return [
        {
          type: 'empty',
          title: '見せられる差分がありません',
          message,
          buttons: [{ action: 'back', label: '戻る', key: 'q' }],
        },
      ];
    }
    return [
      {
        type: 'toolbar',
        id: 'diffBar',
        items: [
          back as { kind: 'button'; action: string; label: string },
          ...fileChoice(texts.files, texts.file),
          { kind: 'text', text: `${texts.older?.title} → ${texts.newer?.title}` },
        ],
      },
      {
        type: 'diffView',
        id: 'diff',
        layout: 'inline',
        old: { text: texts.old },
        new: { text: texts.new },
        language: languageOf(texts.file),
      },
    ];
  }

  #sourceRegions(source: SourceFile): PageNode[] {
    return [
      {
        type: 'toolbar',
        id: 'sourceBar',
        items: [
          { kind: 'button', action: 'back', label: '戻る', icon: 'arrow-left', key: 'q' },
          ...fileChoice(source.files, source.file),
          { kind: 'text', text: `${source.title} のソースコード` },
        ],
      },
      {
        type: 'codeView',
        id: 'source',
        source: { text: source.content },
        language: languageOf(source.file),
      },
    ];
  }

  // ---- DevHub が描いたものの操作 ----

  async #action(name: string, item: ActionItem): Promise<void> {
    const screen = this.#screen;
    switch (name) {
      case 'reload':
        this.start();
        return;
      case 'copyInstall':
        await this.#ctx.clipboard.write('cargo install pahcer');
        this.#ctx.ui.notify('info', 'cargo install pahcer をコピーしました。');
        return;
      case 'back':
        this.#backToMain();
        return;
      case 'file': {
        const file = String(item.field?.value ?? '');
        if (screen.kind === 'diff') {
          await this.#showDiff(screen.ids, file);
        } else if (screen.kind === 'source') {
          await this.#showSource(screen.source.executionId, screen.source, file);
        }
        return;
      }
      case 'initField':
        if (screen.kind === 'init' && item.field !== undefined) {
          const form = withField(screen.form, item.field.id, item.field.value);
          this.#show({ ...screen, form });
        }
        return;
      case 'initCancel':
        this.#backToMain();
        return;
      case 'initSubmit':
        if (screen.kind === 'init') {
          await this.#initialize(screen);
        }
    }
  }

  #backToMain(): void {
    this.#show({ kind: 'main' });
  }

  async #initialize(screen: Extract<Screen, { kind: 'init' }>): Promise<void> {
    const { form } = screen;
    if (form.folder === '') {
      const error = 'コンテストのフォルダを入力してください。';
      this.#show({ ...screen, form: { ...form, error } });
      return;
    }
    this.#show({ ...screen, busy: true });
    try {
      await this.#core.request(form.folder, 'POST', '/contests');
      await this.#core.request(form.folder, 'POST', '/api/initialize', initRequest(form));
      this.#list = await this.#core.request<ContestList>('', 'GET', '/contests');
      await this.#open(this.#listed(form.folder));
    } catch (error) {
      this.#show({ ...screen, busy: false, form: { ...form, error: messageOf(error) } });
    }
  }

  /** 入力したフォルダを、一覧にある形 (./ahc001 なら ahc001) にそろえる。 */
  #listed(folder: string): string {
    const parts = folder.split('/').filter((part) => part !== '' && part !== '.');
    return parts.length === 0 ? '.' : parts.join('/');
  }

  // ---- 枠の中の画面 ----

  #post(message: ToPage): void {
    if (this.#screen.kind === 'main') {
      this.#page.frame(MAIN).post(message as unknown as Json);
    }
  }

  #sendStart(): void {
    if (this.#list === undefined || this.#live === undefined || this.#status === undefined) {
      return;
    }
    const { preferences } = this.#status;
    this.#post({
      type: 'start',
      start: {
        list: this.#list,
        root: this.#root,
        view: this.#view,
        hasVisualizer: this.#visualizer !== null,
        zoom: preferences.visualizerZoomLevel,
        gitIntegration: preferences.gitIntegration,
        live: this.#live,
      },
    });
  }

  #fromPage(message: FromPage): void {
    switch (message.type) {
      case 'ready':
        this.#sendStart();
        if (this.#visualized !== null) {
          this.#sendCase(this.#visualized).catch((error) => this.#report(error));
        }
        return;
      case 'view':
        this.#views.set(this.#root, message.view);
        this.#visualize(message.view.openCase).catch((error) => this.#report(error));
        return;
      case 'width':
        this.#resize(message.width);
        return;
      case 'request':
        this.#answer(
          message.id,
          this.#core.request(this.#root, message.method, message.path, message.body),
        );
        return;
      case 'act':
        this.#answer(message.id, this.#act(message.act));
    }
  }

  #answer(id: number, work: Promise<unknown>): void {
    work.then(
      (body) => this.#post({ type: 'answer', id, ok: true, body: body ?? null }),
      (error) => this.#post({ type: 'answer', id, ok: false, error: messageOf(error) }),
    );
  }

  /** 枠の幅からページの幅を求め、並べ方が変わるなら描き直す。 */
  #resize(width: number): void {
    const wasWide = this.#width >= SIDE_BY_SIDE;
    const splitWide = this.#visualized !== null && this.#visualizer !== null && wasWide;
    this.#width = splitWide ? width / RESULT_SHARE : width;
    if (this.#visualized !== null && this.#width >= SIDE_BY_SIDE !== wasWide) {
      this.#show(this.#screen);
    }
  }

  async #act(act: Act): Promise<unknown> {
    switch (act.name) {
      case 'contest':
        await this.#open(act.root);
        return null;
      case 'newContest':
        this.#show({
          kind: 'init',
          form: emptyInitForm(''),
          busy: false,
          cancellable: true,
        });
        return null;
      case 'run':
        return this.#run(act.request);
      case 'openCaseFile': {
        const query = new URLSearchParams({
          kind: act.kind,
          seed: String(act.seed),
          executionId: act.executionId,
        });
        const { path } = await this.#core.request<{ path: string }>(
          this.#root,
          'GET',
          `/api/case-file?${query}`,
        );
        await this.#core.openAbsolute(path);
        return null;
      }
      case 'openLog':
        await this.#core.open(`${this.#root}/.pahcer-ui/live/output.log`);
        return null;
      case 'diff':
        await this.#showDiff(act.executionIds, '');
        return null;
      case 'source':
        await this.#showSource(act.executionId, undefined, '');
        return null;
      case 'zoom':
        this.#page.frame(VISUALIZER).post({ type: 'zoom', zoom: act.level });
        this.#status = await this.#savePreferences({ visualizerZoomLevel: act.level });
        return null;
      case 'setUpVisualizer':
        await this.#core.request(this.#root, 'POST', '/api/visualizer/download', { url: act.url });
        this.#visualizer = await this.#core.visualizer(this.#root);
        await this.#visualize(this.#view.openCase);
        return this.#visualizer !== null;
      case 'copy':
        await this.#ctx.clipboard.write(act.text);
        this.#ctx.ui.notify('info', `${act.what}をコピーしました。`);
        return null;
      case 'reload':
        this.start();
        return null;
    }
  }

  async #savePreferences(patch: Partial<Status['preferences']>): Promise<Status> {
    await this.#core.request(this.#root, 'PATCH', '/api/preferences', patch);
    return this.#core.request<Status>(this.#root, 'GET', '/api/status');
  }

  // ---- 実行 ----

  async #run(request: LiveRunRequest): Promise<LiveState | null> {
    const status = await this.#core.request<Status>(this.#root, 'GET', '/api/status');
    if (status.gitIntegrationUndecided) {
      const answer = await this.#ctx.ui.ask(
        '実行するたびにソースコードを Git にコミットしますか？ あとから実行どうしの差分を見られるようになります。',
        [
          { id: 'yes', label: 'コミットする' },
          { id: 'no', label: 'コミットしない' },
        ],
      );
      if (answer === undefined) {
        return null;
      }
      await this.#savePreferences({ gitIntegration: answer === 'yes' });
    }
    this.#live = await this.#core.request<LiveState>(this.#root, 'POST', '/api/live', request);
    this.#post({ type: 'live', live: this.#live });
    return this.#live;
  }

  #receiveLive(root: string, live: LiveState): void {
    const contest = this.#list?.contests.find((one) => one.root === root);
    if (root === this.#root) {
      const wasRunning = this.#live?.running ?? false;
      this.#live = live;
      this.#post({ type: 'live', live });
      if (!wasRunning) {
        return;
      }
    }
    // 見ていない間に終わったものは、DevHub の通知で伝える。
    const visible = this.#isShown && this.#screen.kind === 'main' && root === this.#root;
    if (!live.running && !live.stopped && !visible) {
      this.#ctx.ui.notify(
        live.error === '' ? 'info' : 'error',
        `${contest?.problemName ?? root}: ${liveFinishedText(live)}`,
      );
    }
  }

  // ---- ビジュアライザ ----

  /** 画面が開いているケースに、ビジュアライザを合わせる。 */
  async #visualize(place: CasePlace | null): Promise<void> {
    const next = this.#visualizer === null ? null : place;
    const before = this.#visualized !== null;
    if (
      next?.seed === this.#visualized?.seed &&
      next?.executionId === this.#visualized?.executionId
    ) {
      return;
    }
    this.#visualized = next;
    if (before !== (this.#visualized !== null)) {
      // 並べ方が変わると枠は作り直され、ready からまた始まる。
      this.#show(this.#screen);
      return;
    }
    if (this.#visualized !== null) {
      await this.#sendCase(this.#visualized);
    }
  }

  async #sendCase(place: CasePlace): Promise<void> {
    const query = new URLSearchParams({
      seed: String(place.seed),
      executionId: place.executionId,
    });
    const data = await this.#core.request<{ input: string; output: string }>(
      this.#root,
      'GET',
      `/api/visualizer/data?${query}`,
    );
    if (this.#visualized !== place) {
      return;
    }
    const frame = this.#page.frame(VISUALIZER);
    frame.post({ type: 'zoom', zoom: this.#status?.preferences.visualizerZoomLevel ?? 1 });
    frame.post({ type: 'case', seed: place.seed, input: data.input, output: data.output });
  }

  // ---- 差分とソースコード ----

  async #showDiff(ids: [string, string], file: string): Promise<void> {
    const query = new URLSearchParams({ executionIds: ids.join(','), file });
    const texts = await this.#core.request<DiffTexts>(
      this.#root,
      'GET',
      `/api/diff/texts?${query}`,
    );
    this.#show({ kind: 'diff', ids, texts });
  }

  async #showSource(
    executionId: string,
    known: SourceFile | undefined,
    wanted: string,
  ): Promise<void> {
    const path = `/api/source/${encodeURIComponent(executionId)}`;
    let title = known?.title ?? '';
    let files = known?.files ?? [];
    if (known === undefined) {
      const prepared = await this.#core.request<{ status: string; files?: string[] }>(
        this.#root,
        'GET',
        `${path}/prepare`,
      );
      if (prepared.files === undefined || prepared.files.length === 0) {
        throw new Error(
          'この実行のソースコードは記録されていません。Git 連携をオンにして実行すると、次から記録されます。',
        );
      }
      files = prepared.files;
      const { run } = await this.#core.request<{ run: { execution: { shortTitle: string } } }>(
        this.#root,
        'GET',
        `/api/overview/${encodeURIComponent(executionId)}`,
      );
      title = run.execution.shortTitle;
    }
    const file = files.includes(wanted) ? wanted : (files[0] ?? '');
    const { content } = await this.#core.request<{ content: string }>(
      this.#root,
      'GET',
      `${path}/content?${new URLSearchParams({ file })}`,
    );
    this.#show({ kind: 'source', source: { title, executionId, files, file, content } });
  }

  #report(error: unknown): void {
    this.#ctx.ui.notify('error', messageOf(error));
  }
}

function fileChoice(
  files: string[],
  file: string,
): (
  | {
      kind: 'select';
      id: string;
      label: string;
      value: string;
      options: { value: string; label: string }[];
    }
  | { kind: 'text'; text: string }
)[] {
  return files.length === 1
    ? [{ kind: 'text', text: file }]
    : [
        {
          kind: 'select',
          id: 'file',
          label: 'ファイル',
          value: file,
          options: files.map((one) => ({ value: one, label: one })),
        },
      ];
}
