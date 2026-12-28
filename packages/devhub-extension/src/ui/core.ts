import type { ExtensionContext, FrameSource, Json } from '@devhub/api';

/** あるワークスペースの toolchain への入り口。 */
export class CoreClient {
  readonly #ctx: ExtensionContext;
  readonly #workspace: string;

  constructor(ctx: ExtensionContext, workspace: string) {
    this.#ctx = ctx;
    this.#workspace = workspace;
  }

  #call<T>(method: string, ...args: Json[]): Promise<T> {
    return this.#ctx
      .part('toolchain', { workspace: this.#workspace })
      .call(method, ...args) as Promise<T>;
  }

  request<T>(root: string, method: string, path: string, body?: unknown): Promise<T> {
    return this.#call('request', root, method, path, (body ?? null) as Json);
  }

  /** ワークスペースのフォルダからの相対パスのファイルを、エディターで開く。 */
  open(path: string): Promise<void> {
    return this.#call('open', path);
  }

  openAbsolute(path: string): Promise<void> {
    return this.#call('openAbsolute', path);
  }

  visualizer(root: string): Promise<FrameSource | null> {
    return this.#call('visualizer', root);
  }
}
