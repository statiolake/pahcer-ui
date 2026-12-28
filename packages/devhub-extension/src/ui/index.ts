/** ページを開くたびに 1 つの PageSession を作り、知らせとコマンドを届ける。 */
import type { ExtensionContext, PartModule } from '@devhub/api';
import type { ToolchainEvent } from '../shared/messages';
import { PageSession } from './session';

const part: PartModule = {
  activate(ctx: ExtensionContext) {
    const sessions = new Set<PageSession>();
    let latest: PageSession | undefined;

    ctx.pages.onOpen((page, workspace) => {
      const session = new PageSession(ctx, page, workspace);
      sessions.add(session);
      latest = session;
      page.onDidShow(() => {
        latest = session;
        session.shown();
      });
      page.onDidHide(() => session.hidden());
      page.onDidClose(() => {
        sessions.delete(session);
        session.closed();
        if (latest === session) {
          latest = [...sessions].at(-1);
        }
      });
      session.start();
    });

    ctx.handle('event', (data) => {
      const event = data as unknown as ToolchainEvent;
      for (const session of sessions) {
        if (session.workspace === event.workspace) {
          session.receive(event);
        }
      }
    });

    const command = (id: string, run: (session: PageSession) => Promise<void>) => {
      ctx.commands.register(id, async () => {
        if (latest === undefined) {
          ctx.ui.notify('info', 'Pahcer のページを開いてから、もう一度実行してください。');
          return;
        }
        await run(latest);
      });
    };
    command('run', (session) => session.runFromCommand());
    command('stop', (session) => session.stopFromCommand());
  },
};

export const { activate } = part;
