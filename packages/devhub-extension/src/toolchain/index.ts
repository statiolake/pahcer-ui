/**
 * ワークスペースのツールがある場所 (コンテナ、SSH の先、またはこのマシン) で動く部分。
 * テストの実行も結果のファイルもここにあり、pahcer-core がすべて扱う。
 */
import { join } from 'node:path';
import type { ExtensionContext, Json, PartModule } from '@devhub/api';
import type { ToolchainEvent } from '../shared/messages';
import { Core, programOf } from './core';

let core: Core | undefined;

const part: PartModule = {
  activate(ctx: ExtensionContext) {
    const folder = ctx.place.root;
    const workspace = ctx.workspace;
    if (folder === undefined || workspace === undefined) {
      throw new Error('ワークスペースのフォルダがありません');
    }
    const running = new Core({
      program: programOf(ctx.extension.directory, process.platform, process.arch),
      folder,
      onEvent: (name, root, data) => {
        const event = { workspace: workspace.info.id, name, root, data } as ToolchainEvent;
        ctx
          .part('ui')
          .call('event', event as unknown as Json)
          .catch((error: unknown) => ctx.log.error(`${name} を画面に伝えられません: ${error}`));
      },
      log: ctx.log,
    });
    core = running;

    ctx.handle('request', async (root, method, path, body) => {
      const answer = await running.request(
        String(root),
        String(method),
        String(path),
        body ?? undefined,
      );
      return answer as Json;
    });
    ctx.handle('open', async (path) => {
      await workspace.editor.open(join(folder, String(path)), { reveal: true });
    });
    ctx.handle('openAbsolute', async (path) => {
      await workspace.editor.open(String(path), { reveal: true });
    });
    /** 取得してあるビジュアライザを画面の枠に出せるようにする。まだなければ null。 */
    ctx.handle('visualizer', async (root) => {
      const { page } = (await running.request(String(root), 'POST', '/api/visualizer/embed')) as {
        page: string;
      };
      if (page === '') {
        return null;
      }
      const source = await ctx.frames.serve(join(folder, String(root), '.pahcer-ui', 'visualizer'));
      return 'served' in source ? { served: source.served, path: page } : null;
    });
  },
  deactivate() {
    core?.close();
  },
};

export const { activate, deactivate } = part;
